package service

import "testing"

// FR-RE-6, решение 130: формат номера сертификата.
func TestCertificateFormat(t *testing.T) {
	for _, f := range []string{"{year}-{seq:06}", " ЦС-{year}-{seq} ", "{seq:4}/{year}", "№{seq:03}.{year}#"} {
		_, err := validateCertificateFormat(f)
		ok := f != "{seq:4}/{year}"
		if (err == nil) != ok {
			t.Errorf("%q: %v", f, err)
		}
	}
	for _, f := range []string{"", "{seq}", "{year}", "{year}{year}{seq}", "{year}-{seq:00}", "{year}-{seq:010}", "{year}-{seq}{x}",
		"{year}/{seq}", "{year}-{seq}-" + string(make([]byte, 40))} {
		if _, err := validateCertificateFormat(f); err == nil {
			t.Errorf("%q принят", f)
		}
	}
	cases := []struct {
		format string
		seq    int64
		want   string
	}{
		{"{year}-{seq:06}", 123, "2026-000123"},
		{"{year}-{seq:06}", 1234567, "2026-1234567"},
		{"ЦС-{year}-{seq}", 7, "ЦС-2026-7"},
		{"№{seq:03}.{year}", 5, "№005.2026"},
	}
	for _, c := range cases {
		if got := formatCertificateNumber(c.format, 2026, c.seq); got != c.want {
			t.Errorf("%q, %d: %q, ожидалось %q", c.format, c.seq, got, c.want)
		}
	}
}
