package grammar

import (
	"fmt"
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
func (g *Grammar) toposort() ([]ruleName, error) {
	state := make(map[ruleName]int, len(g.rules))
	result := make([]ruleName, 0, len(g.rules))

	// path is the stack of rules on the current DFS path
	var path []ruleName

	var visit func(name ruleName) error
	visit = func(name ruleName) error {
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
func (g *Grammar) cycleError(path []ruleName, name ruleName) error {
	start := 0
	for i, n := range path {
		if n == name {
			start = i
			break
		}
	}

	cycle := make([]string, 0, len(path)-start+1)
	for _, n := range path[start:] {
		cycle = append(cycle, string(n))
	}
	cycle = append(cycle, string(name))

	return fmt.Errorf("grammar %q, rules %s: %w", g.name, strings.Join(cycle, " -> "), ErrCyclic)
}
