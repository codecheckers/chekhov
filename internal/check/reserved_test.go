package check

import (
	"strings"
	"testing"
)

// CC-CFG-034: the identifier in codecheck.yml is the one reserved for the
// check (codecheckers/register#231).
func TestCertificateMatchesReserved(t *testing.T) {
	cases := []struct {
		name     string
		file     string
		reserved string
		want     Status
		detail   string
	}{
		{"the same identifier", "2026-032", "2026-032", StatusPass, ""},
		{"spaces around either do not matter", "2026-032 ", " 2026-032", StatusPass, ""},
		{"another identifier", "2026-032", "2026-105", StatusFail, "2026-032"},
		{"and says which one is reserved", "2026-032", "2026-105", StatusFail, "2026-105"},
		// "Could not check", not a failure: nothing says what is reserved when
		// the file is read outside a check, and a file without an identifier is
		// CC-CFG-025's to report.
		{"nothing reserved is known", "2026-032", "", StatusSkip, "no identifier reserved"},
		{"no identifier in the file", "", "2026-105", StatusSkip, "no certificate identifier"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			context := FromBytes([]byte("---\ncertificate: \"" + c.file + "\"\n"))
			context.Reserved = c.reserved
			got := certificateMatchesReserved(context)
			if got.Status != c.want || !strings.Contains(got.Detail, c.detail) {
				t.Errorf("%s %q, want %s mentioning %q", got.Status, got.Detail, c.want, c.detail)
			}
		})
	}
}
