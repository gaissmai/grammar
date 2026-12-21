package grammar_test

import (
	"regexp"
	"testing"

	"github.com/gaissmai/grammar"
)

func TestTrim(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name  string
		input string
		want  string
	}{
		{
			name:  "whitespace",
			input: " ",
			want:  "",
		},
		{
			name: "complex",
			input: `
        foo bar  // baz
        taz asdf$
        42       // result
      `,
			want: "foobartazasdf$42",
		},
		{
			name:  "escaped slashes are no comment",
			input: `https?: \/\/ [a-z]+ // host`,
			want:  `https?:\/\/[a-z]+`,
		},
		{
			name:  "escaped space",
			input: `foo \  bar`,
			want:  `foo\x20bar`,
		},
		{
			name:  "escaped space must not glue to next char",
			input: `a\ d`,
			want:  `a\x20d`,
		},
		{
			name:  "escaped tab",
			input: "a\\\tb",
			want:  `a\tb`,
		},
		{
			name:  "all escaped whitespace chars",
			input: "\\ \\\t\\\n\\\f\\\r",
			want:  `\x20\t\n\f\r`,
		},
		{
			name:  "escaped backslash before space",
			input: `a\\ b`,
			want:  `a\\b`,
		},
		{
			name:  "quoted text is verbatim",
			input: `^ \Q a // b \E $ // comment`,
			want:  `^\Q a // b \E$`,
		},
		{
			name:  "quoted text without end",
			input: `^ \Q a // b `,
			want:  `^\Q a // b `,
		},
		{
			name:  "trailing backslash",
			input: `a \`,
			want:  `a\`,
		},
		{
			name:  "comment at end without newline",
			input: `a // b`,
			want:  `a`,
		},
		{
			name:  "whitespace in char class is removed",
			input: `[[:xdigit:] :]`,
			want:  `[[:xdigit:]:]`,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			got := grammar.Trim(tc.input)
			if got != tc.want {
				t.Errorf("strip: %q, want: %q, got: %q", tc.input, tc.want, got)
			}
		})
	}
}

func TestAddOneRule(t *testing.T) {
	t.Parallel()
	g := grammar.New("TEST")

	raw := `^ .* // test`
	checkErr(t, g.Add("ONE", raw))
	checkErr(t, g.Compile())

	rx, err := g.Rx("ONE")
	if err != nil {
		t.Fatal(err)
	}

	want := regexp.MustCompile(`^.*`)
	if rx.String() != want.String() {
		t.Errorf("Rx(): %q, want: %q, got: %q", raw, want, rx)
	}
}

func TestAdd(t *testing.T) {
	t.Parallel()
	g := grammar.New("TEST")

	raw := `^ .* // test`
	checkErr(t, g.Add("ONE", raw))

	// expect error
	if err := g.Add("ONE", raw); err == nil {
		t.Error("expected error adding duplicate rules")
	}
}

func TestRegexpCompile(t *testing.T) {
	t.Parallel()
	raw := `^ ( ` // <-- missing closing )

	g := grammar.New("TEST")
	checkErr(t, g.Add("ONE", raw))

	// expect error
	if err := g.Compile(); err == nil {
		t.Fatal(err)
	}
}

func TestMissingRule(t *testing.T) {
	t.Parallel()
	g := grammar.New("TEST")

	raw := `interpolate ${TWO} here`
	checkErr(t, g.Add("ONE", raw))

	// expect error
	err := g.Compile()
	if err == nil {
		t.Error("expected error, missing rule")
	}

	// expect error
	_, err = g.Rx("TWO")
	if err == nil {
		t.Error("expected error, missing rule")
	}

	// expect error
	_, err = g.Rx("ONE")
	if err == nil {
		t.Error("expected error, not compiled")
	}
}

func TestSelfReference(t *testing.T) {
	t.Parallel()
	g := grammar.New("TEST")

	raw := `interpolate ${ONE} here`

	// expect error
	if err := g.Add("ONE", raw); err == nil {
		t.Error("expected error, already compiled")
	}
}

func TestCyclicReference(t *testing.T) {
	t.Parallel()
	g := grammar.New("TEST")

	one := `interpolate ${TWO} here`
	two := `interpolate ${TRE} here`
	tre := `interpolate ${ONE} here`

	checkErr(t, g.Add("ONE", one))
	checkErr(t, g.Add("TWO", two))
	checkErr(t, g.Add("TRE", tre))

	// expect error
	if err := g.Compile(); err == nil {
		t.Error("expected error, cyclic reference")
	}
}

func TestCompile(t *testing.T) {
	t.Parallel()
	g := grammar.New("TEST")

	raw := ``
	checkErr(t, g.Add("ONE", raw))
	checkErr(t, g.Compile())

	// expect error, already compiled
	err := g.Add("TWO", raw)
	if err == nil {
		t.Error("expected error, already compiled")
	}
	// expect error, already compiled
	err = g.Compile()
	if err == nil {
		t.Error("expected error, already compiled")
	}
}

func TestSubruleName(t *testing.T) {
	t.Parallel()
	tests := []struct {
		input      string
		expectFail bool
	}{
		{" ", false},                // no variable at all
		{" ${Ident} ", false},       // identifier
		{" ${_underscore} ", false}, // identifier starting with underscore
		{" ${1digit} ", true},       // not allowed, starts with digit
		{" ${Iden)t}} ", true},      // typo
	}

	for _, tc := range tests {
		g := grammar.New("TESTS")

		t.Run(tc.input, func(t *testing.T) {
			t.Parallel()
			err := g.Add("RULE", tc.input)
			if tc.expectFail && err == nil {
				t.Fatalf("Add(): %q, want: error, got: %q", tc.input, err)
			}

			if !tc.expectFail && err != nil {
				t.Fatalf("Add(): %q, want: success, got: %q", tc.input, err)
			}
		})
	}
}

func TestRuleName(t *testing.T) {
	t.Parallel()
	tests := []struct {
		input      string
		expectFail bool
	}{
		{"", true},             // empty string
		{"Ident", false},       // valid
		{"_underscore", false}, // valid
		{"1digit", true},       // not allowed, starts with digit
		{"hy-phen", true},      // not allowed, has hyphen
		{"Iden)t", true},       // typo
	}

	for _, tc := range tests {
		g := grammar.New("TESTS")

		t.Run(tc.input, func(t *testing.T) {
			t.Parallel()
			err := g.Add(tc.input, "any pattern")
			if tc.expectFail && err == nil {
				t.Fatalf("Add(): %q, want: error, got: %q", tc.input, err)
			}

			if !tc.expectFail && err != nil {
				t.Fatalf("Add(): %q, want: success, got: %q", tc.input, err)
			}
		})
	}
}

func TestIP(t *testing.T) {
	t.Parallel()
	rawIP := ` ${LikeIPv4} | ${LikeIPv6} `

	rawIPv4 := ` \d{1,3} \. \d{1,3} \. \d{1,3} \. \d{1,3} ` // just to feed netip.ParseAddr

	rawIPv6 := `(?:                                   // very minimalistic, just to feed netip.ParseAddr
                  [[:xdigit:] :]+ : [[:xdigit:] :]+ // hexdigits and colon, NO dot, no IP4in6
                |
                  ::                                // unspecified IPv6 against all regular rules
              )`

	g := grammar.New("IP")
	checkErr(t, g.Add("LikeIP", rawIP))
	checkErr(t, g.Add("LikeIPv4", rawIPv4))
	checkErr(t, g.Add("LikeIPv6", rawIPv6))
	checkErr(t, g.Compile())

	rx, err := g.Rx("LikeIP")
	if err != nil {
		t.Fatal(err)
	}

	got := rx.String() //nolint:ifshort // for clarity
	want := `\d{1,3}\.\d{1,3}\.\d{1,3}\.\d{1,3}|(?:[[:xdigit:]:]+:[[:xdigit:]:]+|::)`

	if want != got {
		t.Errorf("minimalistic IP rules\nwant: %s\ngot: %s\n", want, got)
	}
}

func TestInterpolationPlain(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name    string
		sub     string
		rule    string
		match   []string
		nomatch []string
		wantRx  string
	}{
		{
			name:    "alternation, plain text substitution",
			sub:     `a | b`,
			rule:    `^ ${SUB} $`,
			match:   []string{"a", "b", "xxb", "axx"},
			nomatch: []string{"x"},
			wantRx:  `^a|b$`,
		},
		{
			name:    "alternation, grouped in subrule",
			sub:     `(?: a | b )`,
			rule:    `^ ${SUB} $`,
			match:   []string{"a", "b"},
			nomatch: []string{"ab", "xxb", "axx"},
			wantRx:  `^(?:a|b)$`,
		},
		{
			name:    "alternation, grouped at place of use",
			sub:     `a | b`,
			rule:    `^ (?: ${SUB} ) $`,
			match:   []string{"a", "b"},
			nomatch: []string{"ab", "xxb", "axx"},
			wantRx:  `^(?:a|b)$`,
		},
		{
			name:    "quantifier, grouped at place of use",
			sub:     `ab`,
			rule:    `^ (?: ${SUB} )+ $`,
			match:   []string{"ab", "abab"},
			nomatch: []string{"abb", "a"},
			wantRx:  `^(?:ab)+$`,
		},
		{
			name:    "fragment of a char class",
			sub:     `a-f`,
			rule:    `^ [${SUB}]+ $`,
			match:   []string{"a", "cafe"},
			nomatch: []string{"?:", "x"},
			wantRx:  `^[a-f]+$`,
		},
		{
			name:    "inside quoted text",
			sub:     `a`,
			rule:    `^ \Q${SUB}\E $`,
			match:   []string{"a"},
			nomatch: []string{"(?:a)"},
			wantRx:  `^\Qa\E$`,
		},
		{
			name:    "unterminated quote in subrule quotes the rest",
			sub:     `\Qa.b`,
			rule:    `^ ${SUB} x $`,
			match:   []string{"a.bx$"},
			nomatch: []string{"a.bx", "axbx"},
			wantRx:  `^\Qa.bx$`,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			g := grammar.New("TEST")
			checkErr(t, g.Add("SUB", tc.sub))
			checkErr(t, g.Add("RULE", tc.rule))
			checkErr(t, g.Compile())

			rx, err := g.Rx("RULE")
			checkErr(t, err)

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

func TestLiteralPlaceholder(t *testing.T) {
	t.Parallel()

	// an escaped placeholder is no subrule, Compile must not miss it
	g := grammar.New("TEST")
	checkErr(t, g.Add("RULE", `^ \$\{X\} $`))
	checkErr(t, g.Compile())

	rx, err := g.Rx("RULE")
	checkErr(t, err)

	if want := `^\$\{X\}$`; rx.String() != want {
		t.Errorf("want: %s, got: %s", want, rx)
	}

	if !rx.MatchString("${X}") {
		t.Errorf("%s should match %q", rx, "${X}")
	}
}

func TestQuotedPlaceholderIsReplaced(t *testing.T) {
	t.Parallel()

	// placeholders inside \Q...\E are subrules, too
	g := grammar.New("TEST")
	checkErr(t, g.Add("RULE", `^ \Q// ${MISSING}\E $`))

	if err := g.Compile(); err == nil {
		t.Error("expected error, missing subrule inside \\Q...\\E")
	}
}

func TestInterpolationSimilarNames(t *testing.T) {
	t.Parallel()
	g := grammar.New("TEST")
	checkErr(t, g.Add("A", `x`))
	checkErr(t, g.Add("AB", `y`))
	checkErr(t, g.Add("RULE", `${AB}${A}${AB}`))
	checkErr(t, g.Compile())

	rx, err := g.Rx("RULE")
	checkErr(t, err)

	if want := `yxy`; rx.String() != want {
		t.Errorf("want: %s, got: %s", want, rx)
	}
}

func checkErr(t *testing.T, err error) {
	t.Helper()
	if err != nil {
		t.Fatal(err)
	}
}
