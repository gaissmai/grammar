# grammar

![GitHub release (latest SemVer)](https://img.shields.io/github/v/release/gaissmai/grammar)
[![Go Reference](https://pkg.go.dev/badge/github.com/gaissmai/grammar.svg)](https://pkg.go.dev/github.com/gaissmai/grammar#section-documentation)
[![CodeRabbit Pull Request Reviews](https://img.shields.io/coderabbit/prs/github/gaissmai/grammar)](https://coderabbit.ai)
[![Greptile Code Reviews](https://img.shields.io/badge/code_reviews-Greptile-blue)](https://www.greptile.com)
[![CI](https://github.com/gaissmai/grammar/actions/workflows/go.yml/badge.svg)](https://github.com/gaissmai/grammar/actions/workflows/go.yml)
[![Go Report Card](https://goreportcard.com/badge/github.com/gaissmai/grammar)](https://goreportcard.com/report/github.com/gaissmai/grammar)
[![Coverage Status](https://coveralls.io/repos/github/gaissmai/grammar/badge.svg?branch=main)](https://coveralls.io/github/gaissmai/grammar?branch=main)
[![License: MIT](https://img.shields.io/badge/License-MIT-yellow.svg)](https://opensource.org/licenses/MIT)
[![Stand With Ukraine](https://raw.githubusercontent.com/vshymanskyy/StandWithUkraine/main/badges/StandWithUkraine.svg)](https://stand-with-ukraine.pp.ua)

Package `grammar` makes long and convoluted regular expressions easier to
write, read and maintain.

## Features

* Whitespace in regexps, to make them less dense.
* Regexps spread across multiple lines, for easier grouping.
* Inline comments in regexps.
* Interpolation: a regexp can be composed of other regexps, the subrules.

## Install

```
go get github.com/gaissmai/grammar
```

## Quick start

```go
package main

import (
	"fmt"

	"github.com/gaissmai/grammar"
)

func main() {
	var g grammar.Grammar

	// a single number, e.g. 1.2e+42, .3, 11, 42., 3.1415
	number := `
	  [+-]?                   // first, match an optional sign
	  (?:                     // then match f.p. mantissas or integer:
	      \d+ \. \d+          // mantissa of the form a.b
	    | \d+ \.              // or mantissa of the form a.
	    |     \. \d+          // or mantissa of the form .b
	    | \d+                 // or integer of the form a
	  )
	  (?: [eE] [+-]? \d+ )?   // finally, optionally match an exponent
	`

	// two or more numbers, separated by whitespace
	numbers := `
	  ^
	    ${NUMBER}             // start with a number
	    (?: \s+ ${NUMBER} )+  // followed by one or more numbers
	  $
	`

	if err := g.Add("NUMBER", number); err != nil {
		panic(err)
	}

	if err := g.Add("NUMBERS", numbers); err != nil {
		panic(err)
	}

	if err := g.Compile(); err != nil {
		panic(err)
	}

	rx := g.MustRx("NUMBERS")

	fmt.Println(rx.MatchString("1.23 3.1415 0.5E3")) // true
	fmt.Println(rx.MatchString("1.23"))              // false

	pattern, _ := g.Pattern("NUMBER")
	fmt.Println(pattern) // [+-]?(?:\d+\.\d+|\d+\.|\.\d+|\d+)(?:[eE][+-]?\d+)?
}
```

More [examples](https://pkg.go.dev/github.com/gaissmai/grammar#pkg-examples)
are in the package documentation.

## API

| Function / method                | Description                                                           |
|----------------------------------|-----------------------------------------------------------------------|
| `(g) Add(name, pattern)`         | adds a rule, comments and whitespace are removed                      |
| `(g) AddVerbatim(name, pattern)` | adds a rule, the pattern is taken as is                               |
| `(g) Compile()`                  | resolves the dependencies and compiles all rules                      |
| `(g) Rx(name)`                   | returns the compiled `*regexp.Regexp` of a rule                       |
| `(g) MustRx(name)`               | like `Rx`, but panics on error                                        |
| `(g) Pattern(name)`              | returns the final pattern string of a rule, all subrules interpolated |
| `Trim(pattern)`                  | removes comments and whitespace, without building a grammar           |

Rule names are ASCII identifiers like `NUMBER` or `ipv4_octet`: a letter or
underscore, followed by letters, digits or underscores. Any number of rules can
be added, dependent or independent, as long as there are no cyclic
dependencies. The zero value of `Grammar` is ready to use, there is no
constructor: `var g grammar.Grammar`.

After `Compile` the grammar is read-only and safe for concurrent use.
`Compile` must be called exactly once, `Add`, `AddVerbatim` or a second
`Compile` after `Compile` are logic errors and panic, also after a failed
`Compile`. Fix the rules in the source code instead.

The regexp returned by `Rx` and `MustRx` is shared by all callers. Don't call
its `Longest` method, this would change the rule for all callers and is a
data race. Compile your own copy from `Pattern` instead.

## Rules in detail

### Comments and whitespace

Rules added with `Add` are trimmed: everything from `//` up to the end of the
line is a comment, and whitespace is removed. Whitespace is the same set as
`\s` in Go regexp: space, `\t`, `\n`, `\f` and `\r`. Some parts are protected:

* Text quoted with `\Q...\E` is kept verbatim, including whitespace and `//`.
* Escaped characters are kept, so write `\/\/` for two slashes, e.g. `https?:\/\/`.
* An escaped whitespace is kept: `\ ` (backslash space) matches a space.

All other characters are kept unchanged, also the vertical tab `\v` and
Unicode whitespace like the no-break space, `\s` does not match them either.

### Verbatim rules

`AddVerbatim` takes a pattern as is, no comments and whitespace are removed.
Use it for an existing regexp that should be taken over unchanged, e.g. one
with many significant spaces or with `//` in URLs, instead of escaping all of
them for `Add`:

```
`"GET https?://[^ "]+ HTTP/1\.[01]"`
```

For a readable pattern with comments and just a few significant spaces,
prefer `Add` and escape the spaces with a backslash. Verbatim rules can be
used as subrules, and `${NAME}` placeholders are interpolated in them, too.

### Interpolation

A rule uses other rules of the same grammar with `${NAME}` placeholders. The
interpolation is a plain text substitution, like a macro. If a subrule must
act as a unit, group it with `(?:...)`, either in the subrule itself or at the
place of use:

| subrule `A`  | rule           | result          |                                  |
|--------------|----------------|-----------------|----------------------------------|
| `a\|b`       | `^${A}$`       | `^a\|b$`        | wrong, matches also `xxb`        |
| `(?:a\|b)`   | `^${A}$`       | `^(?:a\|b)$`    | ok, grouped in the subrule       |
| `a\|b`       | `^(?:${A})$`   | `^(?:a\|b)$`    | ok, grouped at the place of use  |
| `ab`         | `^${A}+$`      | `^ab+$`         | wrong, `+` applies only to `b`   |
| `a-f`        | `^[${A}]+$`    | `^[a-f]+$`      | ok, fragment of a char class     |

### Gotchas

* Every rule is compiled on its own, so every rule, also one only used as
  subrule, must be a valid regexp by itself. A fragment like `\d+)` is
  rejected.
* A `\Q` in a subrule must be closed with `\E`, otherwise it quotes the rest
  of the rule: with `A` = `\Qa.b` the rule `^${A}x$` becomes `^\Qa.bx$`.
* Placeholders are replaced everywhere, also inside `\Q...\E`: with `A` = `a`
  the rule `\Q${A}\E` becomes `\Qa\E`. For a literal `${X}` write `\${X}`
  or `\$\{X\}` outside of `\Q...\E`, an escaped `$` starts no placeholder.
* Every other `${` must start a valid placeholder `${NAME}`. `Add` and
  `AddVerbatim` return `ErrInvalid` for a broken one like `${}`, `${A` or
  `${A{x}`.
* A named capture group `(?P<name>...)` in a subrule used more than once
  appears more than once in the result. Go regexp allows this,
  `SubexpIndex` returns the leftmost one.
* Flags like `(?i)` at the start of a subrule apply to the rest of the
  parent rule after the placeholder, too. Use the scoped form `(?i:...)`.
* `Add` removes whitespace also inside character classes: `[a-z ]` becomes
  `[a-z]`. Write `[a-z\ ]` or `[a-z\x20]` for a space in a class.
* `//` is a comment also inside a character class: `[^//]` becomes `[^`.
  Write `[^\/]` instead.
* `${ A }` works with `Add`, the spaces are trimmed, but not with
  `AddVerbatim`, write `${A}` there.

## Errors

All errors wrap one of the exported sentinel errors, test for them with
`errors.Is`, e.g. `errors.Is(err, grammar.ErrCyclic)`. A rule that is no valid
regexp returns `ErrInvalid` from `Compile`, the error wraps also the
`*syntax.Error` of `regexp/syntax`, get the details with `errors.As`.

The error messages are deterministic and start with `grammar: `, a cyclic
dependency is reported as path:

```
grammar: rules ONE -> TWO -> TRE -> ONE: has cyclic reference
```

A grammar has no name, add the context yourself if a program has more than
one grammar:

```go
if err := g.Compile(); err != nil {
	return fmt.Errorf("uri: %w", err) // uri: grammar: rule "A", subrule "B": is missing
}
```

## Compatibility

The module is at v0, minor releases may contain breaking changes. They are
listed in the [CHANGELOG](CHANGELOG.md) and in the
[release notes](https://github.com/gaissmai/grammar/releases).

## License

MIT, see [LICENSE](LICENSE).
