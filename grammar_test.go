package grammar_test

import (
	"errors"
	"regexp"
	"sync"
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
			want:  `foo\ bar`,
		},
		{
			name:  "escaped space must not glue to next char",
			input: `a\ d`,
			want:  `a\ d`,
		},
		{
			name:  "escaped tab",
			input: "a\\\tb",
			want:  "a\\\tb",
		},
		{
			name:  "all escaped whitespace chars",
			input: "\\ \\\t\\\n\\\f\\\r",
			want:  "\\ \\\t\\\n\\\f\\\r",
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

func TestTrimUnicode(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name  string
		input string
		want  string
	}{
		{
			name:  "multi-byte chars are kept",
			input: "  \u00e4\u00f6\u00fc \u00df \u20ac  // Umlaute",
			want:  "\u00e4\u00f6\u00fc\u00df\u20ac",
		},
		{
			name:  "4-byte emoji",
			input: "a \U0001f600 b",
			want:  "a\U0001f600b",
		},
		{
			name:  "escaped multi-byte char",
			input: "\\\u00e4 \\\U0001f600",
			want:  "\\\u00e4\\\U0001f600",
		},
		{
			name:  "multi-byte chars in quoted text",
			input: "^ \\Q \u00e4 // \u20ac \\E $",
			want:  "^\\Q \u00e4 // \u20ac \\E$",
		},
		{
			name:  "multi-byte chars in comment",
			input: "a // \u00e4 \u20ac \U0001f600\n b",
			want:  "ab",
		},
		{
			name:  "vertical tab is not removed, like \\s in regexp",
			input: "a\vb c",
			want:  "a\vbc",
		},
		{
			name:  "unicode whitespace is not removed, like \\s in regexp",
			input: "a\u00a0b\u2003c\u3000d",
			want:  "a\u00a0b\u2003c\u3000d",
		},
		{
			name:  "invalid UTF-8 is copied unchanged",
			input: "a \xff\xfe b",
			want:  "a\xff\xfeb",
		},
		{
			name:  "char class with multi-byte chars",
			input: "[ \u00e4-\u00fc ]+",
			want:  "[\u00e4-\u00fc]+",
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			got := grammar.Trim(tc.input)
			if got != tc.want {
				t.Errorf("Trim(%q), want: %q, got: %q", tc.input, tc.want, got)
			}
		})
	}
}

func TestTrimUnicodeMatch(t *testing.T) {
	t.Parallel()
	g := new(grammar.Grammar)
	checkErr(t, g.Add("UMLAUT", "[ \u00e4\u00f6\u00fc\u00c4\u00d6\u00dc\u00df ]"))
	checkErr(t, g.Add("WORD", `^ (?: [a-z] | ${UMLAUT} )+ $ // German word`))
	checkErr(t, g.Compile())

	rx, err := g.Rx("WORD")
	checkErr(t, err)

	for _, s := range []string{"stra\u00dfe", "m\u00fcller", "\u00e4\u00f6\u00fc"} {
		if !rx.MatchString(s) {
			t.Errorf("%s should match %q", rx, s)
		}
	}

	if rx.MatchString("\u20acuro") {
		t.Errorf("%s should not match %q", rx, "\u20acuro")
	}
}

func TestEscapedSpaceMatches(t *testing.T) {
	t.Parallel()
	g := new(grammar.Grammar)
	checkErr(t, g.Add("RULE", `^ foo \  bar $ // escaped space is significant`))
	checkErr(t, g.Compile())

	rx, err := g.Rx("RULE")
	checkErr(t, err)

	if !rx.MatchString("foo bar") {
		t.Errorf("%s should match %q", rx, "foo bar")
	}

	if rx.MatchString("foobar") {
		t.Errorf("%s should not match %q", rx, "foobar")
	}
}

func TestAddOneRule(t *testing.T) {
	t.Parallel()
	g := new(grammar.Grammar)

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
	g := new(grammar.Grammar)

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

	g := new(grammar.Grammar)
	checkErr(t, g.Add("ONE", raw))

	// expect error
	if err := g.Compile(); err == nil {
		t.Fatal(err)
	}
}

func TestMissingRule(t *testing.T) {
	t.Parallel()
	g := new(grammar.Grammar)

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
	g := new(grammar.Grammar)

	raw := `interpolate ${ONE} here`

	// expect error
	if err := g.Add("ONE", raw); err == nil {
		t.Error("expected error, self reference")
	}
}

func TestCyclicReference(t *testing.T) {
	t.Parallel()
	g := new(grammar.Grammar)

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
		g := new(grammar.Grammar)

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
		g := new(grammar.Grammar)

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

	g := new(grammar.Grammar)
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
			g := new(grammar.Grammar)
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
	g := new(grammar.Grammar)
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
	g := new(grammar.Grammar)
	checkErr(t, g.Add("RULE", `^ \Q// ${MISSING}\E $`))

	if err := g.Compile(); err == nil {
		t.Error("expected error, missing subrule inside \\Q...\\E")
	}
}

func TestInterpolationSimilarNames(t *testing.T) {
	t.Parallel()
	g := new(grammar.Grammar)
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

func TestDuplicateSubrules(t *testing.T) {
	t.Parallel()
	g := new(grammar.Grammar)
	checkErr(t, g.Add("A", `x`))
	checkErr(t, g.Add("B", `y`))
	checkErr(t, g.Add("RULE", `${A}${B}${A}${A}`))
	checkErr(t, g.Compile())

	rx, err := g.Rx("RULE")
	checkErr(t, err)

	if want := `xyxx`; rx.String() != want {
		t.Errorf("want: %s, got: %s", want, rx)
	}
}

func TestDuplicateCaptureNames(t *testing.T) {
	t.Parallel()
	g := new(grammar.Grammar)
	checkErr(t, g.Add("NUM", `(?P<num> \d+ )`))
	checkErr(t, g.Add("PAIR", `^ ${NUM} - ${NUM} $`))
	checkErr(t, g.Compile())

	rx, err := g.Rx("PAIR")
	checkErr(t, err)

	// the name appears twice, SubexpIndex returns the leftmost one
	m := rx.FindStringSubmatch("1-2")
	if m == nil || m[rx.SubexpIndex("num")] != "1" {
		t.Errorf("want leftmost submatch %q, got: %v", "1", m)
	}
}

func checkErr(t *testing.T, err error) {
	t.Helper()
	if err != nil {
		t.Fatal(err)
	}
}

func TestZeroValue(t *testing.T) {
	t.Parallel()
	var g grammar.Grammar
	checkErr(t, g.Add("A", `a`))
	checkErr(t, g.Add("B", `^ ${A}+ $`))
	checkErr(t, g.Compile())

	if !g.MustRx("B").MatchString("aaa") {
		t.Error("zero value grammar should work")
	}
}

func TestConcurrentRead(t *testing.T) {
	t.Parallel()
	g := new(grammar.Grammar)
	checkErr(t, g.Add("A", `a | b`))
	checkErr(t, g.Add("B", `^ (?: ${A} )+ $`))
	checkErr(t, g.Compile())

	var wg sync.WaitGroup
	for range 8 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for range 100 {
				rx, err := g.Rx("B")
				if err != nil || !rx.MatchString("abba") {
					t.Error("concurrent Rx failed")
					return
				}
				if _, err := g.Pattern("A"); err != nil {
					t.Error(err)
					return
				}
				_ = g.MustRx("A").MatchString("a")
			}
		}()
	}
	wg.Wait()
}

func TestGotchas(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name    string
		sub     string
		rule    string
		wantRx  string
		match   []string
		nomatch []string
	}{
		{
			name:    "flags in a subrule leak into the parent rule",
			sub:     `(?i) a`,
			rule:    `^ ${SUB} b $`,
			wantRx:  `^(?i)ab$`,
			match:   []string{"ab", "AB"},
			nomatch: []string{"ac"},
		},
		{
			name:    "scoped flags stay in the subrule",
			sub:     `(?i: a )`,
			rule:    `^ ${SUB} b $`,
			wantRx:  `^(?i:a)b$`,
			match:   []string{"ab", "Ab"},
			nomatch: []string{"AB"},
		},
		{
			name:    "whitespace in a char class is removed",
			sub:     `[a-z ]`,
			rule:    `^ ${SUB}+ $`,
			wantRx:  `^[a-z]+$`,
			match:   []string{"abc"},
			nomatch: []string{"a b"},
		},
		{
			name:    "escaped space in a char class is kept",
			sub:     `[a-z\ ]`,
			rule:    `^ ${SUB}+ $`,
			wantRx:  `^[a-z\ ]+$`,
			match:   []string{"a b"},
			nomatch: []string{"a-b"},
		},
		{
			name:    "escaped slash in a char class is no comment",
			sub:     `[^\/]`,
			rule:    `^ ${SUB}+ $`,
			wantRx:  `^[^\/]+$`,
			match:   []string{"abc"},
			nomatch: []string{"a/b"},
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			g := new(grammar.Grammar)
			checkErr(t, g.Add("SUB", tc.sub))
			checkErr(t, g.Add("RULE", tc.rule))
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

func TestCommentInCharClass(t *testing.T) {
	t.Parallel()

	// documented trap: // is a comment also inside a char class
	if got := grammar.Trim(`[^//] x`); got != `[^` {
		t.Errorf("want: %q, got: %q", `[^`, got)
	}
}

func TestPlaceholderWithSpaces(t *testing.T) {
	t.Parallel()

	// Add trims the spaces, AddVerbatim not
	g := new(grammar.Grammar)
	checkErr(t, g.Add("A", `a`))
	checkErr(t, g.Add("B", `${ A }`))
	checkErr(t, g.Compile())

	if got := g.MustRx("B").String(); got != `a` {
		t.Errorf("want: a, got: %s", got)
	}

	g = new(grammar.Grammar)
	checkErr(t, g.Add("A", `a`))
	if err := g.AddVerbatim("B", `${ A }`); !errors.Is(err, grammar.ErrInvalid) {
		t.Errorf("want ErrInvalid, got: %v", err)
	}
}
