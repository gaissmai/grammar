# Changelog

All notable changes to this module are documented in this file.
The module is at v0, minor releases may contain breaking changes.

## [0.5.0] - 2026-12-22

### Breaking changes

- The grammar has no name anymore and `New` is removed, use the zero
  value: `var g grammar.Grammar`. All error and panic messages start with
  `grammar: `, e.g. `grammar: rule "A", subrule "B": is missing`. Add the
  context by wrapping the error, e.g. `fmt.Errorf("uri: %w", err)`.
  `errors.Is` and `errors.As` work as before.
- The panic message of `MustRx` names the rule, e.g.
  `grammar: MustRx("X"): rule "X": is missing`.

### Documentation

- The example of `New` is now the example of the type `Grammar`, and the
  doc comment of the errors describes the `grammar: ` prefix.

## [0.4.1] - 2026-12-21

### Breaking changes

- A broken placeholder like `${}`, `${A` or `${A{x}` returns `ErrInvalid`
  from `Add` and `AddVerbatim`. Before, it was silently kept as text.
- An escaped `\${A}` is literal text now and no placeholder, see "Fixed".

### Added

- The zero value of `Grammar` is ready to use, `New` just sets the name
  for the error messages. Before, `Add` on the zero value panicked.

### Fixed

- An escaped `\${A}` was replaced like `${A}`, e.g. `^\${A}$` with `A` = `d`
  became `^\d$`, and `AddVerbatim` rejected the valid regexp `\${(\w+)}`.
  An escaped `$` starts no placeholder now, `\${A}` matches `${A}`.

### Changed

- The placeholders are found by a small scanner instead of a regexp, the
  substitution uses their positions.

### Documentation

- Correction to 0.4.0: the panic after a failed `Compile` is a bigger
  change than described there. In 0.3.0 a missing subrule could be added
  after a failed `Compile` and `Compile` called again successfully. This
  is no longer possible, fix the rules in the source code instead.
- Documented: the allowed rule names, `ErrNotCompiled` also from `Pattern`
  and `MustRx`, `ErrMissing` for unknown names after a failed `Compile`,
  the regexp returned by `Rx` is shared (don't call its `Longest` method),
  flags like `(?i)` in subrules apply to the parent rule, whitespace and
  `//` inside character classes, `${ A }` only with `Add`, a literal `${X}`
  is written as `\${X}` or `\$\{X\}`, broken placeholders.
- README: the quick start handles the errors of `Add`, link to the
  CHANGELOG.

### Tests and tooling

- `FuzzAdd`, tests for concurrent reads, the zero value, the escaped and
  broken placeholders and the documented gotchas.

## [0.4.0] - 2026-12-21

### Breaking changes

- `Compile` must be called exactly once. `Add`, `AddVerbatim` or a second
  `Compile` after `Compile` are logic errors and panic, also after a failed
  `Compile`. Before, they returned an error.
- Error messages changed. All errors wrap an exported sentinel error now,
  test with `errors.Is` instead of comparing message strings, see "Added".
  A cyclic dependency is reported as path, e.g.
  `grammar "G", rules A -> B -> A: has cyclic reference`, instead of the
  list of unresolved rules.
- `Trim`, and therefore `Add`, changed for a few patterns, see "Fixed".
- The module requires Go 1.23.

### Added

- Exported sentinel errors `ErrMissing`, `ErrInvalid`, `ErrDuplicate`,
  `ErrSelfRef`, `ErrCyclic` and `ErrNotCompiled` for `errors.Is`.
- A rule that is no valid regexp returns `ErrInvalid` from `Compile`, the
  error wraps also the `*syntax.Error` of `regexp/syntax` for `errors.As`.
- `MustRx(name)`, like `Rx` but panics on error, e.g. for the
  initialization of global variables.
- `Pattern(name)` returns the final pattern string of a rule with all
  subrules interpolated, for debugging or another regexp engine.

### Fixed

- `Trim` did not respect `\Q...\E` quoted text: whitespace inside was
  removed and a `//` cut off the rest of the line, e.g. `\Q a // b \E`
  became `\Qa`. Quoted text is kept verbatim now, including whitespace
  and `//`.
- `Trim` removed the space of an escaped space and glued the backslash to
  the next character, e.g. `a\ d` silently became `a\d`. Escaped
  characters are kept now, `\ ` matches a space.
- Error messages and the order of compilation were random, they depended
  on the map iteration order. They are deterministic now.

### Changed

- `Trim` is a small scanner instead of two regexps. It works on bytes and
  is safe for UTF-8, non-ASCII characters are copied unchanged.
- The dependency resolution is a depth-first search.
- `findSubrules` returns each subrule once, in order of first appearance.

### Documentation

- README restructured: install, quick start, API table, rules in detail
  with the gotchas, errors.
- Package documentation in `doc.go` in Go doc comment format.
- The interpolation is documented as plain text substitution, like a
  macro: group a subrule with `(?:...)` if it must act as a unit. Plain
  substitution allows subrules as fragments of a character class, e.g.
  `[${A}]`.
- Documented: a `\Q` in a subrule must be closed with `\E`, placeholders
  are replaced also inside `\Q...\E`, a literal `${X}` is written as
  `\$\{X\}`, every rule must be a valid regexp by itself, the whitespace
  set removed by `Trim` is the one of `\s`, duplicate named capture groups.
- `AddVerbatim` is delimited from `Add`: use it for an existing regexp
  that should be taken over unchanged.

### Tests and tooling

- `FuzzTrim`, Unicode tests for `Trim`, tests for all errors, coverage 100%.
- CI, dependabot and golangci-lint configuration like in
  [bart](https://github.com/gaissmai/bart), CodeRabbit and Greptile code
  reviews.
- The default branch is `main` instead of `master`.

## [0.3.0] - 2022-11-04

- Interpolation with `regexp` replacement instead of `text/template`.
