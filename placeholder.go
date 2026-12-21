package grammar

import (
	"fmt"
	"slices"
	"strings"
)

// placeholder is a ${NAME} in a pattern, pattern[start:end] is ${NAME}.
type placeholder struct {
	name       string
	start, end int
}

// parsePlaceholders returns all ${NAME} placeholders in pattern.
//
// A backslash escapes the next byte, so \${NAME} and \$\{NAME\} are no
// placeholders but literal text. Every other ${ must start a placeholder
// with a valid rule name and a closing }, else ErrInvalid is returned.
//
// Like Trim, the loop runs over bytes, all bytes it looks for are ASCII.
func parsePlaceholders(pattern string) ([]placeholder, error) {
	var result []placeholder

	for i := 0; i < len(pattern); i++ {
		switch {
		// skip the escaped byte, e.g. the $ in \${NAME}
		case pattern[i] == '\\':
			i++

		case pattern[i] == '$' && i+1 < len(pattern) && pattern[i+1] == '{':
			end := strings.IndexByte(pattern[i+2:], '}')
			if end < 0 {
				return nil, fmt.Errorf("unclosed placeholder %q: %w", pattern[i:], ErrInvalid)
			}

			// pattern[i+2 : i+2+end] is the name between ${ and }
			name := pattern[i+2 : i+2+end]
			if !isValidName(name) {
				return nil, fmt.Errorf("subrule %q: %w", name, ErrInvalid)
			}

			result = append(result, placeholder{name: name, start: i, end: i + 2 + end + 1})

			// continue after }, the loop increment skips it
			i += 2 + end
		}
	}

	return result, nil
}

// subruleNames returns the names of the placeholders in order of first
// appearance and without duplicates.
func subruleNames(phs []placeholder) []string {
	var result []string

	for _, ph := range phs {
		if !slices.Contains(result, ph.name) {
			result = append(result, ph.name)
		}
	}

	return result
}

// interpolate replaces the placeholders in pattern by the final strings
// of the subrules, plain text substitution.
func interpolate(pattern string, phs []placeholder, replace replaceMap) string {
	var b strings.Builder
	b.Grow(len(pattern))

	last := 0
	for _, ph := range phs {
		b.WriteString(pattern[last:ph.start])
		b.WriteString(replace[ph.name])
		last = ph.end
	}
	b.WriteString(pattern[last:])

	return b.String()
}
