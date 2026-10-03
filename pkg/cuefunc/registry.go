package cuefunc

import (
	"fmt"
	"sort"
	"sync"
)

// Registry holds named functions for lookup by the processor.
// It is safe for concurrent use.
type Registry struct {
	mu    sync.RWMutex
	funcs map[string]Function
}

// NewRegistry creates an empty Registry.
func NewRegistry() *Registry {
	return &Registry{
		funcs: make(map[string]Function),
	}
}

// Register adds a function to the registry.
// It returns an error if the function name is empty or already registered.
func (r *Registry) Register(f Function) error {
	if f.Name == "" {
		return fmt.Errorf("ewe: cannot register function with empty name")
	}

	r.mu.Lock()
	defer r.mu.Unlock()

	if _, exists := r.funcs[f.Name]; exists {
		return fmt.Errorf("ewe: function %q already registered", f.Name)
	}

	r.funcs[f.Name] = f
	return nil
}

// MustRegister calls Register and panics if it returns an error.
func (r *Registry) MustRegister(f Function) {
	if err := r.Register(f); err != nil {
		panic(err)
	}
}

// Get looks up a function by name. It returns the function and true if found,
// or a zero Function and false if not.
func (r *Registry) Get(name string) (Function, bool) {
	r.mu.RLock()
	defer r.mu.RUnlock()

	f, ok := r.funcs[name]
	return f, ok
}

// List returns all registered functions sorted by name.
func (r *Registry) List() []Function {
	r.mu.RLock()
	defer r.mu.RUnlock()

	funcs := make([]Function, 0, len(r.funcs))
	for _, f := range r.funcs {
		funcs = append(funcs, f)
	}

	sort.Slice(funcs, func(i, j int) bool {
		return funcs[i].Name < funcs[j].Name
	})

	return funcs
}
