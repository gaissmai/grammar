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
	"regexp"
	"strings"
)

var (
	errMissing     = errors.New("is missing")
	errInvalid     = errors.New("is invalid")
	errDuplicate   = errors.New("is duplicate")
	errSelfRef     = errors.New("is self referencing")
	errCyclic      = errors.New("has cyclic reference")
	errCompiled    = errors.New("is already compiled")
	errNotCompiled = errors.New("is not compiled")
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
//   - An escaped whitespace character is kept as an explicit escape,
//     e.g. `\ ` (backslash space) becomes \x20 and backslash tab becomes \t.
//
// Trim is a helper function and would normally not be public,
// but it is also helpful if you don't want to build whole grammars,
// but just want to remove whitespace and comments from patterns.
func Trim(s string) string {
	var b strings.Builder
	b.Grow(len(s))

	for i := 0; i < len(s); i++ {
		c := s[i]

		switch {
		case c == '\\' && i+1 < len(s):
			next := s[i+1]
			i++

			switch {
			case next == 'Q':
				// copy \Q...\E verbatim, a missing \E quotes until the end
				end := strings.Index(s[i+1:], `\E`)
				if end < 0 {
					b.WriteString(s[i-1:])
					return b.String()
				}
				b.WriteString(s[i-1 : i+1+end+2])
				i += end + 2
			case isSpace(next):
				b.WriteString(escapeSpace(next))
			default:
				b.WriteByte(c)
				b.WriteByte(next)
			}

		case c == '/' && i+1 < len(s) && s[i+1] == '/':
			// skip comment until end of line, keep the newline for the next round
			end := strings.IndexByte(s[i:], '\n')
			if end < 0 {
				return b.String()
			}
			i += end - 1

		case isSpace(c):
			// skip whitespace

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

// escapeSpace returns the regexp escape sequence for the whitespace char c.
func escapeSpace(c byte) string {
	switch c {
	case '\t':
		return `\t`
	case '\n':
		return `\n`
	case '\f':
		return `\f`
	case '\r':
		return `\r`
	default:
		return `\x20`
	}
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

// AddVerbatim is similar to Add, but no trimming takes place.
// Use this method if whitespace is significant.
func (g *Grammar) AddVerbatim(name string, pattern string) error {
	return g.add(ruleName(name), pattern)
}

func (g *Grammar) add(ruleName ruleName, pattern string) error {
	if !ruleName.isValid() {
		return fmt.Errorf("grammar %q, rulename %q: %w", g.name, ruleName, errInvalid)
	}

	if g.compiled {
		return fmt.Errorf("grammar %q, can't add rule %q: %w", g.name, ruleName, errCompiled)
	}

	if _, ok := g.rules[ruleName]; ok {
		return fmt.Errorf("grammar %q, rule %q: %w", g.name, ruleName, errDuplicate)
	}

	r := &rule{name: ruleName, pattern: pattern}

	r.subrules = findSubrules(r)
	for _, subName := range r.subrules {
		if !subName.isValid() {
			return fmt.Errorf("grammar %q, rule %q, subrule %q: %w", g.name, ruleName, subName, errInvalid)
		}

		if subName == r.name {
			return fmt.Errorf("grammar %q, rule %q: %w", g.name, ruleName, errSelfRef)
		}
	}

	g.rules[ruleName] = r

	return nil
}

// Compile all rules in grammar. Resolve dependencies, interpolate strings and compile all rules to regexp.
func (g *Grammar) Compile() error {
	if g.compiled {
		return fmt.Errorf("grammar %q: %w", g.name, errCompiled)
	}

	// for all rules check if subrules exists in grammar
	for _, rule := range g.rules {
		for _, subName := range rule.subrules {
			if _, ok := g.rules[subName]; !ok {
				return fmt.Errorf("grammar %q, rule %q, subrule %q: %w", g.name, rule.name, subName, errMissing)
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
		return nil, fmt.Errorf("grammar %q, rule %q: %w", g.name, name, errMissing)
	}

	if !g.compiled {
		return nil, fmt.Errorf("grammar %q: %w", g.name, errNotCompiled)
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
