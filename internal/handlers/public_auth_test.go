package handlers

import (
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
)

// safeNext is the open-redirect guard. If it ever regresses, a link like
// /masuk?next=//evil.com turns the login page into a phishing hop, so the
// table below is deliberately paranoid: it rejects anything it cannot prove
// is a same-site path, and that includes a few harmless-looking values.
func TestSafeNext(t *testing.T) {
	const fallback = "/lapor"

	cases := []struct {
		name string
		next string
		want string
	}{
		{"empty", "", fallback},
		{"simple path", "/lapor", "/lapor"},
		{"path with query", "/lapor?ok=1", "/lapor?ok=1"},
		{"map page", "/map", "/map"},
		{"report detail", "/report/12", "/report/12"},

		// protocol-relative: browsers read //evil.com as https://evil.com
		{"protocol relative", "//evil.example.com", fallback},
		{"protocol relative with path", "//evil.example.com/masuk", fallback},
		{"backslash relative", `/\evil.example.com`, fallback},

		// absolute URLs are never internal
		{"https absolute", "https://evil.example.com", fallback},
		{"http absolute", "http://evil.example.com", fallback},
		{"scheme only", "javascript:alert(1)", fallback},
		{"no leading slash", "lapor", fallback},
		{"mailto", "mailto:x@evil.example.com", fallback},

		// citizens must never be routed into the admin panel
		{"admin root", "/admin", fallback},
		{"admin page", "/admin/users", fallback},
		{"admin prefix lookalike", "/administrator", fallback},

		// control characters and backslashes anywhere in the value
		{"tab in path", "/map\tfoo", fallback},
		{"newline in path", "/map\nfoo", fallback},
		{"nul in path", "/map\x00foo", fallback},
		{"backslash inside", `/map\foo`, fallback},

		// absurd length is refused before any parsing happens
		{"too long", "/" + strings.Repeat("a", 600), fallback},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := safeNext(tc.next, fallback); got != tc.want {
				t.Fatalf("safeNext(%q) = %q, want %q", tc.next, got, tc.want)
			}
		})
	}
}

// homeFor decides where a role lands after login. A citizen landing on /admin
// would then be bounced to "/" by RequireStaff, which looks like a broken
// login, so this mapping has to be right.
func TestHomeFor(t *testing.T) {
	cases := map[string]string{
		"warga":      "/lapor",
		"admin":      "/admin",
		"superadmin": "/admin",
		"":           "/lapor",
		"nonsense":   "/lapor",
	}
	for role, want := range cases {
		if got := homeFor(role); got != want {
			t.Errorf("homeFor(%q) = %q, want %q", role, got, want)
		}
	}
}

// The username rule is enforced twice: as an HTML pattern for convenience and
// here on the server, which is the one that actually matters.
func TestUsernamePattern(t *testing.T) {
	valid := []string{
		"siti", "budi", "a1b", "siti.aminah", "warga_01", "user-name",
		"abc", "0123456789012345678901234567890a", // 32 chars
	}
	for _, u := range valid {
		if !usernameRe.MatchString(u) {
			t.Errorf("expected %q to be a valid username", u)
		}
	}

	invalid := []string{
		"",                    // empty
		"ab",                  // too short
		"Siti",                // uppercase
		"siti aminah",         // space
		"_siti",               // leading underscore
		"-siti",               // leading hyphen
		".siti",               // leading dot
		"siti@example.com",    // email, not a username
		"siti!",               // punctuation
		"012345678901234567890123456789012", // 33 chars
	}
	for _, u := range invalid {
		if usernameRe.MatchString(u) {
			t.Errorf("expected %q to be rejected", u)
		}
	}
}

// itoa is used in user-facing rate-limit messages. It exists to avoid pulling
// strconv into the file, so it must agree with strconv for the values that
// actually reach it (small positive minute counts) and not blow up otherwise.
func TestItoa(t *testing.T) {
	cases := map[int]string{
		0: "0", 1: "1", 9: "9", 10: "10", 59: "59", 60: "60",
		99: "99", 100: "100", -1: "-1", -60: "-60", -100: "-100",
	}
	for in, want := range cases {
		if got := itoa(in); got != want {
			t.Errorf("itoa(%d) = %q, want %q", in, got, want)
		}
	}
}

func TestParseRadiusMiles(t *testing.T) {
	cases := []struct {
		raw    string
		wantOK bool
	}{
		{"", true},
		{"1", true},
		{"25", true},
		{"50", true},
		{"0", false},
		{"51", false},
		{"NaN", false},
		{"Inf", false},
		{"-Inf", false},
		{"abc", false},
	}
	for _, tc := range cases {
		form := url.Values{}
		if tc.raw != "" {
			form.Set("radius_miles", tc.raw)
		}
		r := httptest.NewRequest(http.MethodPost, "/lapor", strings.NewReader(form.Encode()))
		r.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		_, ok := parseRadiusMiles(r)
		if ok != tc.wantOK {
			t.Errorf("parseRadiusMiles(%q) ok = %v, want %v", tc.raw, ok, tc.wantOK)
		}
	}
}
