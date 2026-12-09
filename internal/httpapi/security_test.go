package httpapi

import (
	"net/http"
	"net/http/httptest"
	"net/netip"
	"net/url"
	"testing"
	"time"
)

func TestCSRF(t *testing.T) {
	pub, _ := url.Parse("https://test.example.kz")
	h := CSRF(pub)(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusNoContent) }))
	cases := []struct {
		name   string
		method string
		header map[string]string
		want   int
	}{
		{"GET без заголовков", http.MethodGet, nil, http.StatusNoContent},
		{"POST без X-Requested-With", http.MethodPost, nil, http.StatusForbidden},
		{"POST с заголовком, без Origin (не браузер)", http.MethodPost, map[string]string{"X-Requested-With": "fetch"}, http.StatusNoContent},
		{"POST со своим Origin", http.MethodPost, map[string]string{"X-Requested-With": "fetch", "Origin": "https://TEST.example.kz"}, http.StatusNoContent},
		{"POST с чужим Origin", http.MethodPost, map[string]string{"X-Requested-With": "fetch", "Origin": "https://evil.example"}, http.StatusForbidden},
		{"POST со своим Origin, без заголовка", http.MethodPost, map[string]string{"Origin": "https://test.example.kz"}, http.StatusForbidden},
		{"DELETE cross-site по Sec-Fetch-Site", http.MethodDelete, map[string]string{"X-Requested-With": "fetch", "Sec-Fetch-Site": "cross-site"}, http.StatusForbidden},
		{"PUT same-origin по Sec-Fetch-Site", http.MethodPut, map[string]string{"X-Requested-With": "fetch", "Sec-Fetch-Site": "same-origin"}, http.StatusNoContent},
	}
	for _, c := range cases {
		req := httptest.NewRequest(c.method, "/api/v1/x", nil)
		for k, v := range c.header {
			req.Header.Set(k, v)
		}
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		if rec.Code != c.want {
			t.Errorf("%s: %d, ожидалось %d", c.name, rec.Code, c.want)
		}
	}
}

func TestClientIP(t *testing.T) {
	trusted := []netip.Prefix{netip.MustParsePrefix("10.0.0.0/8"), netip.MustParsePrefix("127.0.0.1/32")}
	cases := []struct {
		name, remote, xff, want string
	}{
		{"без прокси", "203.0.113.5:1234", "", "203.0.113.5"},
		{"недоверенный подделал XFF", "203.0.113.5:1234", "1.2.3.4", "203.0.113.5"},
		{"доверенный прокси", "10.0.0.2:80", "198.51.100.7", "198.51.100.7"},
		{"цепочка с подделкой слева", "10.0.0.2:80", "1.2.3.4, 198.51.100.7, 10.0.0.9", "198.51.100.7"},
		{"испорченный XFF", "10.0.0.2:80", "мусор", "10.0.0.2"},
		{"IPv4 в IPv6", "[::ffff:203.0.113.5]:1", "", "203.0.113.5"},
		{"всё доверенное", "127.0.0.1:1", "10.1.1.1", "10.1.1.1"},
	}
	for _, c := range cases {
		req := httptest.NewRequest(http.MethodGet, "/", nil)
		req.RemoteAddr = c.remote
		if c.xff != "" {
			req.Header.Set("X-Forwarded-For", c.xff)
		}
		if got := ClientIP(req, trusted).String(); got != c.want {
			t.Errorf("%s: %s, ожидалось %s", c.name, got, c.want)
		}
	}
}

func TestRateLimiter(t *testing.T) {
	now := time.Date(2026, 12, 6, 12, 0, 0, 0, time.UTC)
	l := newRateLimiter[netip.Addr](2, time.Minute, func() time.Time { return now })
	a, b := netip.MustParseAddr("192.0.2.1"), netip.MustParseAddr("192.0.2.2")
	if ok, _ := l.allow(a); !ok {
		t.Fatal("1-й")
	}
	if ok, _ := l.allow(a); !ok {
		t.Fatal("2-й")
	}
	ok, retry := l.allow(a)
	if ok || retry != 60 {
		t.Fatalf("3-й: ok=%v retry=%d", ok, retry)
	}
	if ok, _ := l.allow(b); !ok {
		t.Fatal("другой IP не должен страдать")
	}
	now = now.Add(time.Minute)
	if ok, _ := l.allow(a); !ok {
		t.Fatal("новое окно")
	}
}

func TestSecurityHeaders(t *testing.T) {
	rec := do(newTestRouter(fakeDB{}), http.MethodGet, "/healthz", nil)
	for _, h := range []string{"Content-Security-Policy", "X-Content-Type-Options", "X-Frame-Options", "Referrer-Policy"} {
		if rec.Header().Get(h) == "" {
			t.Errorf("нет заголовка %s", h)
		}
	}
}

func TestProtectedWithoutSession(t *testing.T) {
	rec := do(newTestRouter(fakeDB{}), http.MethodGet, "/api/v1/me", nil)
	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("status = %d", rec.Code)
	}
}
