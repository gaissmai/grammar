package grammar

import "strings"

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
// All other characters are copied unchanged, also the vertical tab \v
// and Unicode whitespace like U+00A0 (no-break space), \s does not
// match them either.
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
