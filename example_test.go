package grammar_test

import (
	"fmt"
	"log"

	"github.com/gaissmai/grammar"
)

func ExampleTrim() {
	number := `
            [+-]?                  // first, match an optional sign
            (?:                    // then match mantissas:
                \d+ \. \d+         // mantissa of the form a.b
              | \d+ \.             // or mantissa of the form a.
              |     \. \d+         // or mantissa of the form .b
              | \d+                // or integer of the form a
            )
            (?: [eE] [+-]? \d+ )?  // finally, optionally match an exponent
         `
	fmt.Println(grammar.Trim(number))

	// Output:
	// [+-]?(?:\d+\.\d+|\d+\.|\.\d+|\d+)(?:[eE][+-]?\d+)?
}

//nolint:errcheck // for example brevity
func ExampleNew() {
	// First we have to define all rules that we'd like to use...
	number := `                        // rulename: NUMBER
              [+-]?                  // first, match an optional sign
              (?:                    // then match mantissas:
                  \d+ \. \d+         // mantissa of the form a.b
                | \d+ \.             // or mantissa of the form a.
                |     \. \d+         // or mantissa of the form .b
                | \d+                // or integer of the form a
              )
              (?: [eE] [+-]? \d+ )?  // finally, optionally match an exponent
            `
	// NOTE: Placeholder `NUMBER`
	many := `^ \s*                       // rulename: MANY
                ${NUMBER}              // start with number
                (?: \s+ ${NUMBER} )+   // followed by one or more numbers, separated by whitespace
              $
             `
	// ... then we create a grammar...
	g := grammar.New("example_with_interpolation")

	// ... then we add our rules in any order to it using our placeholders as rulenames.
	// error handling neglected in this example for better clarity
	g.Add("MANY", many)
	g.Add("NUMBER", number)

	// Then the magic happens.
	g.Compile()
	rx, _ := g.Rx("MANY")

	fmt.Println(rx)

	// Output:
	// ^\s*[+-]?(?:\d+\.\d+|\d+\.|\.\d+|\d+)(?:[eE][+-]?\d+)?(?:\s+[+-]?(?:\d+\.\d+|\d+\.|\.\d+|\d+)(?:[eE][+-]?\d+)?)+$
}

func ExampleGrammar_AddVerbatim() {
	// An existing regexp with significant spaces and // in the URL,
	// taken over unchanged. With Add every space and both slashes
	// would have to be escaped.
	request := `"GET https?://[^ "]+ HTTP/1\.[01]"`

	g := grammar.New("example_verbatim")

	if err := g.AddVerbatim("REQUEST", request); err != nil {
		log.Fatal(err)
	}

	// The verbatim rule is used as a subrule in a readable rule.
	if err := g.Add("LINE", `
		^
		  \S+         // client
		  \s+
		  ${REQUEST}  // request, verbatim
		  \s+
		  \d{3}       // status
		$
	`); err != nil {
		log.Fatal(err)
	}

	if err := g.Compile(); err != nil {
		log.Fatal(err)
	}

	rx, err := g.Rx("LINE")
	if err != nil {
		log.Fatal(err)
	}

	fmt.Println(rx)
	fmt.Println(rx.MatchString(`10.0.0.1 "GET https://example.com/a HTTP/1.1" 200`))

	// Output:
	// ^\S+\s+"GET https?://[^ "]+ HTTP/1\.[01]"\s+\d{3}$
	// true
}
