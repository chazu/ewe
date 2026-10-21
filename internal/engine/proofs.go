package engine

import (
	"fmt"
	"slices"
	"strconv"

	"github.com/chazu/ewe/internal/syntax"
)

func (e *evaluation) proof(kind, instance, relation string, span syntax.Span, inputs, children []string) string {
	if !e.work(1) {
		return ""
	}
	k := key(kind, instance, relation, span.Start.Filename, span.Start.Offset, inputs, children)
	if node := e.nodeKeys[k]; node != nil {
		return node.ID
	}
	n := &ProofNode{ID: fmt.Sprintf("p%d", len(e.nodes)+1), Kind: kind, Instance: instance, Relation: relation, Span: span, Inputs: slices.Clone(inputs), Children: slices.Clone(children)}
	e.nodes = append(e.nodes, n)
	e.nodeKeys[k] = n
	return n.ID
}

func (e *evaluation) graph(roots []string) []ProofNode {
	wanted := make(map[string]bool)
	queue := slices.Clone(roots)
	for len(queue) > 0 {
		id := queue[0]
		queue = queue[1:]
		if wanted[id] {
			continue
		}
		wanted[id] = true
		if node := e.node(id); node != nil {
			queue = append(queue, node.Children...)
		}
	}
	var out []ProofNode
	for _, node := range e.nodes {
		if wanted[node.ID] {
			copy := *node
			copy.Children = slices.Clone(node.Children)
			out = append(out, copy)
		}
	}
	return out
}

func (e *evaluation) node(id string) *ProofNode {
	if len(id) < 2 {
		return nil
	}
	i, err := strconv.Atoi(id[1:])
	if err != nil || i < 1 || i > len(e.nodes) {
		return nil
	}
	return e.nodes[i-1]
}
