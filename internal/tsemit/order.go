package tsemit

import (
	"fmt"
	"slices"

	"github.com/ekkolyth/tango/internal/model"
)

// orderDecls returns the declarations so that no const is read before it is
// defined, and records each declaration's loop in e.loopOf. Declarations that
// reference each other form a loop; a loop's Objects come first and read their
// loop-internal fields through getters.
func (e *emitter) orderDecls() ([]model.Decl, error) {
	decls := e.spec.Decls
	edges := e.spec.Edges()

	groups := model.StronglyConnected(edges)
	groupOf := make([]int, len(decls))
	for group, members := range groups {
		for _, member := range members {
			groupOf[member] = group
		}
	}

	e.loopOf = make(map[string]map[string]bool, len(decls))
	for _, members := range groups {
		names := make(map[string]bool, len(members))
		for _, member := range members {
			names[decls[member].Name] = true
		}
		for _, member := range members {
			e.loopOf[decls[member].Name] = names
		}
	}

	groupDeps := make([]map[int]bool, len(groups))
	for group, members := range groups {
		groupDeps[group] = map[int]bool{}
		for _, member := range members {
			for _, target := range edges[member] {
				if groupOf[target] != group {
					groupDeps[group][groupOf[target]] = true
				}
			}
		}
	}

	var ordered []model.Decl
	emitted := make([]bool, len(groups))
	for len(ordered) < len(decls) {
		next := -1
		for group, members := range groups {
			if emitted[group] || !allEmitted(groupDeps[group], emitted) {
				continue
			}
			if next == -1 || members[0] < groups[next][0] {
				next = group
			}
		}
		if next == -1 {
			return nil, fmt.Errorf("declarations depend on each other in a way that has no emit order")
		}
		emitted[next] = true
		inLoop, err := e.orderLoop(groups[next], edges)
		if err != nil {
			return nil, err
		}
		ordered = append(ordered, inLoop...)
	}
	return ordered, nil
}

func allEmitted(deps map[int]bool, emitted []bool) bool {
	for dep := range deps {
		if !emitted[dep] {
			return false
		}
	}
	return true
}

// orderLoop puts a loop's Objects first, then the rest, each after the loop
// members it references.
func (e *emitter) orderLoop(members []int, edges [][]int) ([]model.Decl, error) {
	decls := e.spec.Decls
	var ordered []model.Decl
	var rest []int
	for _, member := range members {
		if _, isObject := decls[member].Type.(model.Object); isObject {
			ordered = append(ordered, decls[member])
		} else {
			rest = append(rest, member)
		}
	}
	placed := map[int]bool{}
	for len(placed) < len(rest) {
		progressed := false
		for _, member := range rest {
			waiting := slices.ContainsFunc(edges[member], func(target int) bool {
				return target != member && slices.Contains(rest, target) && !placed[target]
			})
			if placed[member] || waiting {
				continue
			}
			placed[member] = true
			ordered = append(ordered, decls[member])
			progressed = true
		}
		if !progressed {
			return nil, fmt.Errorf("declarations in a loop without an object, starting at %s, have no emit order", decls[rest[0]].Name)
		}
	}
	return ordered, nil
}
