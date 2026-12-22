package grammar_test

import (
	"errors"
	"regexp/syntax"
	"testing"

	"github.com/gaissmai/grammar"
)

func TestErrorsIs(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name string
		run  func() error
		want error
	}{
		{
			name: "invalid rule name",
			run: func() error {
				return new(grammar.Grammar).Add("1digit", `x`)
			},
			want: grammar.ErrInvalid,
		},
		{
			name: "invalid subrule name",
			run: func() error {
				return new(grammar.Grammar).Add("A", `${1digit}`)
			},
			want: grammar.ErrInvalid,
		},
		{
			name: "invalid regexp",
			run: func() error {
				g := new(grammar.Grammar)
				_ = g.Add("A", `(`)
				return g.Compile()
			},
			want: grammar.ErrInvalid,
		},
		{
			name: "duplicate rule",
			run: func() error {
				g := new(grammar.Grammar)
				_ = g.Add("A", `x`)
				return g.Add("A", `y`)
			},
			want: grammar.ErrDuplicate,
		},
		{
			name: "self reference",
			run: func() error {
				return new(grammar.Grammar).Add("A", `${A}`)
			},
			want: grammar.ErrSelfRef,
		},
		{
			name: "missing subrule",
			run: func() error {
				g := new(grammar.Grammar)
				_ = g.Add("A", `${B}`)
				return g.Compile()
			},
			want: grammar.ErrMissing,
		},
		{
			name: "missing rule in Rx",
			run: func() error {
				g := new(grammar.Grammar)
				_ = g.Compile()
				_, err := g.Rx("A")
				return err
			},
			want: grammar.ErrMissing,
		},
		{
			name: "cyclic reference",
			run: func() error {
				g := new(grammar.Grammar)
				_ = g.Add("A", `${B}`)
				_ = g.Add("B", `${A}`)
				return g.Compile()
			},
			want: grammar.ErrCyclic,
		},
		{
			name: "Pattern before compile",
			run: func() error {
				g := new(grammar.Grammar)
				_ = g.Add("A", `x`)
				_, err := g.Pattern("A")
				return err
			},
			want: grammar.ErrNotCompiled,
		},
		{
			name: "missing rule in Pattern",
			run: func() error {
				g := new(grammar.Grammar)
				_ = g.Compile()
				_, err := g.Pattern("A")
				return err
			},
			want: grammar.ErrMissing,
		},
		{
			name: "Rx before compile",
			run: func() error {
				g := new(grammar.Grammar)
				_ = g.Add("A", `x`)
				_, err := g.Rx("A")
				return err
			},
			want: grammar.ErrNotCompiled,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			err := tc.run()
			if !errors.Is(err, tc.want) {
				t.Errorf("want errors.Is(err, %v), got: %v", tc.want, err)
			}
		})
	}
}

func TestRegexpSyntaxError(t *testing.T) {
	t.Parallel()
	g := new(grammar.Grammar)
	checkErr(t, g.Add("A", `(`))

	err := g.Compile()
	if !errors.Is(err, grammar.ErrInvalid) {
		t.Errorf("want errors.Is(err, ErrInvalid), got: %v", err)
	}

	var serr *syntax.Error
	if !errors.As(err, &serr) {
		t.Fatalf("want errors.As(err, *syntax.Error), got: %v", err)
	}

	if serr.Code != syntax.ErrMissingParen {
		t.Errorf("want code %q, got: %q", syntax.ErrMissingParen, serr.Code)
	}
}

func TestCyclePath(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name  string
		rules map[string]string
		want  string
	}{
		{
			name:  "two rules",
			rules: map[string]string{"A": `${B}`, "B": `${A}`},
			want:  `grammar: rules A -> B -> A: has cyclic reference`,
		},
		{
			name: "three rules, the rest is acyclic",
			rules: map[string]string{
				"ONE": `${TWO}`, "TWO": `${TRE}`, "TRE": `${ONE}`,
				"X": `x`, "Y": `${X}`,
			},
			want: `grammar: rules ONE -> TWO -> TRE -> ONE: has cyclic reference`,
		},
		{
			name: "cycle not at the start of the path",
			rules: map[string]string{
				"A": `${B}`, "B": `${C}`, "C": `${D}`, "D": `${B}`,
			},
			want: `grammar: rules B -> C -> D -> B: has cyclic reference`,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			// map iteration order is random, the error must not depend on it
			for range 20 {
				g := new(grammar.Grammar)
				for name, pattern := range tc.rules {
					checkErr(t, g.Add(name, pattern))
				}

				err := g.Compile()
				if err == nil || err.Error() != tc.want {
					t.Fatalf("want: %s, got: %v", tc.want, err)
				}
			}
		})
	}
}

func TestMissingSubruleDeterministic(t *testing.T) {
	t.Parallel()

	rules := map[string]string{
		"A": `${OK}`, "B": `${MISS1}`, "C": `${MISS2}`, "OK": `x`,
	}
	want := `grammar: rule "B", subrule "MISS1": is missing`

	for range 20 {
		g := new(grammar.Grammar)
		for name, pattern := range rules {
			checkErr(t, g.Add(name, pattern))
		}

		err := g.Compile()
		if err == nil || err.Error() != want {
			t.Fatalf("want: %s, got: %v", want, err)
		}
	}
}

func TestRegexpErrorDeterministic(t *testing.T) {
	t.Parallel()

	rules := map[string]string{"A": `(`, "B": `)`, "C": `x`}
	want := `grammar: rule "A": is invalid, error parsing regexp: missing closing ): ` + "`(`"

	for range 20 {
		g := new(grammar.Grammar)
		for name, pattern := range rules {
			checkErr(t, g.Add(name, pattern))
		}

		err := g.Compile()
		if err == nil || err.Error() != want {
			t.Fatalf("want: %s, got: %v", want, err)
		}
	}
}

func TestMustRxPanics(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name    string
		compile bool
	}{
		{"missing rule", true},
		{"not compiled", false},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			g := new(grammar.Grammar)
			checkErr(t, g.Add("A", `x`))
			if tc.compile {
				checkErr(t, g.Compile())
			}

			defer func() {
				if recover() == nil {
					t.Error("expected panic")
				}
			}()

			name := "A"
			if tc.compile {
				name = "MISSING"
			}
			_ = g.MustRx(name)
		})
	}
}

func TestPatternEqualsRx(t *testing.T) {
	t.Parallel()
	g := new(grammar.Grammar)
	checkErr(t, g.Add("A", `a | b`))
	checkErr(t, g.Add("B", `^ (?: ${A} )+ $`))
	checkErr(t, g.Compile())

	for _, name := range []string{"A", "B"} {
		pattern, err := g.Pattern(name)
		checkErr(t, err)

		if rx := g.MustRx(name); rx.String() != pattern {
			t.Errorf("rule %s: Pattern %q != Rx %q", name, pattern, rx)
		}
	}
}

func TestPanicAfterCompile(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name string
		run  func(g *grammar.Grammar)
	}{
		{"Add after Compile", func(g *grammar.Grammar) { _ = g.Add("B", `y`) }},
		{"AddVerbatim after Compile", func(g *grammar.Grammar) { _ = g.AddVerbatim("B", `y`) }},
		{"Compile twice", func(g *grammar.Grammar) { _ = g.Compile() }},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			g := new(grammar.Grammar)
			checkErr(t, g.Add("A", `x`))
			checkErr(t, g.Compile())

			defer func() {
				if recover() == nil {
					t.Error("expected panic")
				}
			}()

			tc.run(g)
		})
	}
}

func TestCompileOnlyOnce(t *testing.T) {
	t.Parallel()

	newFailed := func(t *testing.T) *grammar.Grammar {
		t.Helper()
		g := new(grammar.Grammar)
		checkErr(t, g.Add("A", `a`))
		checkErr(t, g.Add("B", `( ${A}`))

		if err := g.Compile(); err == nil {
			t.Fatal("expected regexp error")
		}

		return g
	}

	t.Run("Rx after failed Compile", func(t *testing.T) {
		t.Parallel()
		g := newFailed(t)

		if _, err := g.Rx("A"); !errors.Is(err, grammar.ErrNotCompiled) {
			t.Errorf("want ErrNotCompiled, got: %v", err)
		}
	})

	tests := []struct {
		name string
		run  func(g *grammar.Grammar)
	}{
		{"Compile after failed Compile", func(g *grammar.Grammar) { _ = g.Compile() }},
		{"Add after failed Compile", func(g *grammar.Grammar) { _ = g.Add("C", `c`) }},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			g := newFailed(t)

			defer func() {
				if recover() == nil {
					t.Error("expected panic")
				}
			}()

			tc.run(g)
		})
	}
}

func TestMessages(t *testing.T) {
	t.Parallel()

	// all messages start with "grammar: ", the caller adds context
	var g grammar.Grammar
	checkErr(t, g.Add("A", `${B}`))

	want := `grammar: rule "A", subrule "B": is missing`
	if err := g.Compile(); err == nil || err.Error() != want {
		t.Errorf("want: %s, got: %v", want, err)
	}

	var g2 grammar.Grammar
	checkErr(t, g2.Add("A", `${B}`))
	checkErr(t, g2.Add("B", `${A}`))

	want = `grammar: rules A -> B -> A: has cyclic reference`
	if err := g2.Compile(); err == nil || err.Error() != want {
		t.Errorf("want: %s, got: %v", want, err)
	}

	defer func() {
		want := `grammar: Compile called twice`
		if r := recover(); r != want {
			t.Errorf("want panic: %s, got: %v", want, r)
		}
	}()

	_ = g2.Compile()
}

func TestMustRxPanicMessage(t *testing.T) {
	t.Parallel()
	var g grammar.Grammar
	checkErr(t, g.Add("A", `a`))
	checkErr(t, g.Compile())

	defer func() {
		want := `grammar: MustRx("X"): rule "X": is missing`
		if r := recover(); r != want {
			t.Errorf("want panic: %s, got: %v", want, r)
		}
	}()

	_ = g.MustRx("X")
}
