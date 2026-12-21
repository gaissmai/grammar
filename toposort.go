package grammar

import (
	"fmt"
	"slices"
	"strings"
)

// visit states of a rule during the depth-first search
const (
	unvisited = iota
	visiting  // on the current path, seen again means a cycle
	done      // all subrules resolved
)

// toposort returns all rules in topological order, subrules first.
//
// It is a depth-first search over the rules in sorted order and the
// subrules in order of appearance, so the result and the errors are
// deterministic. A cycle is reported as path, e.g. A -> B -> C -> A.
func (g *Grammar) toposort() ([]string, error) {
	state := make(map[string]int, len(g.rules))
	result := make([]string, 0, len(g.rules))

	// path is the stack of rules on the current DFS path
	var path []string

	var visit func(name string) error
	visit = func(name string) error {
		switch state[name] {
		case done:
			return nil
		case visiting:
			return g.cycleError(path, name)
		}

		state[name] = visiting
		path = append(path, name)

		for _, sub := range g.rules[name].subrules {
			if err := visit(sub); err != nil {
				return err
			}
		}

		path = path[:len(path)-1]
		state[name] = done
		result = append(result, name)

		return nil
	}

	for _, name := range g.sortedNames() {
		if err := visit(name); err != nil {
			return nil, err
		}
	}

	return result, nil
}

// cycleError returns ErrCyclic with the cycle as path, from the first
// occurrence of name on the path back to name, e.g. A -> B -> A.
func (g *Grammar) cycleError(path []string, name string) error {
	start := max(slices.Index(path, name), 0)
	cycle := append(slices.Clone(path[start:]), name)

	return fmt.Errorf("grammar %q, rules %s: %w", g.name, strings.Join(cycle, " -> "), ErrCyclic)
}
