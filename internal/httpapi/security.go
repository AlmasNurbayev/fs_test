package httpapi

import (
	"net/http"
	"net/netip"
	"net/url"
	"strings"

	"github.com/AlmasNurbayev/fs_test/internal/apierr"
)

// SecurityHeaders — заголовки безопасности ответов API (NFR-S-4). API не отдаёт страниц
// (JSON, YAML и картинки вопросов), поэтому CSP запрещает всё. Кеширование запрещено; картинки
// заменяют Cache-Control на «только с проверкой на сервере». CSP страниц фронтенда задаёт
// nginx; HSTS — прокси с TLS.
func SecurityHeaders(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		h := w.Header()
		h.Set("Content-Security-Policy", "default-src 'none'; frame-ancestors 'none'; base-uri 'none'; form-action 'none'")
		h.Set("X-Content-Type-Options", "nosniff")
		h.Set("X-Frame-Options", "DENY")
		h.Set("Referrer-Policy", "no-referrer")
		h.Set("Cross-Origin-Opener-Policy", "same-origin")
		h.Set("Cross-Origin-Resource-Policy", "same-origin")
		h.Set("Cache-Control", "no-store")
		next.ServeHTTP(w, r)
	})
}

// CSRF защищает изменяющие запросы с cookie-сессией (NFR-S-5, решение 52), вместе с SameSite=Lax:
//   - обязателен заголовок X-Requested-With: браузер не пошлёт его с чужого сайта без
//     CORS-preflight, а CORS API не разрешает;
//   - если браузер прислал Origin, он должен совпадать с адресом системы (PUBLIC_URL);
//   - без Origin запрос отклоняется, если Sec-Fetch-Site говорит о чужом сайте.
func CSRF(publicURL *url.URL) func(http.Handler) http.Handler {
	origin := ""
	if publicURL != nil {
		origin = strings.ToLower(publicURL.Scheme + "://" + publicURL.Host)
	}
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			switch r.Method {
			case http.MethodGet, http.MethodHead, http.MethodOptions:
				next.ServeHTTP(w, r)
				return
			}
			ok := r.Header.Get("X-Requested-With") != ""
			if o := r.Header.Get("Origin"); o != "" {
				ok = ok && strings.ToLower(o) == origin
			} else if site := r.Header.Get("Sec-Fetch-Site"); site != "" {
				ok = ok && (site == "same-origin" || site == "none")
			}
			if !ok {
				WriteError(w, r, apierr.ErrCSRF)
				return
			}
			next.ServeHTTP(w, r)
		})
	}
}

// ClientIP — адрес клиента. X-Forwarded-For учитывается, только если запрос пришёл от
// доверенного прокси (TRUSTED_PROXIES): цепочка разбирается справа налево до первого
// адреса не из доверенных сетей. Иначе заголовок подделывается и обходит задержку входа.
func ClientIP(r *http.Request, trusted []netip.Prefix) netip.Addr {
	remote, err := netip.ParseAddrPort(r.RemoteAddr)
	var addr netip.Addr
	if err == nil {
		addr = remote.Addr().Unmap()
	} else if a, err := netip.ParseAddr(r.RemoteAddr); err == nil {
		addr = a.Unmap()
	} else {
		return netip.IPv4Unspecified()
	}
	if !isTrusted(addr, trusted) {
		return addr
	}
	var hops []string
	for _, v := range r.Header.Values("X-Forwarded-For") {
		hops = append(hops, strings.Split(v, ",")...)
	}
	for i := len(hops) - 1; i >= 0; i-- {
		a, err := netip.ParseAddr(strings.TrimSpace(hops[i]))
		if err != nil {
			return addr // испорченная цепочка — дальше не верим
		}
		a = a.Unmap()
		if !isTrusted(a, trusted) {
			return a
		}
		addr = a
	}
	return addr
}

func isTrusted(a netip.Addr, trusted []netip.Prefix) bool {
	for _, p := range trusted {
		if p.Contains(a) {
			return true
		}
	}
	return false
}
