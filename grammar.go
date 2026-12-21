// Package grammar allows defining regexp rules with comments, whitespace and
// newlines to make them less dense, and easier to read:
/*
  	`                     // a NUMBER
  	 [+-]?                // first, match an optional sign
  	 (                    // then match integers or f.p. mantissas:
  	     \d+\.\d+         // mantissa of the form a.b
  	    |\d+\.            // mantissa of the form a.
  	    |\.\d+            // mantissa of the form .b
  	    |\d+              // integer of the form a
  	 )
  	 ( [eE] [+-]? \d+ )?  // finally, optionally match an exponent
  	`

   result: [+-]?(\d+\.\d+|\d+\.|\.\d+|\d+)([eE][+-]?\d+)?

   Complex rules can be assembled by simpler rules (subrules) using string interpolation.

  	 `
  	  ^
  	    ${NUMBER}        // start with number
  	    (?:              // don't capture
  	      \s+ ${NUMBER}  // followed by one or more numbers, separated by whitespace
  	    )+
  	 $
  	`
   The interpolation is a plain text substitution, like a macro.
   Group a subrule with (?:...) if it must act as a unit, either in the
   subrule itself or at the place of use: with A = `a|b` the rule `^${A}$`
   becomes `^a|b$`, write A = `(?:a|b)` or `^(?:${A})$` instead.
   Plain substitution allows subrules as fragments of a character
   class, e.g. A = `a-f` in `[${A}]`. A \Q in a subrule must be closed
   with \E, otherwise it quotes the rest of the rule.
   Placeholders are replaced everywhere, also inside \Q...\E.
   For a literal ${X} write \$\{X\} outside of \Q...\E.
*/
// Any number of rules can be added to a grammar, dependent or independent,
// as long as there are no cyclic dependencies.
package grammar

import (
	"errors"
	"fmt"
	"maps"
	"regexp"
	"slices"
	"strings"
)

// Errors returned by the methods of Grammar, wrapped with the names of
// the grammar, the rule and the subrule. Test for them with errors.Is.
var (
	// ErrMissing is returned if a rule or a subrule is not in the grammar.
	ErrMissing = errors.New("is missing")

	// ErrInvalid is returned for an invalid rule or subrule name.
	ErrInvalid = errors.New("is invalid")

	// ErrDuplicate is returned if a rule with the same name is already added.
	ErrDuplicate = errors.New("is duplicate")

	// ErrSelfRef is returned if a rule uses itself as subrule.
	ErrSelfRef = errors.New("is self referencing")

	// ErrCyclic is returned if the rules have a cyclic dependency,
	// the error message shows the cycle as path, e.g. A -> B -> A.
	ErrCyclic = errors.New("has cyclic reference")

	// ErrCompiled is returned by Add, AddVerbatim and Compile
	// if the grammar is already compiled.
	ErrCompiled = errors.New("is already compiled")

	// ErrNotCompiled is returned by Rx if the grammar is not compiled.
	ErrNotCompiled = errors.New("is not compiled")
)

// Make rule names type safe, too many strings on the road.
type ruleName string

// isValid reports whether the rulename adheres to a certain pattern.
func (name ruleName) isValid() bool {
	return rxMatchSubRuleStrict.MatchString(string(name))
}

// substitute/interpolate ${SUBRULE} with final string.
type replaceMap map[ruleName]string

var (
	// regexps for interpolation.
	rxGrepSubRuleRelaxed = regexp.MustCompile(Trim(`\$\{ (?P<SUBRULE> [^{}]+ ) \}`))
	rxMatchSubRuleStrict = regexp.MustCompile(Trim(`^ [a-zA-Z_] \w* $`))
)

// Trim removes all comments and whitespace from s.
//
// Comments start with // and run until the end of the line.
// Whitespace is the same set as \s in regexp: [\t\n\f\r ].
//
// Some parts of the pattern are protected:
//
//   - \Q...\E quoted text is kept verbatim, including whitespace and //.
//   - Escaped characters are kept, e.g. \/\/ is not a comment.
//   - An escaped whitespace character is kept, e.g. `\ ` (backslash space)
//     stays `\ ` and matches a literal space in regexp.
//
// Non-ASCII characters are copied unchanged, Unicode whitespace like
// U+00A0 (no-break space) is not removed, same as \s in regexp.
//
// Trim is a helper function and would normally not be public,
// but it is also helpful if you don't want to build whole grammars,
// but just want to remove whitespace and comments from patterns.
func Trim(s string) string {
	var b strings.Builder
	b.Grow(len(s))

	// The loop runs over bytes, not runes, and this is safe for UTF-8:
	// all bytes Trim looks for (backslash, slash, Q, E and the whitespace
	// set) are ASCII, and in UTF-8 every byte of a multi-byte character
	// is >= 0x80, so it can never be mistaken for one of them. Multi-byte
	// characters, and even invalid UTF-8, end up byte by byte in the
	// default case and are copied unchanged.
	for i := 0; i < len(s); i++ {
		c := s[i]

		switch {
		// A backslash with at least one more byte: an escape sequence.
		// A trailing backslash at the very end falls through to the
		// default case and is copied, regexp.Compile reports it later.
		case c == '\\' && i+1 < len(s):
			next := s[i+1]
			i++ // consume the escaped byte, i points now to next

			switch next {
			// \Q starts quoted text, copy everything up to and including
			// the closing \E verbatim: whitespace, // and even ${NAME}
			// placeholders inside stay untouched by Trim.
			case 'Q':
				end := strings.Index(s[i+1:], `\E`)

				// no \E: like in regexp, \Q quotes until the end of s
				if end < 0 {
					b.WriteString(s[i-1:])
					return b.String()
				}

				// s[i-1] is the backslash of \Q, s[i+1+end:i+1+end+2] is \E
				b.WriteString(s[i-1 : i+1+end+2])

				// continue after \E, the loop increment skips the E
				i += end + 2

			// Every escape is copied as is, e.g. \/ or \$ or \d.
			// This protects \/\/ from being taken as a comment.
			//
			// An escaped whitespace is kept, too: regexp takes every
			// ASCII char that is not a letter or digit after a backslash
			// as literal, so `\ ` matches a space. Before, the space was
			// removed and `a\ d` was silently turned into `a\d`.
			//
			// If next is
			// the first byte of a multi-byte char, the remaining bytes are
			// copied by the default case.
			default:
				b.WriteByte(c)
				b.WriteByte(next)
			}

		// Two slashes start a comment, skip until the end of the line.
		case c == '/' && i+1 < len(s) && s[i+1] == '/':
			end := strings.IndexByte(s[i:], '\n')

			// comment in the last line, nothing left to copy
			if end < 0 {
				return b.String()
			}

			// continue at the newline, it is skipped as whitespace
			// in the next round, the loop increment points i to it
			i += end - 1

		// Unescaped whitespace outside of \Q...\E is removed.
		case isSpace(c):

		// Everything else is copied, this includes all bytes of
		// non-ASCII characters.
		default:
			b.WriteByte(c)
		}
	}

	return b.String()
}

// isSpace reports whether c is in the same set as \s in regexp.
func isSpace(c byte) bool {
	switch c {
	case ' ', '\t', '\n', '\f', '\r':
		return true
	}
	return false
}

// Grammar is a container for related and maybe dependent rules.
// Subrules are string interpolated in other rules before compiling to regexp.
type Grammar struct {
	name     string             // give the grammar a name
	rules    map[ruleName]*rule // the map of all rules, the rule name is the key
	compiled bool               // all dependencies are resolved und all rules are compiled
}

// rule is a container for a regexp, based on a raw string, ?trimmed?,
// parsed and interpolated with regexp strings from other rules in same grammar.
type rule struct {
	name     ruleName       // give the rule a name
	subrules []ruleName     // a slice of all ${SUBRULE} the rule depends on
	pattern  string         // the input, trimmed or unaltered
	final    string         // all subrules interpolated
	rx       *regexp.Regexp // the compiled regexp
}

// New initializes a new grammar.
func New(name string) *Grammar {
	return &Grammar{
		name:  name,
		rules: make(map[ruleName]*rule),
	}
}

// Add rule to grammar, returns error if rule with same name already exists
// or grammar is already compiled. The pattern string gets trimmed.
func (g *Grammar) Add(name string, pattern string) error {
	return g.add(ruleName(name), Trim(pattern))
}

// AddVerbatim is similar to Add, but the pattern is taken as is,
// no comments and whitespace are removed.
//
// Use AddVerbatim for an existing regexp that should be taken over
// unchanged, e.g. one with many significant spaces or with // in URLs.
// With Add each of them would have to be escaped as `\ ` or `\/\/`.
//
// For a readable pattern with comments and just a few significant
// spaces, prefer Add and escape the spaces with a backslash.
//
// ${NAME} placeholders are interpolated in verbatim rules, too, and
// a verbatim rule can be used as a subrule in other rules.
func (g *Grammar) AddVerbatim(name string, pattern string) error {
	return g.add(ruleName(name), pattern)
}

func (g *Grammar) add(ruleName ruleName, pattern string) error {
	if !ruleName.isValid() {
		return fmt.Errorf("grammar %q, rulename %q: %w", g.name, ruleName, ErrInvalid)
	}

	if g.compiled {
		return fmt.Errorf("grammar %q, can't add rule %q: %w", g.name, ruleName, ErrCompiled)
	}

	if _, ok := g.rules[ruleName]; ok {
		return fmt.Errorf("grammar %q, rule %q: %w", g.name, ruleName, ErrDuplicate)
	}

	r := &rule{name: ruleName, pattern: pattern}

	r.subrules = findSubrules(r)
	for _, subName := range r.subrules {
		if !subName.isValid() {
			return fmt.Errorf("grammar %q, rule %q, subrule %q: %w", g.name, ruleName, subName, ErrInvalid)
		}

		if subName == r.name {
			return fmt.Errorf("grammar %q, rule %q: %w", g.name, ruleName, ErrSelfRef)
		}
	}

	g.rules[ruleName] = r

	return nil
}

// sortedNames returns the rule names in sorted order.
func (g *Grammar) sortedNames() []ruleName {
	return slices.Sorted(maps.Keys(g.rules))
}

// Compile all rules in grammar. Resolve dependencies, interpolate strings and compile all rules to regexp.
func (g *Grammar) Compile() error {
	if g.compiled {
		return fmt.Errorf("grammar %q: %w", g.name, ErrCompiled)
	}

	// for all rules check if subrules exists in grammar,
	// in sorted order for deterministic error messages
	for _, name := range g.sortedNames() {
		rule := g.rules[name]
		for _, subName := range rule.subrules {
			if _, ok := g.rules[subName]; !ok {
				return fmt.Errorf("grammar %q, rule %q, subrule %q: %w", g.name, rule.name, subName, ErrMissing)
			}
		}
	}

	sorted, err := g.toposort()
	if err != nil {
		return err
	}

	for _, ruleName := range sorted {
		rule := g.rules[ruleName]

		replace := replaceMap{}

		// build replace map: replace ${SUBRULE} with final string of SUBRULE
		for _, subruleName := range rule.subrules {
			subrule := g.rules[subruleName]
			replace[subruleName] = subrule.final
		}

		// and now replace the subrules and compile the pattern to regexp
		if err := rule.compile(replace); err != nil {
			return fmt.Errorf("grammar %q, %w", g.name, err)
		}
	}

	g.compiled = true

	return nil
}

// compile the regexp for rule, but before replace all subrules with their final string.
func (r *rule) compile(replace replaceMap) error {
	if r.rx != nil {
		panic("logic error, rule is already compiled")
	}

	// replace the subrules with their final string, plain text substitution
	oldnew := make([]string, 0, 2*len(replace))
	for subrule, final := range replace {
		oldnew = append(oldnew, "${"+string(subrule)+"}", final)
	}
	s := strings.NewReplacer(oldnew...).Replace(r.pattern)
	r.final = s

	var err error
	r.rx, err = regexp.Compile(r.final)
	if err != nil {
		return fmt.Errorf("regexp compilation of rule %q, %w", r.name, err)
	}

	return nil
}

// Rx returns the compiled regexp for named rule or error if rule is not added or not compiled.
func (g *Grammar) Rx(name string) (*regexp.Regexp, error) {
	r, ok := g.rules[ruleName(name)]
	if !ok {
		return nil, fmt.Errorf("grammar %q, rule %q: %w", g.name, name, ErrMissing)
	}

	if !g.compiled {
		return nil, fmt.Errorf("grammar %q: %w", g.name, ErrNotCompiled)
	}

	return r.rx, nil
}

// findSubrules is a helper to find all ${RULENAME} in string and returns the slice of ruleNames or nil.
func findSubrules(r *rule) []ruleName {
	var result []ruleName

	for _, matches := range rxGrepSubRuleRelaxed.FindAllStringSubmatch(r.pattern, -1) {
		for i, captureGroup := range rxGrepSubRuleRelaxed.SubexpNames() {
			// index 0 is always the empty string
			if i == 0 {
				continue
			}

			if captureGroup != "SUBRULE" {
				panic("logic error, unexpected named capture group: " + captureGroup)
			}

			result = append(result, ruleName(matches[i]))
		}
	}

	return result
}
