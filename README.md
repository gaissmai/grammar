[![Go Reference](https://pkg.go.dev/badge/github.com/gaissmai/grammar.svg)](https://pkg.go.dev/github.com/gaissmai/grammar)
[![CodeRabbit Pull Request Reviews](https://img.shields.io/coderabbit/prs/github/gaissmai/grammar)](https://coderabbit.ai)
[![Greptile Code Reviews](https://img.shields.io/badge/code_reviews-Greptile-blue)](https://www.greptile.com)
![GitHub release (latest SemVer)](https://img.shields.io/github/v/release/gaissmai/grammar)
[![License: MIT](https://img.shields.io/badge/License-MIT-yellow.svg)](https://opensource.org/licenses/MIT)
[![CI](https://github.com/gaissmai/grammar/actions/workflows/go.yml/badge.svg)](https://github.com/gaissmai/grammar/actions/workflows/go.yml)
[![Go Report Card](https://goreportcard.com/badge/github.com/gaissmai/grammar)](https://goreportcard.com/report/github.com/gaissmai/grammar)
[![Coverage Status](https://coveralls.io/repos/github/gaissmai/grammar/badge.svg?branch=main)](https://coveralls.io/github/gaissmai/grammar?branch=main)
[![Stand With Ukraine](https://raw.githubusercontent.com/vshymanskyy/StandWithUkraine/main/badges/StandWithUkraine.svg)](https://stand-with-ukraine.pp.ua)

Package `grammar` is designed to make long and convoluted regular expressions easier to handle. 

## Features
* Enable the use of whitespaces within regexes to make them less dense.
* Allow spreading regexes across multiple lines to allow easier grouping. 
* Allow inline comments in regexes.
* Interpolation of regexes: Allows a regex to be composed of multiple sub-rules. 

## Usage

```
package grammar // import "github.com/gaissmai/grammar"
```
### Whitespaces / Newlines
Example regex containing white-spaces and newlines to make it more readable. 
This regex matches number of the form `1.2e+42, .3, 11, 42., 3.1415,...`. 
```
   `                       // NUMBER: 1.2e+42, .3, 11, 42., 3.1415, ...
    [+-]?                  // first, match an optional sign
    (?:                    // then match f.p mantissas or integer:
         \d+ \. \d+        // mantissa of the form a.b
       | \d+ \.            // or mantissa of the form a.
       |     \. \d+        // or mantissa of the form .b
       | \d+               // or integer of the form a
    )
    (?: [eE] [+-]? \d+ )?  // finally, optionally match an exponent
    `
```
This yields `[+-]?(?:\d+\.\d+|\d+\.|\.\d+|\d+)(?:[eE][+-]?\d+)?` but is much more readable.

Everything from `//` up to the end of the line is a comment, all whitespace is removed.
Some parts are protected:

* Text quoted with `\Q...\E` is kept verbatim, including whitespace and `//`.
* Escaped characters are kept, so write `\/\/` if you need two slashes, e.g. `https?:\/\/`.
* An escaped whitespace character is kept: `\ ` (backslash space) stays `\ ` and matches a space.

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

### Regex Interpolation
Complex rules can be comprised of simpler subrules using string interpolation.
For example: Using the above regex as `${NUMBER}`, you can easily assemble a rule
that matches many numbers using the following snippet:

```
     ^                  // 1.23   3.1415 0.5E3 ...
       ${NUMBER}        // start with number
       (?:
         \s+ ${NUMBER}  // followed by one or more numbers, separated by whitespace(s)
       )+
    $
```

The interpolation is a plain text substitution, like a macro. If a subrule
must act as a unit, group it with `(?:...)`, either in the subrule itself or
at the place of use:

| subrule `A`  | rule           | result          |                                  |
|--------------|----------------|-----------------|----------------------------------|
| `a\|b`       | `^${A}$`       | `^a\|b$`        | wrong, matches also `xxb`        |
| `(?:a\|b)`   | `^${A}$`       | `^(?:a\|b)$`    | ok, grouped in the subrule       |
| `a\|b`       | `^(?:${A})$`   | `^(?:a\|b)$`    | ok, grouped at the place of use  |
| `ab`         | `^${A}+$`      | `^ab+$`         | wrong, `+` applies only to `b`   |
| `a-f`        | `^[${A}]+$`    | `^[a-f]+$`      | ok, fragment of a char class     |

A `\Q` in a subrule must be closed with `\E`, otherwise it quotes the rest
of the rule: with `A` = `\Qa.b` the rule `^${A}x$` becomes `^\Qa.bx$`.

Placeholders are replaced everywhere, also inside `\Q...\E`: with `A` = `a`
the rule `\Q${A}\E` becomes `\Qa\E`. For a literal `${X}` write `\$\{X\}`
outside of `\Q...\E`, this is not taken as a placeholder.

Any number of rules can be added to a grammar, dependent or independent,
as long as there are no cyclic dependencies.

`Compile` resolves the dependencies and compiles all rules, every rule must be a
valid regexp by itself. `Rx` and `MustRx` return the compiled regexp of a rule,
`Pattern` its final pattern string. After `Compile` the grammar is read-only and
safe for concurrent use.

The package has a very thin API, please see the examples in the documentation.

### Errors
All errors wrap one of the exported sentinel errors, test for them with
`errors.Is`, e.g. `errors.Is(err, grammar.ErrCyclic)`. The error messages are
deterministic, a cyclic dependency is reported as path:

```
grammar "G", rules ONE -> TWO -> TRE -> ONE: has cyclic reference
```

## ATTENTION

The package is already in production use, but the API may still change.
