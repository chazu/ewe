// Package engine evaluates positive Ewe rules over immutable CUE descriptions.
package engine

import (
	"context"
	"time"

	"cuelang.org/go/cue"
	"github.com/chazu/ewe/internal/resolve"
	"github.com/chazu/ewe/internal/syntax"
)

const DefaultWorkLimit int64 = 100_000
const DefaultTimeLimit = 30 * time.Second

type Options struct {
	WorkLimit int64
	TimeLimit time.Duration
	Explain   bool
	// Notify exposes valid answers as they are found, including a supporting
	// graph. A host callback must return promptly or honor cancellation.
	Notify func(Answer, []ProofNode, int64) error
}

func QueryOptions(query *resolve.Query) Options {
	o := Options{WorkLimit: DefaultWorkLimit, TimeLimit: DefaultTimeLimit}
	if query.Options.Exists() {
		if v := query.Options.LookupPath(cue.ParsePath("work_limit")); v.Exists() {
			o.WorkLimit, _ = v.Int64()
		}
		if v := query.Options.LookupPath(cue.ParsePath("time_limit_ms")); v.Exists() {
			n, _ := v.Int64()
			// Clamp before conversion to avoid duration overflow.
			maxMillis := int64((1<<63 - 1) / time.Millisecond)
			o.TimeLimit = time.Duration(min(n, maxMillis)) * time.Millisecond
		}
		if v := query.Options.LookupPath(cue.ParsePath("explain")); v.Exists() {
			o.Explain, _ = v.Bool()
		}
	}
	return o
}

// Answer preserves symbolic values and equality between whole logical variables.
// Text is self-contained CUE syntax, not JSON concretization.
type Answer struct {
	Values     map[string]cue.Value `json:"-"`
	Bindings   map[string]string    `json:"bindings"`
	Display    map[string]string    `json:"display"`
	Equalities [][]string           `json:"equalities,omitempty"`
	Proof      string               `json:"proof"`
}

type ProofNode struct {
	ID       string      `json:"id"`
	Kind     string      `json:"kind"`
	Instance string      `json:"instance,omitempty"`
	Relation string      `json:"relation,omitempty"`
	Span     syntax.Span `json:"source"`
	Inputs   []string    `json:"inputs,omitempty"`
	Children []string    `json:"children,omitempty"`
}

type Result struct {
	Answers        []Answer       `json:"answers"`
	Search         string         `json:"search"` // complete or incomplete
	Reason         string         `json:"reason,omitempty"`
	Work           int64          `json:"work"`
	WorkLowerBound bool           `json:"work_lower_bound,omitempty"`
	Tables         int            `json:"tables"`
	Rejected       map[string]int `json:"rejected,omitempty"`
	Graph          []ProofNode    `json:"explanation"`
}

type instance struct {
	id     string
	object *resolve.Object
	scope  cue.Value
	deps   map[*resolve.Parameter]*instance
	args   []cue.Value
	exprs  map[*syntax.CUEExpr]cue.Value
	facts  map[*resolve.FactSource][]resolve.Fact
}

type tuple struct {
	values []cue.Value
	groups []int // equal entries require the same whole logical value
}

type answer struct {
	tuple tuple
	proof string // the answer graph node, independent of proof-path depth
}

type table struct {
	instance *instance
	relation *resolve.Relation
	domains  []cue.Value
	answers  []*answer
}

type evaluation struct {
	ctx       context.Context
	program   *resolve.Program
	query     *resolve.Query
	options   Options
	result    Result
	err       error
	top       cue.Value
	instances []*instance
	tables    []*table
	root      *table
	rootRows  []tuple
	nodes     []*ProofNode
	nodeKeys  map[string]*ProofNode
	rootNames []string
}
