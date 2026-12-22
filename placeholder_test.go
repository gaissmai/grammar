package grammar_test

import (
	"errors"
	"testing"

	"github.com/gaissmai/grammar"
)

func TestEscapedPlaceholder(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name    string
		rule    string
		verb    bool
		wantRx  string
		match   []string
		nomatch []string
	}{
		{
			name:    "escaped dollar, no placeholder",
			rule:    `^ \${A} $`,
			wantRx:  `^\${A}$`,
			match:   []string{"${A}"},
			nomatch: []string{"d"},
		},
		{
			name:    "escaped dollar and braces, no placeholder",
			rule:    `^ \$\{A\} $`,
			wantRx:  `^\$\{A\}$`,
			match:   []string{"${A}"},
			nomatch: []string{"d"},
		},
		{
			name:    "escaped backslash before a placeholder",
			rule:    `^ \\${A} $`,
			wantRx:  `^\\d$`,
			match:   []string{`\d`},
			nomatch: []string{"${A}"},
		},
		{
			name:    "verbatim regexp with literal ${...}",
			rule:    `\${(\w+)}`,
			verb:    true,
			wantRx:  `\${(\w+)}`,
			match:   []string{"${abc}"},
			nomatch: []string{"abc"},
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			g := new(grammar.Grammar)
			checkErr(t, g.Add("A", `d`))

			if tc.verb {
				checkErr(t, g.AddVerbatim("RULE", tc.rule))
			} else {
				checkErr(t, g.Add("RULE", tc.rule))
			}

			checkErr(t, g.Compile())

			rx := g.MustRx("RULE")
			if rx.String() != tc.wantRx {
				t.Errorf("want: %s, got: %s", tc.wantRx, rx)
			}

			for _, s := range tc.match {
				if !rx.MatchString(s) {
					t.Errorf("%s should match %q", rx, s)
				}
			}

			for _, s := range tc.nomatch {
				if rx.MatchString(s) {
					t.Errorf("%s should not match %q", rx, s)
				}
			}
		})
	}
}

func TestBrokenPlaceholder(t *testing.T) {
	t.Parallel()

	for _, pattern := range []string{
		`a${}b`,     // empty name
		`${A b`,     // unclosed, after Trim ${Ab
		`${A`,       // unclosed at the end
		`${A{x}`,    // invalid name A{x
		`${1digit}`, // invalid name
		`${A-B}`,    // invalid name
	} {
		t.Run(pattern, func(t *testing.T) {
			t.Parallel()
			g := new(grammar.Grammar)

			if err := g.Add("RULE", pattern); !errors.Is(err, grammar.ErrInvalid) {
				t.Errorf("Add(%q): want ErrInvalid, got: %v", pattern, err)
			}

			if err := g.AddVerbatim("RULE", pattern); !errors.Is(err, grammar.ErrInvalid) {
				t.Errorf("AddVerbatim(%q): want ErrInvalid, got: %v", pattern, err)
			}
		})
	}
}
