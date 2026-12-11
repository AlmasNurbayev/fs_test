package service

import (
	"context"
	"errors"
	"log/slog"
	"math/rand/v2"
	"net/netip"
	"slices"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/AlmasNurbayev/fs_test/internal/apierr"
	"github.com/AlmasNurbayev/fs_test/internal/auth"
	"github.com/AlmasNurbayev/fs_test/internal/db"
	"github.com/AlmasNurbayev/fs_test/internal/repo"
)

// Attempts — прохождение тестирования (разд. 4.9). Всё решает сервер: какой переход
// допустим, который час и сколько баллов (FR-AC-1…8). Своё проверяется в каждом запросе.
type Attempts struct {
	auth  *Auth
	blobs BlobStore
}

// NewAttempts создаёт сервис попыток.
func NewAttempts(a *Auth, blobs BlobStore) *Attempts { return &Attempts{auth: a, blobs: blobs} }

// ClientMeta — откуда пришёл запрос, для журнала событий (FR-AC-9).
type ClientMeta struct {
	IP        netip.Addr
	UserAgent string
}

// actor — кто записывается в журнал; пустой — фоновая задача.
type actor struct {
	session *int64
	ip      *netip.Addr
	ua      string
}

func actorOf(p *auth.Principal, m ClientMeta) actor {
	a := actor{session: &p.SessionID, ua: truncate(m.UserAgent, 512)}
	if m.IP.IsValid() {
		a.ip = &m.IP
	}
	return a
}

// timing — настройки времени, читаются до транзакции.
type timing struct {
	grace      time.Duration
	sessionMax time.Duration
}

func (a *Auth) timing(ctx context.Context) (timing, error) {
	grace, err := a.settings.DeadlineGrace(ctx)
	if err != nil {
		return timing{}, err
	}
	policy, err := a.settings.Policy(ctx)
	return timing{grace: grace, sessionMax: policy.SessionMax}, err
}

// AttemptView — состояние попытки: номера позиций и их статусы, без содержимого (FR-AC-1).
type AttemptView struct {
	repo.Attempt
	Questions []repo.AttemptQuestion
	Now       time.Time
}

// QuestionView — вопрос попытки после действия с ним; Content — только при выдаче.
type QuestionView struct {
	Question repo.AttemptQuestion
	Content  *repo.QuestionContentIn
	Deadline time.Time
	Now      time.Time
}

// ResultView — результат в объёме FR-T-10.
type ResultView struct {
	repo.Attempt
	Mistakes    []Mistake         // только при разборе
	Certificate *repo.Certificate // действующий сертификат, если результат показывается (решение 130)
}

// Mistake — вопрос разбора: выданный и решённый не на полный балл.
type Mistake struct {
	Position    int
	Type        string
	Text        string
	Options     []ResultOption
	Explanation *string
	HasImages   bool // картинки после попытки не отдаются (FR-AC-8)
}

// ResultOption — вариант в разборе; Correct — только при показе правильных ответов.
type ResultOption struct {
	Key      string
	Text     string
	Selected bool
	Correct  *bool
}

// Start начинает попытку или возвращает идущую (FR-AT-4, FR-AC-7); true — создана новая.
func (s *Attempts) Start(ctx context.Context, p *auth.Principal, m ClientMeta, assignmentID int64, lang string) (AttemptView, bool, error) {
	if p.ViaLink() && p.LinkAssignmentID != assignmentID {
		return AttemptView{}, false, apierr.ErrNotFound
	}
	tm, err := s.auth.timing(ctx)
	if err != nil {
		return AttemptView{}, false, err
	}
	var (
		view    AttemptView
		created bool
	)
	err = db.InTx(ctx, s.auth.pool, func(tx pgx.Tx) error {
		t, err := repo.LockMyAssignment(ctx, tx, assignmentID, p.UserID)
		if err != nil {
			return notFound(err)
		}
		if t.Revoked {
			return apierr.ErrNotFound
		}
		now := s.auth.now()
		active, err := repo.ActiveAttemptID(ctx, tx, assignmentID)
		if err != nil {
			return err
		}
		if active != 0 {
			a, err := repo.LockAttempt(ctx, tx, active)
			if err != nil {
				return err
			}
			if p.ViaLink() && (a.LinkID == nil || *a.LinkID != p.LinkID) {
				return apierr.ErrLinkInvalid
			}
			// Время вышло — попытка закрывается, но новую вместо неё не начинают без
			// отдельного «Начать»: это мог быть повтор запроса или старая вкладка.
			if a.Status == AttemptInProgress && overdue(now, a.DeadlineAt, tm.grace) {
				if err := closeAttempt(ctx, tx, a, FinishTimeout, now, tm, actorOf(p, m)); err != nil {
					return err
				}
			}
			view, err = loadView(ctx, tx, active, now)
			return err
		}
		if p.ViaLink() {
			spent, err := repo.LinkSpent(ctx, tx, p.LinkID)
			if err != nil {
				return err
			}
			if spent {
				return apierr.ErrLinkInvalid
			}
		}
		switch {
		case t.StartsAt != nil && now.Before(*t.StartsAt):
			return apierr.ErrAssignmentNotStarted.WithDetails(map[string]any{"starts_at": t.StartsAt.UTC(), "time_zone": t.TimeZone})
		case !now.Before(t.EndsAt):
			return apierr.ErrAssignmentExpired
		case t.Used >= t.Total:
			return apierr.ErrNoAttemptsLeft
		}
		test, err := repo.GetTest(ctx, tx, t.TestID)
		if err != nil {
			return err
		}
		if (lang != "ru" || !test.LangRU) && (lang != "kk" || !test.LangKK) {
			return apierr.FieldErrors(map[string]string{"lang": "invalid"})
		}
		r := newRand()
		ids, err := pickQuestions(ctx, tx, test, lang, r)
		if err != nil {
			return err
		}
		// Вопрос могли удалить после отбора: тогда попытку не начинаем (FR-Q-7).
		locked, err := repo.LockQuestionsForUse(ctx, tx, ids)
		if err != nil {
			return err
		}
		if locked != len(ids) {
			return apierr.ErrQuestionsUnavailable
		}
		questions, err := attemptQuestions(ctx, tx, ids, test.ShuffleOptions, r)
		if err != nil {
			return err
		}
		n := repo.NewAttempt{
			AssignmentID: assignmentID, Number: t.Used + 1, Lang: lang, StartedAt: now,
			DeadlineAt: attemptDeadline(now, test.TimeLimitSec, t.EndsAt),
			Position:   t.Position, Department: t.Department,
		}
		if p.ViaLink() {
			n.LinkID = &p.LinkID
		}
		id, err := repo.InsertAttempt(ctx, tx, n, questions)
		if err != nil {
			return err
		}
		switch {
		case p.ViaLink():
			if err := repo.SetLinkSessionsExpiry(ctx, tx, p.LinkID, n.DeadlineAt.Add(linkResultWindow), now, tm.sessionMax); err != nil {
				return err
			}
		case t.AccessMethod == AccessLink:
			// Начатая под паролем попытка расходует ссылку (решение 95).
			if err := repo.RevokeAccessLinks(ctx, tx, []int64{assignmentID},
				repo.Revocation{By: &p.UserID, Reason: repo.RevokeUser, Now: now}); err != nil {
				return err
			}
		}
		if err := writeEvent(ctx, tx, actorOf(p, m), repo.Event{
			AttemptID: id, Type: "start", At: now, Payload: map[string]any{"lang": lang},
		}); err != nil {
			return err
		}
		created = true
		view, err = loadView(ctx, tx, id, now)
		return err
	})
	if err != nil {
		return AttemptView{}, false, err
	}
	return view, created, nil
}

// pickQuestions выбирает вопросы попытки на языке lang (FR-T-5, FR-T-9, DB_SCHEMA.md, разд. 5).
func pickQuestions(ctx context.Context, tx pgx.Tx, test repo.Test, lang string, r *rand.Rand) ([]int64, error) {
	var rules []RuleCandidates
	if test.Source == SourceList {
		ids, err := repo.TestQuestionIDs(ctx, tx, test.ID)
		if err != nil {
			return nil, err
		}
		list, err := repo.ListPool(ctx, tx, test.ClientID, test.SoftwareVersionID, ids)
		if err != nil {
			return nil, err
		}
		set := RuleCandidates{}
		if test.ListCount != nil {
			set.Count = *test.ListCount
		}
		for _, q := range list {
			text := q.Text
			if lang == "kk" {
				text = q.TextKK
			}
			if q.Problem == nil && text != nil {
				set.Candidates = append(set.Candidates, q.ID)
			}
		}
		rules = []RuleCandidates{set}
	} else {
		testRules, err := repo.TestRules(ctx, tx, test.ID)
		if err != nil {
			return nil, err
		}
		candidates, err := repo.CandidateIDs(ctx, tx, test.ClientID, test.SoftwareVersionID, testRules, lang)
		if err != nil {
			return nil, err
		}
		for i, x := range testRules {
			rules = append(rules, RuleCandidates{Count: x.QuestionCount, Candidates: candidates[i]})
		}
	}
	ids, err := SelectQuestions(rules, test.ShuffleQuestions, r)
	var short NotEnoughError
	if errors.As(err, &short) || (err == nil && len(ids) == 0) {
		return nil, apierr.ErrQuestionsUnavailable
	}
	return ids, err
}

// attemptQuestions — порядок и ключи вариантов выбранных вопросов (FR-T-7, FR-Q-9, FR-AC-4).
func attemptQuestions(ctx context.Context, tx pgx.Tx, ids []int64, shuffle bool, r *rand.Rand) ([]repo.NewAttemptQuestion, error) {
	options, err := repo.QuestionOptions(ctx, tx, ids)
	if err != nil {
		return nil, err
	}
	out := make([]repo.NewAttemptQuestion, len(ids))
	for i, id := range ids {
		o := options[id]
		order := slices.Clone(o.IDs)
		if shuffle && !o.NoShuffle {
			r.Shuffle(len(order), func(a, b int) { order[a], order[b] = order[b], order[a] })
		}
		out[i] = repo.NewAttemptQuestion{QuestionID: id, OptionOrder: order, OptionKeys: optionKeys(len(order), r)}
	}
	return out, nil
}

func loadView(ctx context.Context, q db.DBTX, id int64, now time.Time) (AttemptView, error) {
	a, err := repo.LockAttempt(ctx, q, id)
	if err != nil {
		return AttemptView{}, notFound(err)
	}
	questions, err := repo.AttemptQuestions(ctx, q, id)
	return AttemptView{Attempt: a, Questions: questions, Now: now}, err
}

func writeEvent(ctx context.Context, q db.DBTX, who actor, e repo.Event) error {
	e.SessionID, e.IP, e.UserAgent = who.session, who.ip, who.ua
	return repo.WriteEvent(ctx, q, e)
}

// closeAttempt считает баллы (разд. 4.7) и закрывает попытку: вручную, по времени или отзывом
// назначения. Токен ссылки стирается (решение 94), её сессиям остаётся время на результат.
func closeAttempt(ctx context.Context, tx pgx.Tx, a repo.Attempt, reason string, now time.Time, tm timing, who actor) error {
	reason, at := closing(reason, now, a.DeadlineAt, tm.grace)
	items, err := repo.ScoringItems(ctx, tx, a.ID)
	if err != nil {
		return err
	}
	ids, scores, weights := make([]int64, len(items)), make([]int64, len(items)), make([]int64, len(items))
	for i, x := range items {
		ids[i], weights[i] = x.ID, x.Weight
		scores[i] = questionScore(x.Correct, x.Selected, x.Weight)
	}
	t := totals(scores, weights, a.PassMode, a.PassScore)
	closed, err := repo.FinishAttempt(ctx, tx, a.ID, repo.AttemptTotals{
		FinishedAt: at, Reason: reason, Score: t.Score, Max: t.Max, Percent: t.Percent, Passed: t.Passed,
	}, ids, scores)
	if err != nil || !closed {
		return err
	}
	if a.LinkID != nil {
		if err := repo.EraseLinkToken(ctx, tx, *a.LinkID); err != nil {
			return err
		}
		if err := repo.SetLinkSessionsExpiry(ctx, tx, *a.LinkID, at.Add(linkResultWindow), now, tm.sessionMax); err != nil {
			return err
		}
	}
	if t.Passed {
		// Сертификат сдавшему, если он положен (FR-RE-6, решение 130).
		if _, err := issueCertificates(ctx, tx, []int64{a.AssignmentID}, 0, now); err != nil {
			return err
		}
	}
	event := map[string]string{FinishUser: "finish", FinishTimeout: "timeout", FinishAdmin: "admin_finish"}[reason]
	return writeEvent(ctx, tx, who, repo.Event{AttemptID: a.ID, Type: event, At: now})
}

// with выполняет действие над своей попыткой под блокировкой её строки. Просроченная сначала
// закрывается, и это сохраняется, даже когда действие затем отклоняется: поэтому fn
// возвращает ошибку API только до первой записи.
func (s *Attempts) with(ctx context.Context, p *auth.Principal, m ClientMeta, id int64,
	fn func(tx pgx.Tx, a repo.Attempt, tm timing, now time.Time) error) error {
	tm, err := s.auth.timing(ctx)
	if err != nil {
		return err
	}
	var rejected error
	err = db.InTx(ctx, s.auth.pool, func(tx pgx.Tx) error {
		a, err := repo.LockMyAttempt(ctx, tx, id, p.UserID, p.LinkID)
		if err != nil {
			return notFound(err)
		}
		now := s.auth.now()
		if a.Status == AttemptInProgress && overdue(now, a.DeadlineAt, tm.grace) {
			if err := closeAttempt(ctx, tx, a, FinishTimeout, now, tm, actorOf(p, m)); err != nil {
				return err
			}
			if a, err = repo.LockAttempt(ctx, tx, id); err != nil {
				return err
			}
		}
		err = fn(tx, a, tm, now)
		var refusal *apierr.Error
		if errors.As(err, &refusal) {
			rejected = err
			return nil
		}
		return err
	})
	if err != nil {
		return err
	}
	return rejected
}

// State — состояние попытки: позиции, статусы и время (FR-AC-1, FR-AC-3).
func (s *Attempts) State(ctx context.Context, p *auth.Principal, m ClientMeta, id int64) (AttemptView, error) {
	var view AttemptView
	err := s.with(ctx, p, m, id, func(tx pgx.Tx, _ repo.Attempt, _ timing, now time.Time) (err error) {
		view, err = loadView(ctx, tx, id, now)
		return err
	})
	return view, err
}

// question — действие с вопросом идущей попытки (FR-AC-6).
func (s *Attempts) question(ctx context.Context, p *auth.Principal, m ClientMeta, id int64, position int,
	fn func(tx pgx.Tx, a repo.Attempt, q *repo.AttemptQuestion, now time.Time) (*repo.QuestionContentIn, error)) (QuestionView, error) {
	var view QuestionView
	err := s.with(ctx, p, m, id, func(tx pgx.Tx, a repo.Attempt, _ timing, now time.Time) error {
		if a.Status != AttemptInProgress {
			return apierr.ErrAttemptFinished
		}
		q, err := repo.AttemptQuestionAt(ctx, tx, id, position)
		if err != nil {
			return notFound(err)
		}
		content, err := fn(tx, a, &q, now)
		view = QuestionView{Question: q, Content: content, Deadline: a.DeadlineAt, Now: now}
		return err
	})
	return view, err
}

// Issue выдаёт содержимое одного вопроса (FR-AC-1); повторное открытие — отдельное событие.
func (s *Attempts) Issue(ctx context.Context, p *auth.Principal, m ClientMeta, id int64, position int) (QuestionView, error) {
	return s.question(ctx, p, m, id, position, func(tx pgx.Tx, a repo.Attempt, q *repo.AttemptQuestion, now time.Time) (*repo.QuestionContentIn, error) {
		content, err := repo.QuestionsIn(ctx, tx, []int64{q.QuestionID}, a.Lang)
		if err != nil {
			return nil, err
		}
		event := "reopen"
		if q.Status == QuestionNotIssued {
			event = "issue"
			if err := repo.MarkIssued(ctx, tx, q.ID, now); err != nil {
				return nil, err
			}
			q.Status = QuestionIssued
		}
		return content[q.QuestionID], writeEvent(ctx, tx, actorOf(p, m), repo.Event{
			AttemptID: id, QuestionID: &q.ID, Type: event, At: now,
		})
	})
}

// Answer сохраняет ответ; пустой снимает прежний (FR-AC-2). Запрос с номером не больше
// последнего применённого ничего не меняет и возвращает то, что есть (FR-AC-5).
func (s *Attempts) Answer(ctx context.Context, p *auth.Principal, m ClientMeta, id int64, position int, keys []string, seq int) (QuestionView, error) {
	return s.answer(ctx, p, m, id, position, "answer", keys, seq)
}

// Skip — пропуск вопроса (FR-AC-2).
func (s *Attempts) Skip(ctx context.Context, p *auth.Principal, m ClientMeta, id int64, position int, seq int) (QuestionView, error) {
	return s.answer(ctx, p, m, id, position, "skip", nil, seq)
}

func (s *Attempts) answer(ctx context.Context, p *auth.Principal, m ClientMeta, id int64, position int, event string, keys []string, seq int) (QuestionView, error) {
	return s.question(ctx, p, m, id, position, func(tx pgx.Tx, _ repo.Attempt, q *repo.AttemptQuestion, now time.Time) (*repo.QuestionContentIn, error) {
		if q.Status == QuestionNotIssued {
			return nil, apierr.ErrQuestionNotIssued
		}
		qtype, err := repo.QuestionType(ctx, tx, q.QuestionID)
		if err != nil {
			return nil, err
		}
		selected, code := selectedOptions(qtype, q.OptionOrder, q.OptionKeys, keys)
		if code != "" {
			return nil, apierr.FieldErrors(map[string]string{"keys": code})
		}
		if seq <= q.LastSeq {
			return nil, nil
		}
		status := QuestionAnswered
		if len(selected) == 0 {
			status = QuestionSkipped
		}
		if err := repo.SaveAnswer(ctx, tx, q.ID, status, selected, seq, now); err != nil {
			return nil, err
		}
		q.Status, q.Selected, q.LastSeq = status, selected, seq
		e := repo.Event{AttemptID: id, QuestionID: &q.ID, Type: event, At: now, Seq: &seq}
		if event == "answer" {
			e.Payload = map[string]any{"keys": append([]string{}, keys...)}
		}
		return nil, writeEvent(ctx, tx, actorOf(p, m), e)
	})
}

// Flag ставит и снимает отметку «вернуться позже» (FR-AT-3).
func (s *Attempts) Flag(ctx context.Context, p *auth.Principal, m ClientMeta, id int64, position int, flagged bool) (QuestionView, error) {
	return s.question(ctx, p, m, id, position, func(tx pgx.Tx, _ repo.Attempt, q *repo.AttemptQuestion, now time.Time) (*repo.QuestionContentIn, error) {
		if q.Status == QuestionNotIssued {
			return nil, apierr.ErrQuestionNotIssued
		}
		if q.Flagged == flagged {
			return nil, nil
		}
		if err := repo.SetFlag(ctx, tx, q.ID, flagged); err != nil {
			return nil, err
		}
		q.Flagged = flagged
		event := "unflag"
		if flagged {
			event = "flag"
		}
		return nil, writeEvent(ctx, tx, actorOf(p, m), repo.Event{AttemptID: id, QuestionID: &q.ID, Type: event, At: now})
	})
}

// Finish завершает попытку; повтор ничего не меняет и возвращает то же состояние (FR-AC-6).
func (s *Attempts) Finish(ctx context.Context, p *auth.Principal, m ClientMeta, id int64) (AttemptView, error) {
	var view AttemptView
	err := s.with(ctx, p, m, id, func(tx pgx.Tx, a repo.Attempt, tm timing, now time.Time) (err error) {
		if a.Status == AttemptInProgress {
			if err := closeAttempt(ctx, tx, a, FinishUser, now, tm, actorOf(p, m)); err != nil {
				return err
			}
		}
		view, err = loadView(ctx, tx, id, now)
		return err
	})
	return view, err
}

// Image — картинка номер n выданного вопроса идущей попытки (FR-AC-8, FR-IMG-9).
func (s *Attempts) Image(ctx context.Context, p *auth.Principal, id int64, position, n int) (mime string, data []byte, err error) {
	grace, err := s.auth.settings.DeadlineGrace(ctx)
	if err != nil {
		return "", nil, err
	}
	image, mime, deadline, err := repo.IssuedImage(ctx, s.auth.pool, id, p.UserID, p.LinkID, position, n)
	if err != nil {
		return "", nil, notFound(err)
	}
	if overdue(s.auth.now(), deadline, grace) {
		return "", nil, apierr.ErrNotFound
	}
	data, err = s.blobs.Get(ctx, s.auth.pool, image)
	return mime, data, notFound(err)
}

// Result — результат завершённой попытки в объёме, заданном тестированием (FR-T-10,
// FR-SC-6). Невыданные вопросы не показываются и в разборе.
func (s *Attempts) Result(ctx context.Context, p *auth.Principal, m ClientMeta, id int64) (ResultView, error) {
	var out ResultView
	err := s.with(ctx, p, m, id, func(tx pgx.Tx, a repo.Attempt, _ timing, _ time.Time) error {
		// Отозванное назначение тестируемому не показывается (FR-AT-1).
		if a.Revoked {
			return apierr.ErrNotFound
		}
		if a.Status != AttemptFinished {
			return apierr.ErrAttemptInProgress
		}
		out = ResultView{Attempt: a}
		if a.Annulled || a.Visibility == ResultNone {
			return nil
		}
		c, err := repo.AttemptCertificate(ctx, tx, a.ID)
		if err != nil {
			return err
		}
		if c != nil && c.RevokedAt == nil {
			out.Certificate = c
		}
		// Аннулированный результат — без баллов и разбора, причина не показывается (FR-AN-5).
		if a.Visibility != ResultReview && a.Visibility != ResultReviewAnswers {
			return nil
		}
		out.Mistakes, err = mistakes(ctx, tx, a)
		return err
	})
	return out, err
}

func mistakes(ctx context.Context, tx pgx.Tx, a repo.Attempt) ([]Mistake, error) {
	questions, err := repo.AttemptQuestions(ctx, tx, a.ID)
	if err != nil {
		return nil, err
	}
	items, err := repo.ScoringItems(ctx, tx, a.ID)
	if err != nil {
		return nil, err
	}
	scores := map[int64]repo.ScoringItem{}
	for _, x := range items {
		scores[x.ID] = x
	}
	var ids []int64
	var wrong []repo.AttemptQuestion
	for _, q := range questions {
		x := scores[q.ID]
		if q.Status != QuestionNotIssued && questionScore(x.Correct, x.Selected, x.Weight) < x.Weight {
			wrong = append(wrong, q)
			ids = append(ids, q.QuestionID)
		}
	}
	content, err := repo.QuestionsIn(ctx, tx, ids, a.Lang)
	if err != nil {
		return nil, err
	}
	out := make([]Mistake, len(wrong))
	for i, q := range wrong {
		c := content[q.QuestionID]
		x := Mistake{Position: q.Position, Type: c.Type, Text: c.Text, Explanation: c.Explanation, HasImages: len(c.Images) > 0}
		for j, option := range q.OptionOrder {
			o := ResultOption{Key: q.OptionKeys[j], Text: c.Options[option].Text, Selected: slices.Contains(q.Selected, option)}
			if a.Visibility == ResultReviewAnswers {
				correct := c.Options[option].Correct
				o.Correct = &correct
			}
			x.Options = append(x.Options, o)
		}
		out[i] = x
	}
	return out, nil
}

// finishBatch — сколько просроченных попыток берётся за раз.
const finishBatch = 100

// FinishOverdue завершает попытки, время которых вышло, а тестируемый не пришёл (FR-AT-6).
// Возвращает, сколько закрыто.
func (s *Attempts) FinishOverdue(ctx context.Context) (int, error) {
	tm, err := s.auth.timing(ctx)
	if err != nil {
		return 0, err
	}
	done := 0
	for {
		now := s.auth.now()
		ids, err := repo.OverdueAttempts(ctx, s.auth.pool, now.Add(-tm.grace), finishBatch)
		if err != nil {
			return done, err
		}
		// По транзакции на попытку: сбой одной не останавливает остальные.
		var failed error
		for _, id := range ids {
			err := db.InTx(ctx, s.auth.pool, func(tx pgx.Tx) error {
				a, err := repo.LockAttempt(ctx, tx, id)
				if err != nil {
					return err
				}
				// Пока ждали блокировку, попытку могли закрыть или продлить.
				if a.Status != AttemptInProgress || !overdue(s.auth.now(), a.DeadlineAt, tm.grace) {
					return nil
				}
				done++
				return closeAttempt(ctx, tx, a, FinishTimeout, s.auth.now(), tm, actor{})
			})
			if err != nil {
				failed = err
			}
		}
		if failed != nil || len(ids) < finishBatch {
			return done, failed
		}
	}
}

// Run закрывает просроченные попытки сразу и затем каждые interval, пока жив ctx.
func (s *Attempts) Run(ctx context.Context, log *slog.Logger, interval time.Duration) {
	tick := time.NewTicker(interval)
	defer tick.Stop()
	for {
		n, err := s.FinishOverdue(ctx)
		switch {
		case err != nil && ctx.Err() == nil:
			log.Error("автозавершение попыток", "error", err)
		case n > 0:
			log.Info("попытки завершены по времени", "count", n)
		}
		select {
		case <-ctx.Done():
			return
		case <-tick.C:
		}
	}
}
