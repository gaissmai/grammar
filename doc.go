// Package grammar makes long and convoluted regular expressions easier
// to handle: rules can contain comments, whitespace and newlines, and
// complex rules can be assembled from simpler subrules.
//
// # Comments and whitespace
//
// A rule added with [Grammar.Add] is trimmed with [Trim]: everything from
// // up to the end of the line is a comment, and whitespace is removed.
// Whitespace is the same set as \s in regexp: space, \t, \n, \f and \r.
//
//	`                         // NUMBER: 1.2e+42, .3, 11, 42., 3.1415, ...
//	  [+-]?                   // first, match an optional sign
//	  (?:                     // then match f.p. mantissas or integer:
//	      \d+ \. \d+          // mantissa of the form a.b
//	    | \d+ \.              // or mantissa of the form a.
//	    |     \. \d+          // or mantissa of the form .b
//	    | \d+                 // or integer of the form a
//	  )
//	  (?: [eE] [+-]? \d+ )?   // finally, optionally match an exponent
//	`
//
// results in
//
//	[+-]?(?:\d+\.\d+|\d+\.|\.\d+|\d+)(?:[eE][+-]?\d+)?
//
// Some parts are protected from trimming: text quoted with \Q...\E is kept
// verbatim, and escaped characters are kept, so \/\/ is no comment and
// a backslash space matches a space.
//
// [Grammar.AddVerbatim] takes a pattern as is, use it for an existing
// regexp that should be taken over unchanged.
//
// # Interpolation
//
// A rule can use other rules of the same grammar as subrules with
// ${NAME} placeholders. With the rule above as NUMBER:
//
//	`
//	  ^
//	    ${NUMBER}        // start with a number
//	    (?:
//	      \s+ ${NUMBER}  // followed by one or more numbers
//	    )+
//	  $
//	`
//
// The interpolation is a plain text substitution, like a macro. Group a
// subrule with (?:...) if it must act as a unit, either in the subrule
// itself or at the place of use: with A = `a|b` the rule `^${A}$` becomes
// `^a|b$`, write A = `(?:a|b)` or `^(?:${A})$` instead. Plain
// substitution allows subrules as fragments of a character class, e.g.
// A = `a-f` in `[${A}]`.
//
// A \Q in a subrule must be closed with \E, otherwise it quotes the rest
// of the rule. Placeholders are replaced everywhere, also inside \Q...\E.
// For a literal ${X} write \${X} or \$\{X\} outside of \Q...\E, an
// escaped $ starts no placeholder. Every other ${ must start a valid
// placeholder, Add returns ErrInvalid for a broken one like ${} or ${A.
//
// A named capture group (?P<name>...) in a subrule that is used more than
// once appears more than once in the result. Go regexp allows this, and
// [regexp.Regexp.SubexpIndex] returns the leftmost one. Flags like (?i) at
// the start of a subrule apply to the rest of the parent rule, too, use the
// scoped form (?i:...).
//
// Add removes whitespace also inside character classes, [a-z ] becomes
// [a-z], write [a-z\ ] instead. And // is a comment also inside a
// character class, write [^\/] instead of [^//].
//
// Any number of rules can be added to a grammar, dependent or independent,
// as long as there are no cyclic dependencies. [Grammar.Compile] resolves
// the dependencies and compiles all rules, every rule must be a valid
// regexp by itself. [Grammar.Rx] and [Grammar.MustRx] return the compiled
// regexp of a rule, [Grammar.Pattern] its final pattern string. After
// Compile the grammar is read-only and safe for concurrent use. Compile
// must be called exactly once, adding rules or compiling again panics.
//
// # Errors
//
// All errors wrap one of the exported sentinel errors like [ErrMissing]
// or [ErrCyclic], test for them with [errors.Is]. A rule that is no valid
// regexp returns [ErrInvalid] from Compile, the error wraps also the
// *syntax.Error of package [regexp/syntax], get the details with
// [errors.As]. The error messages are deterministic and start with
// "grammar: ", a cyclic dependency is reported as path, e.g. A -> B -> A.
// A grammar has no name, wrap the error to add the context, e.g.
// fmt.Errorf("uri: %w", err).
package grammar
