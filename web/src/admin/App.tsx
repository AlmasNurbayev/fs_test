import { lazy, Suspense } from 'react'
import { Route, Switch } from 'wouter'

import { can, canReadClients, canReadProjects, canReadSoftware, canReadTopics, isStaff } from '@shared/api'
import { errorText } from '@shared/i18n/errors'
import { useMe } from '@shared/session'

import { useI18n } from './i18n'
import { AppLayout } from './layout/AppLayout'
import { ChangePasswordPage } from './pages/ChangePasswordPage'
import { HomePage } from './pages/HomePage'
import { LoginPage } from './pages/LoginPage'
import { NoAccessPage } from './pages/NoAccessPage'
import { NotFoundPage } from './pages/NotFoundPage'
import { Loading } from './ui/Button'
import { Result } from './ui/Card'

// Разделы грузятся лениво (7.3): у каждого свой чанк.
const UsersPage = lazy(() => import('./pages/users/UsersPage'))
const SettingsPage = lazy(() => import('./pages/settings/SettingsPage'))
const UserPage = lazy(() => import('./pages/users/UserPage'))
const ClientsPage = lazy(() => import('./pages/clients/ClientsPage'))
const ClientPage = lazy(() => import('./pages/clients/ClientPage'))
const ExamineesPage = lazy(() => import('./pages/examinees/ExamineesPage'))
const ExamineePage = lazy(() => import('./pages/examinees/ExamineePage'))
const ProjectsPage = lazy(() => import('./pages/projects/ProjectsPage'))
const ProjectPage = lazy(() => import('./pages/projects/ProjectPage'))
const TestListPage = lazy(() => import('./pages/tests/TestListPage'))
const TestPage = lazy(() => import('./pages/tests/TestPage'))
const TestCreatePage = lazy(() => import('./pages/tests/TestCreatePage'))
const AssignmentsPage = lazy(() => import('./pages/assignments/AssignmentsPage'))
const AssignPage = lazy(() => import('./pages/assignments/AssignPage'))
const AttemptsPage = lazy(() => import('./pages/results/AttemptsPage'))
const CertificatesPage = lazy(() => import('./pages/results/CertificatesPage'))
const AttemptPage = lazy(() => import('./pages/results/AttemptPage'))
const ProjectReportPage = lazy(() => import('./pages/results/ProjectReportPage'))
const PersonalReportPage = lazy(() => import('./pages/results/PersonalReportPage'))
const SoftwareListPage = lazy(() => import('./pages/software/SoftwareListPage'))
const SoftwarePage = lazy(() => import('./pages/software/SoftwarePage'))
const TopicsPage = lazy(() => import('./pages/topics/TopicsPage'))
const TopicPage = lazy(() => import('./pages/topics/TopicPage'))
const QuestionsPage = lazy(() => import('./pages/questions/QuestionsPage'))
const QuestionPage = lazy(() => import('./pages/questions/QuestionPage'))
const ImportPage = lazy(() => import('./pages/questions/import/ImportPage'))
const QuestionCreatePage = lazy(() => import('./pages/questions/QuestionCreatePage'))
const ProfilePage = lazy(() => import('./pages/ProfilePage'))
const ApiDocsPage = lazy(() => import('./pages/ApiDocsPage'))

export function App() {
  const { t, tryT } = useI18n()
  const me = useMe()

  if (me.isPending) return <Loading label={t('common.loading')} />
  if (me.isError) return <Result title={errorText(me.error, tryT)} />
  if (!me.data) return <LoginPage />
  // До смены пароля, заданного не самим пользователем, доступна только смена (FR-AU-8).
  if (me.data.must_change_password) return <ChangePasswordPage />
  if (!isStaff(me.data)) return <NoAccessPage />

  const user = me.data
  return (
    <AppLayout me={user}>
      <Suspense fallback={<Loading label={t('common.loading')} />}>
        <Switch>
          <Route path="/">
            <HomePage me={user} />
          </Route>
          {canReadClients(user) && <Route path="/clients" component={ClientsPage} />}
          {canReadClients(user) && (
            <Route path="/clients/:id">{(p) => (/^\d+$/.test(p.id) ? <ClientPage id={Number(p.id)} /> : <NotFoundPage />)}</Route>
          )}
          {canReadProjects(user) && <Route path="/projects" component={ProjectsPage} />}
          {canReadProjects(user) && (
            <Route path="/projects/:id">{(p) => (/^\d+$/.test(p.id) ? <ProjectPage id={Number(p.id)} /> : <NotFoundPage />)}</Route>
          )}
          {can(user, 'tests.manage') && <Route path="/tests" component={TestListPage} />}
          {can(user, 'tests.manage') && <Route path="/tests/new" component={TestCreatePage} />}
          {can(user, 'tests.manage') && (
            <Route path="/tests/:id">{(p) => (/^\d+$/.test(p.id) ? <TestPage id={Number(p.id)} /> : <NotFoundPage />)}</Route>
          )}
          {can(user, 'assignments.manage') && <Route path="/assignments" component={AssignmentsPage} />}
          {can(user, 'assignments.manage') && <Route path="/assignments/new" component={AssignPage} />}
          {can(user, 'reports.personal') && <Route path="/results" component={AttemptsPage} />}
          {can(user, 'reports.certificate') && <Route path="/certificates" component={CertificatesPage} />}
          {can(user, 'reports.personal') && (
            <Route path="/reports/examinees/:id">
              {(p) => (/^\d+$/.test(p.id) ? <PersonalReportPage id={Number(p.id)} /> : <NotFoundPage />)}
            </Route>
          )}
          {can(user, 'reports.project') && (
            <Route path="/reports/projects/:id">
              {(p) => (/^\d+$/.test(p.id) ? <ProjectReportPage id={Number(p.id)} /> : <NotFoundPage />)}
            </Route>
          )}
          {can(user, 'reports.attempt_details') && (
            <Route path="/results/:id">{(p) => (/^\d+$/.test(p.id) ? <AttemptPage id={Number(p.id)} /> : <NotFoundPage />)}</Route>
          )}
          {canReadSoftware(user) && <Route path="/software" component={SoftwareListPage} />}
          {canReadSoftware(user) && (
            <Route path="/software/:id">{(p) => (/^\d+$/.test(p.id) ? <SoftwarePage id={Number(p.id)} /> : <NotFoundPage />)}</Route>
          )}
          {canReadTopics(user) && <Route path="/topics" component={TopicsPage} />}
          {canReadTopics(user) && (
            <Route path="/topics/:id">{(p) => (/^\d+$/.test(p.id) ? <TopicPage id={Number(p.id)} /> : <NotFoundPage />)}</Route>
          )}
          {can(user, 'questions.manage') && <Route path="/questions" component={QuestionsPage} />}
          {can(user, 'questions.manage') && <Route path="/questions/import" component={ImportPage} />}
          {can(user, 'questions.manage') && <Route path="/questions/new" component={QuestionCreatePage} />}
          {can(user, 'questions.manage') && (
            <Route path="/questions/:id">{(p) => (/^\d+$/.test(p.id) ? <QuestionPage id={Number(p.id)} /> : <NotFoundPage />)}</Route>
          )}
          {can(user, 'clients.manage') && <Route path="/examinees" component={ExamineesPage} />}
          {can(user, 'clients.manage') && (
            <Route path="/examinees/:id">{(p) => (/^\d+$/.test(p.id) ? <ExamineePage id={Number(p.id)} /> : <NotFoundPage />)}</Route>
          )}
          {can(user, 'users.manage') && <Route path="/users" component={UsersPage} />}
          {can(user, 'users.manage') && (
            <Route path="/users/:id">{(p) => (/^\d+$/.test(p.id) ? <UserPage id={Number(p.id)} /> : <NotFoundPage />)}</Route>
          )}
          {can(user, 'settings.manage') && <Route path="/settings" component={SettingsPage} />}
          <Route path="/profile" component={ProfilePage} />
          {can(user, 'api.spec') && <Route path="/api-docs" component={ApiDocsPage} />}
          <Route component={NotFoundPage} />
        </Switch>
      </Suspense>
    </AppLayout>
  )
}
