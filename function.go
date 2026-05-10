package ewe

import (
	"context"
	"fmt"
	"time"
)

// CUEType represents a CUE type for schema generation.
type CUEType int

const (
	TypeAny    CUEType = iota // _
	TypeString                // string
	TypeInt                   // int
	TypeFloat                 // float
	TypeNumber                // number
	TypeBool                  // bool
	TypeBytes                 // bytes
	TypeList                  // [...]
	TypeStruct                // {...}
)

// String returns the CUE type string representation.
func (t CUEType) String() string {
	switch t {
	case TypeAny:
		return "_"
	case TypeString:
		return "string"
	case TypeInt:
		return "int"
	case TypeFloat:
		return "float"
	case TypeNumber:
		return "number"
	case TypeBool:
		return "bool"
	case TypeBytes:
		return "bytes"
	case TypeList:
		return "[...]"
	case TypeStruct:
		return "{...}"
	default:
		return "_"
	}
}

// Function is a Go function callable from CUE.
type Function struct {
	// Name is the CUE identifier (e.g. "#Uppercase").
	Name string

	// Execute runs the function with the given arguments.
	Execute func(ctx context.Context, args []any) (any, error)

	// Cacheable indicates results can be cached for identical args.
	Cacheable bool

	// Timeout is the max execution duration (0 = no timeout).
	Timeout time.Duration

	// ParamTypes describes each parameter's CUE type for schema generation.
	// If nil, defaults to all _ (top/any).
	ParamTypes []CUEType

	// Variadic indicates the last param type repeats (generates [...T]).
	Variadic bool

	// ResultType is the CUE type of the return value.
	// If zero value, defaults to _ (TypeAny).
	ResultType CUEType
}

// StringFunc creates a Function from a simple string->string Go func.
func StringFunc(name string, f func(string) (string, error)) Function {
	return Function{
		Name:       name,
		ParamTypes: []CUEType{TypeString},
		ResultType: TypeString,
		Execute: func(_ context.Context, args []any) (any, error) {
			if len(args) != 1 {
				return nil, fmt.Errorf("%s: expected 1 argument, got %d", name, len(args))
			}
			s, ok := args[0].(string)
			if !ok {
				return nil, fmt.Errorf("%s: argument must be a string, got %T", name, args[0])
			}
			return f(s)
		},
	}
}

// StringsFunc creates a Function that takes variadic strings.
func StringsFunc(name string, f func(...string) (string, error)) Function {
	return Function{
		Name:       name,
		ParamTypes: []CUEType{TypeString},
		Variadic:   true,
		ResultType: TypeString,
		Execute: func(_ context.Context, args []any) (any, error) {
			if len(args) == 0 {
				return nil, fmt.Errorf("%s: expected at least 1 argument, got 0", name)
			}
			strs := make([]string, len(args))
			for i, a := range args {
				s, ok := a.(string)
				if !ok {
					return nil, fmt.Errorf("%s: argument %d must be a string, got %T", name, i, a)
				}
				strs[i] = s
			}
			return f(strs...)
		},
	}
}

// MathFunc creates a Function from a two-argument numeric operation.
func MathFunc(name string, f func(a, b float64) (float64, error)) Function {
	return Function{
		Name:       name,
		ParamTypes: []CUEType{TypeNumber, TypeNumber},
		ResultType: TypeNumber,
		Execute: func(_ context.Context, args []any) (any, error) {
			if len(args) != 2 {
				return nil, fmt.Errorf("%s: expected 2 arguments, got %d", name, len(args))
			}
			a, err := toFloat64(args[0])
			if err != nil {
				return nil, fmt.Errorf("%s: argument 0: %w", name, err)
			}
			b, err := toFloat64(args[1])
			if err != nil {
				return nil, fmt.Errorf("%s: argument 1: %w", name, err)
			}
			return f(a, b)
		},
	}
}

// toFloat64 converts a numeric value to float64.
func toFloat64(v any) (float64, error) {
	switch n := v.(type) {
	case float64:
		return n, nil
	case float32:
		return float64(n), nil
	case int:
		return float64(n), nil
	case int64:
		return float64(n), nil
	case int32:
		return float64(n), nil
	case int16:
		return float64(n), nil
	case int8:
		return float64(n), nil
	case uint:
		return float64(n), nil
	case uint64:
		return float64(n), nil
	case uint32:
		return float64(n), nil
	case uint16:
		return float64(n), nil
	case uint8:
		return float64(n), nil
	default:
		return 0, fmt.Errorf("expected numeric type, got %T", v)
	}
}
