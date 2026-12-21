package grammar_test

import (
	"strings"
	"testing"
	"unicode/utf8"

	"github.com/gaissmai/grammar"
)

func FuzzTrim(f *testing.F) {
	for _, seed := range []string{
		"",
		" ",
		"foo bar  // baz\n taz",
		`https?: \/\/ [a-z]+ // host`,
		`foo \  bar`,
		`^ \Q a // b \E $ // comment`,
		`^ \Q a // b `,
		`a \`,
		"a // b",
		`[[:xdigit:] :]`,
		"\u00e4 \U0001f600 \\\u00e4",
		"a \xff\xfe b",
		`^ ${A} (?: \s+ ${B} )+ $`,
	} {
		f.Add(seed)
	}

	f.Fuzz(func(t *testing.T, s string) {
		got := grammar.Trim(s)

		// Trim only removes bytes, it never adds any
		if len(got) > len(s) {
			t.Fatalf("Trim(%q) = %q is longer than the input", s, got)
		}

		// valid UTF-8 stays valid UTF-8
		if utf8.ValidString(s) && !utf8.ValidString(got) {
			t.Fatalf("Trim(%q) = %q is not valid UTF-8", s, got)
		}

		// without backslash, slash and whitespace there is nothing to trim
		if !strings.ContainsAny(s, "\\/ \t\n\f\r") && got != s {
			t.Fatalf("Trim(%q) = %q, want unchanged", s, got)
		}
	})
}
