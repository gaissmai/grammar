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

	// ErrNotCompiled is returned by Rx if the grammar is not compiled.
	ErrNotCompiled = errors.New("is not compiled")
)

var (
	// regexps for interpolation.
	rxGrepSubRuleRelaxed = regexp.MustCompile(Trim(`\$\{ (?P<SUBRULE> [^{}]+ ) \}`))
	rxMatchSubRuleStrict = regexp.MustCompile(Trim(`^ [a-zA-Z_] \w* $`))
)

// state of a grammar, Compile moves it from building to compiled or failed.
type state uint8

const (
	building state = iota // rules can be added, Compile not yet called
	compiled              // Compile succeeded, Rx, MustRx and Pattern work
	failed                // Compile failed, the grammar is unusable
)

// Grammar is a container for related and maybe dependent rules.
// Subrules are string interpolated in other rules before compiling to regexp.
//
// Add, AddVerbatim and Compile must not be called concurrently. After a
// successful Compile the grammar is read-only, and Rx, MustRx and
// Pattern are safe for concurrent use.
type Grammar struct {
	name  string           // give the grammar a name
	rules map[string]*rule // the map of all rules, the rule name is the key
	state state            // building, compiled or failed
}

// rule is a container for a regexp, based on a raw string, ?trimmed?,
// parsed and interpolated with regexp strings from other rules in same grammar.
type rule struct {
	name     string         // give the rule a name
	subrules []string       // a slice of all ${SUBRULE} the rule depends on
	pattern  string         // the input, trimmed or unaltered
	final    string         // all subrules interpolated
	rx       *regexp.Regexp // the compiled regexp
}

// substitute/interpolate ${SUBRULE} with final string.
type replaceMap map[string]string

// New initializes a new grammar.
func New(name string) *Grammar {
	return &Grammar{
		name:  name,
		rules: make(map[string]*rule),
	}
}

// Add rule to grammar, returns an error if the rule name is invalid or a
// rule with the same name already exists. The pattern string gets trimmed.
//
// Add panics if Compile was already called, this is a logic error.
func (g *Grammar) Add(name string, pattern string) error {
	return g.add(name, Trim(pattern))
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
//
// AddVerbatim panics if Compile was already called, like Add.
func (g *Grammar) AddVerbatim(name string, pattern string) error {
	return g.add(name, pattern)
}

func (g *Grammar) add(name string, pattern string) error {
	if g.state != building {
		panic(fmt.Sprintf("grammar %q: rule %q added after Compile", g.name, name))
	}

	if !isValidName(name) {
		return fmt.Errorf("grammar %q, rulename %q: %w", g.name, name, ErrInvalid)
	}

	if _, ok := g.rules[name]; ok {
		return fmt.Errorf("grammar %q, rule %q: %w", g.name, name, ErrDuplicate)
	}

	r := &rule{name: name, pattern: pattern}

	r.subrules = findSubrules(r)
	for _, subName := range r.subrules {
		if !isValidName(subName) {
			return fmt.Errorf("grammar %q, rule %q, subrule %q: %w", g.name, name, subName, ErrInvalid)
		}

		if subName == r.name {
			return fmt.Errorf("grammar %q, rule %q: %w", g.name, name, ErrSelfRef)
		}
	}

	g.rules[name] = r

	return nil
}

// sortedNames returns the rule names in sorted order.
func (g *Grammar) sortedNames() []string {
	return slices.Sorted(maps.Keys(g.rules))
}

// Compile all rules in grammar. Resolve dependencies, interpolate strings and compile all rules to regexp.
//
// Every rule is compiled on its own, so every rule, also one that is only
// used as subrule, must be a valid regexp by itself. A fragment like
// `\d+)` is rejected, even if the rule using it would be valid as a whole.
//
// Compile must be called exactly once. A second call panics, also after a
// failed Compile, this is a logic error. After a failed Compile the grammar
// is unusable: Rx returns ErrNotCompiled and Add panics. Fix the rules in
// the source code instead.
func (g *Grammar) Compile() error {
	if g.state != building {
		panic(fmt.Sprintf("grammar %q: Compile called twice", g.name))
	}

	// pessimistic, set to compiled at the very end
	g.state = failed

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

	for _, name := range sorted {
		rule := g.rules[name]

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

	g.state = compiled

	return nil
}

// compile the regexp for rule, but before replace all subrules with their final string.
func (r *rule) compile(replace replaceMap) error {
	// replace the subrules with their final string, plain text substitution
	oldnew := make([]string, 0, 2*len(replace))
	for subrule, final := range replace {
		oldnew = append(oldnew, "${"+subrule+"}", final)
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

// Rx returns the compiled regexp for the named rule, or an error
// wrapping ErrMissing if the rule is not added, or ErrNotCompiled if
// the grammar is not compiled.
func (g *Grammar) Rx(name string) (*regexp.Regexp, error) {
	r, err := g.lookup(name)
	if err != nil {
		return nil, err
	}

	return r.rx, nil
}

// MustRx is like Rx but panics on error. It simplifies the
// initialization of global variables holding compiled regexps.
func (g *Grammar) MustRx(name string) *regexp.Regexp {
	rx, err := g.Rx(name)
	if err != nil {
		panic("grammar: MustRx: " + err.Error())
	}

	return rx
}

// Pattern returns the final pattern string of the named rule, with
// all subrules interpolated, the same as Rx(name).String(). Use it for
// debugging or to feed another regexp engine. The errors are the same
// as for Rx.
func (g *Grammar) Pattern(name string) (string, error) {
	r, err := g.lookup(name)
	if err != nil {
		return "", err
	}

	return r.final, nil
}

// lookup returns the named rule of a compiled grammar.
func (g *Grammar) lookup(name string) (*rule, error) {
	r, ok := g.rules[name]
	if !ok {
		return nil, fmt.Errorf("grammar %q, rule %q: %w", g.name, name, ErrMissing)
	}

	if g.state != compiled {
		return nil, fmt.Errorf("grammar %q: %w", g.name, ErrNotCompiled)
	}

	return r, nil
}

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

// isValidName reports whether the rule name adheres to a certain pattern.
func isValidName(name string) bool {
	return rxMatchSubRuleStrict.MatchString(name)
}

// findSubrules returns the names of all ${SUBRULE} placeholders in the
// pattern of r, in order of first appearance and without duplicates.
func findSubrules(r *rule) []string {
	var result []string

	idx := rxGrepSubRuleRelaxed.SubexpIndex("SUBRULE")
	for _, match := range rxGrepSubRuleRelaxed.FindAllStringSubmatch(r.pattern, -1) {
		name := match[idx]
		if !slices.Contains(result, name) {
			result = append(result, name)
		}
	}

	return result
}
