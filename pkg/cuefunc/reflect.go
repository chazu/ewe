package cuefunc

import (
	"context"
	"fmt"
	"reflect"
)

var contextType = reflect.TypeOf((*context.Context)(nil)).Elem()
var errorType = reflect.TypeOf((*error)(nil)).Elem()

// RegisterFunc registers a Go function by inspecting its signature via reflection.
//
// Supported signatures:
//
//	func(params...) (result, error)
//	func(context.Context, params...) (result, error)
//
// Variadic functions are supported. Parameter and return types are mapped to
// CUE types automatically (string, int*, float*, bool → corresponding CUE types;
// unknown types map to TypeAny).
func (r *Registry) RegisterFunc(name string, fn any) error {
	f, err := funcFromReflect(name, fn)
	if err != nil {
		return err
	}
	return r.Register(f)
}

// MustRegisterFunc calls RegisterFunc and panics on error.
func (r *Registry) MustRegisterFunc(name string, fn any) {
	if err := r.RegisterFunc(name, fn); err != nil {
		panic(err)
	}
}

func funcFromReflect(name string, fn any) (Function, error) {
	t := reflect.TypeOf(fn)
	if t == nil || t.Kind() != reflect.Func {
		return Function{}, fmt.Errorf("ewe: RegisterFunc %q: argument must be a function", name)
	}

	numOut := t.NumOut()
	if numOut != 2 || !t.Out(1).Implements(errorType) {
		return Function{}, fmt.Errorf("ewe: RegisterFunc %q: function must return (result, error)", name)
	}

	hasCtx := false
	paramStart := 0
	if t.NumIn() > 0 && t.In(0).Implements(contextType) {
		hasCtx = true
		paramStart = 1
	}

	variadic := t.IsVariadic()
	numParams := t.NumIn() - paramStart

	paramTypes := make([]CUEType, numParams)
	for i := 0; i < numParams; i++ {
		pt := t.In(paramStart + i)
		if variadic && i == numParams-1 {
			// Variadic param is a slice type; map the element type.
			pt = pt.Elem()
		}
		paramTypes[i] = goTypeToCUEType(pt)
	}

	resultType := goTypeToCUEType(t.Out(0))

	fv := reflect.ValueOf(fn)

	return Function{
		Name:       name,
		ParamTypes: paramTypes,
		Variadic:   variadic,
		ResultType: resultType,
		Execute: func(ctx context.Context, args []any) (any, error) {
			return callReflect(fv, t, hasCtx, ctx, args)
		},
	}, nil
}

func callReflect(fv reflect.Value, ft reflect.Type, hasCtx bool, ctx context.Context, args []any) (any, error) {
	paramStart := 0
	if hasCtx {
		paramStart = 1
	}
	numFixedParams := ft.NumIn() - paramStart
	if ft.IsVariadic() {
		numFixedParams--
	}

	minArgs := numFixedParams
	if !ft.IsVariadic() && len(args) != ft.NumIn()-paramStart {
		return nil, fmt.Errorf("expected %d arguments, got %d", ft.NumIn()-paramStart, len(args))
	}
	if ft.IsVariadic() && len(args) < minArgs {
		return nil, fmt.Errorf("expected at least %d arguments, got %d", minArgs, len(args))
	}

	in := make([]reflect.Value, 0, len(args)+1)
	if hasCtx {
		in = append(in, reflect.ValueOf(ctx))
	}

	for i, arg := range args {
		paramIdx := paramStart + i
		var targetType reflect.Type
		if ft.IsVariadic() && paramIdx >= ft.NumIn()-1 {
			targetType = ft.In(ft.NumIn() - 1).Elem()
		} else {
			targetType = ft.In(paramIdx)
		}

		converted, err := convertArg(arg, targetType)
		if err != nil {
			return nil, fmt.Errorf("argument %d: %w", i, err)
		}
		in = append(in, converted)
	}

	out := fv.Call(in)

	var errVal error
	if !out[1].IsNil() {
		errVal = out[1].Interface().(error)
	}
	if errVal != nil {
		return nil, errVal
	}

	result := out[0].Interface()
	return result, nil
}

func convertArg(arg any, target reflect.Type) (reflect.Value, error) {
	if arg == nil {
		return reflect.Zero(target), nil
	}
	av := reflect.ValueOf(arg)
	if av.Type().AssignableTo(target) {
		return av, nil
	}
	if av.Type().ConvertibleTo(target) {
		return av.Convert(target), nil
	}
	// Handle numeric conversions from CUE (int64/float64) to narrower Go types.
	switch target.Kind() {
	case reflect.Int, reflect.Int8, reflect.Int16, reflect.Int32, reflect.Int64:
		if f, ok := toFloat64Reflect(arg); ok {
			return reflect.ValueOf(f).Convert(target), nil
		}
	case reflect.Uint, reflect.Uint8, reflect.Uint16, reflect.Uint32, reflect.Uint64:
		if f, ok := toFloat64Reflect(arg); ok {
			return reflect.ValueOf(f).Convert(target), nil
		}
	case reflect.Float32, reflect.Float64:
		if f, ok := toFloat64Reflect(arg); ok {
			return reflect.ValueOf(f).Convert(target), nil
		}
	}
	return reflect.Value{}, fmt.Errorf("cannot convert %T to %s", arg, target)
}

func toFloat64Reflect(v any) (float64, bool) {
	f, err := toFloat64(v)
	return f, err == nil
}

func goTypeToCUEType(t reflect.Type) CUEType {
	switch t.Kind() {
	case reflect.String:
		return TypeString
	case reflect.Bool:
		return TypeBool
	case reflect.Int, reflect.Int8, reflect.Int16, reflect.Int32, reflect.Int64:
		return TypeInt
	case reflect.Uint, reflect.Uint8, reflect.Uint16, reflect.Uint32, reflect.Uint64:
		return TypeInt
	case reflect.Float32, reflect.Float64:
		return TypeFloat
	case reflect.Slice:
		if t.Elem().Kind() == reflect.Uint8 {
			return TypeBytes
		}
		return TypeList
	case reflect.Map:
		return TypeStruct
	case reflect.Interface:
		return TypeAny
	default:
		return TypeAny
	}
}
