package cuefunc

import (
	"context"
	"sync"
	"testing"
)

func stubFunc() func(context.Context, []any) (any, error) {
	return func(_ context.Context, _ []any) (any, error) {
		return nil, nil
	}
}

func TestRegistryRegisterAndGet(t *testing.T) {
	r := NewRegistry()
	f := Function{Name: "#Test", Execute: stubFunc()}

	if err := r.Register(f); err != nil {
		t.Fatalf("Register returned unexpected error: %v", err)
	}

	got, ok := r.Get("#Test")
	if !ok {
		t.Fatal("Get returned false for registered function")
	}
	if got.Name != "#Test" {
		t.Errorf("got Name=%q, want %q", got.Name, "#Test")
	}
}

func TestRegistryRegisterDuplicate(t *testing.T) {
	r := NewRegistry()
	f := Function{Name: "#Dup", Execute: stubFunc()}

	if err := r.Register(f); err != nil {
		t.Fatalf("first Register failed: %v", err)
	}

	err := r.Register(f)
	if err == nil {
		t.Fatal("expected error on duplicate Register, got nil")
	}
}

func TestRegistryMustRegisterPanicsOnDuplicate(t *testing.T) {
	r := NewRegistry()
	f := Function{Name: "#Panic", Execute: stubFunc()}

	r.MustRegister(f)

	defer func() {
		if rec := recover(); rec == nil {
			t.Fatal("expected panic on duplicate MustRegister, got none")
		}
	}()

	r.MustRegister(f) // should panic
}

func TestRegistryGetNonexistent(t *testing.T) {
	r := NewRegistry()

	_, ok := r.Get("#DoesNotExist")
	if ok {
		t.Fatal("Get returned true for nonexistent function")
	}
}

func TestRegistryListSorted(t *testing.T) {
	r := NewRegistry()

	// Register in non-alphabetical order.
	names := []string{"#Charlie", "#Alpha", "#Bravo"}
	for _, name := range names {
		r.MustRegister(Function{Name: name, Execute: stubFunc()})
	}

	list := r.List()
	if len(list) != 3 {
		t.Fatalf("List returned %d functions, want 3", len(list))
	}

	want := []string{"#Alpha", "#Bravo", "#Charlie"}
	for i, f := range list {
		if f.Name != want[i] {
			t.Errorf("List()[%d].Name = %q, want %q", i, f.Name, want[i])
		}
	}
}

func TestRegistryConcurrency(t *testing.T) {
	r := NewRegistry()
	const n = 100

	var wg sync.WaitGroup
	wg.Add(n * 2)

	// Concurrent writes.
	for i := 0; i < n; i++ {
		go func(i int) {
			defer wg.Done()
			name := "#Func" + string(rune('A'+i%26)) + string(rune('0'+i/26))
			_ = r.Register(Function{Name: name, Execute: stubFunc()})
		}(i)
	}

	// Concurrent reads interleaved with writes.
	for i := 0; i < n; i++ {
		go func() {
			defer wg.Done()
			r.Get("#Func" + "A0")
			r.List()
		}()
	}

	wg.Wait()

	// Sanity: list should not panic and should return a consistent snapshot.
	list := r.List()
	if len(list) == 0 {
		t.Fatal("expected at least some functions after concurrent registration")
	}

	// Verify list is sorted.
	for i := 1; i < len(list); i++ {
		if list[i].Name < list[i-1].Name {
			t.Errorf("List not sorted: %q before %q", list[i-1].Name, list[i].Name)
		}
	}
}

func TestRegistryRegisterEmptyName(t *testing.T) {
	r := NewRegistry()
	f := Function{Name: "", Execute: stubFunc()}

	err := r.Register(f)
	if err == nil {
		t.Fatal("expected error for empty name, got nil")
	}
}
