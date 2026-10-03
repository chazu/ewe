package cuefunc

import (
	"encoding/json"
	"fmt"
	"reflect"
	"sort"
	"strconv"
	"strings"

	"cuelang.org/go/cue"
	"cuelang.org/go/cue/ast"
	"cuelang.org/go/cue/token"
)

// RevealedSecret wraps a revealed secret value. It is the fail-closed sentinel
// of the ewe secret model: a Go sink may receive a RevealedSecret from its
// reveal closure and must unwrap it at the syscall. If a revealed secret ever
// reaches goToCUEExpr — i.e. a sink wrongly tried to splice it back into CUE
// source — conversion is a hard error rather than a rendered literal, turning a
// silent leak into a build failure (defense-in-depth behind the keystone
// property that a ref struct cannot be interpolated into a CUE string).
type RevealedSecret struct{ value string }

// NewRevealedSecret wraps a revealed secret value.
func NewRevealedSecret(s string) RevealedSecret { return RevealedSecret{value: s} }

// Value returns the wrapped plaintext. Sinks call this at the syscall; callers
// must not log or otherwise persist the result.
func (r RevealedSecret) Value() string { return r.value }

// goToCUEExpr converts a Go value to a CUE AST expression node.
func goToCUEExpr(val any) (ast.Expr, error) {
	if val == nil {
		return ast.NewIdent("null"), nil
	}

	switch v := val.(type) {
	case RevealedSecret, *RevealedSecret:
		return nil, fmt.Errorf("goToCUEExpr: refusing to render a revealed secret into CUE source (fail-closed)")

	case json.Number:
		// Preserve number type from JSON: an integral value (no '.', 'e', 'E')
		// renders as an INT so it interpolates as "1", not "1.0" — critical for
		// entity IDs spliced into URLs/paths. Everything else is a FLOAT.
		s := v.String()
		if strings.ContainsAny(s, ".eE") {
			return &ast.BasicLit{Kind: token.FLOAT, Value: s}, nil
		}
		return &ast.BasicLit{Kind: token.INT, Value: s}, nil

	case string:
		return &ast.BasicLit{Kind: token.STRING, Value: strconv.Quote(v)}, nil

	case bool:
		if v {
			return ast.NewIdent("true"), nil
		}
		return ast.NewIdent("false"), nil

	case int:
		return &ast.BasicLit{Kind: token.INT, Value: strconv.Itoa(v)}, nil
	case int8:
		return &ast.BasicLit{Kind: token.INT, Value: strconv.FormatInt(int64(v), 10)}, nil
	case int16:
		return &ast.BasicLit{Kind: token.INT, Value: strconv.FormatInt(int64(v), 10)}, nil
	case int32:
		return &ast.BasicLit{Kind: token.INT, Value: strconv.FormatInt(int64(v), 10)}, nil
	case int64:
		return &ast.BasicLit{Kind: token.INT, Value: strconv.FormatInt(v, 10)}, nil

	case float32:
		return &ast.BasicLit{Kind: token.FLOAT, Value: formatFloat(float64(v))}, nil
	case float64:
		return &ast.BasicLit{Kind: token.FLOAT, Value: formatFloat(v)}, nil

	case []any:
		return sliceToCUEList(v)

	case map[string]any:
		return mapToCUEStruct(v)
	}

	// Handle arbitrary slices via reflect.
	rv := reflect.ValueOf(val)
	if rv.Kind() == reflect.Slice {
		elems := make([]any, rv.Len())
		for i := 0; i < rv.Len(); i++ {
			elems[i] = rv.Index(i).Interface()
		}
		return sliceToCUEList(elems)
	}

	return nil, fmt.Errorf("goToCUEExpr: unsupported type %T", val)
}

// formatFloat formats a float64 for CUE, ensuring a decimal point is always present.
func formatFloat(f float64) string {
	s := strconv.FormatFloat(f, 'f', -1, 64)
	// Ensure there is always a decimal point.
	hasDot := false
	for _, c := range s {
		if c == '.' {
			hasDot = true
			break
		}
	}
	if !hasDot {
		s += ".0"
	}
	return s
}

// sliceToCUEList converts a []any to an ast.ListLit.
func sliceToCUEList(vals []any) (*ast.ListLit, error) {
	elts := make([]ast.Expr, len(vals))
	for i, v := range vals {
		expr, err := goToCUEExpr(v)
		if err != nil {
			return nil, fmt.Errorf("list element %d: %w", i, err)
		}
		elts[i] = expr
	}
	return &ast.ListLit{Elts: elts}, nil
}

// mapToCUEStruct converts a map[string]any to an ast.StructLit with sorted keys.
func mapToCUEStruct(m map[string]any) (*ast.StructLit, error) {
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	sort.Strings(keys)

	elts := make([]ast.Decl, len(keys))
	for i, k := range keys {
		valExpr, err := goToCUEExpr(m[k])
		if err != nil {
			return nil, fmt.Errorf("field %q: %w", k, err)
		}
		elts[i] = &ast.Field{
			Label: ast.NewIdent(k),
			Value: valExpr,
		}
	}
	return &ast.StructLit{Elts: elts}, nil
}

// cueExprToGo converts a CUE AST expression to a Go value.
func cueExprToGo(expr ast.Expr) (any, error) {
	switch e := expr.(type) {
	case *ast.BasicLit:
		return basicLitToGo(e)

	case *ast.Ident:
		switch e.Name {
		case "true":
			return true, nil
		case "false":
			return false, nil
		case "null":
			return nil, nil
		default:
			return nil, fmt.Errorf("cueExprToGo: unsupported identifier %q", e.Name)
		}

	case *ast.ListLit:
		result := make([]any, len(e.Elts))
		for i, elt := range e.Elts {
			v, err := cueExprToGo(elt)
			if err != nil {
				return nil, fmt.Errorf("list element %d: %w", i, err)
			}
			result[i] = v
		}
		return result, nil

	case *ast.StructLit:
		result := make(map[string]any, len(e.Elts))
		for _, decl := range e.Elts {
			field, ok := decl.(*ast.Field)
			if !ok {
				continue
			}
			name, err := fieldLabelName(field.Label)
			if err != nil {
				return nil, err
			}
			v, err := cueExprToGo(field.Value)
			if err != nil {
				return nil, fmt.Errorf("field %q: %w", name, err)
			}
			result[name] = v
		}
		return result, nil

	case *ast.UnaryExpr:
		if e.Op == token.SUB {
			inner, err := cueExprToGo(e.X)
			if err != nil {
				return nil, fmt.Errorf("unary negation: %w", err)
			}
			switch n := inner.(type) {
			case int64:
				return -n, nil
			case float64:
				return -n, nil
			default:
				return nil, fmt.Errorf("cueExprToGo: cannot negate non-numeric type %T", inner)
			}
		}
		return nil, fmt.Errorf("cueExprToGo: unsupported unary operator %v", e.Op)

	default:
		return nil, fmt.Errorf("cueExprToGo: unsupported expression type %T", expr)
	}
}

// basicLitToGo converts an ast.BasicLit to its Go equivalent.
func basicLitToGo(lit *ast.BasicLit) (any, error) {
	switch lit.Kind {
	case token.STRING:
		s, err := strconv.Unquote(lit.Value)
		if err != nil {
			return nil, fmt.Errorf("invalid string literal %q: %w", lit.Value, err)
		}
		return s, nil

	case token.INT:
		n, err := strconv.ParseInt(lit.Value, 0, 64)
		if err != nil {
			return nil, fmt.Errorf("invalid int literal %q: %w", lit.Value, err)
		}
		return n, nil

	case token.FLOAT:
		f, err := strconv.ParseFloat(lit.Value, 64)
		if err != nil {
			return nil, fmt.Errorf("invalid float literal %q: %w", lit.Value, err)
		}
		return f, nil

	default:
		return nil, fmt.Errorf("basicLitToGo: unsupported token kind %v", lit.Kind)
	}
}

// fieldLabelName extracts the string name from a field label.
func fieldLabelName(label ast.Label) (string, error) {
	switch l := label.(type) {
	case *ast.Ident:
		return l.Name, nil
	case *ast.BasicLit:
		if l.Kind == token.STRING {
			return strconv.Unquote(l.Value)
		}
		return l.Value, nil
	default:
		return "", fmt.Errorf("fieldLabelName: unsupported label type %T", label)
	}
}

// cueValueToGo converts a CUE runtime value to a Go value.
func cueValueToGo(v cue.Value) (any, error) {
	switch v.Kind() {
	case cue.StringKind:
		return v.String()

	case cue.BoolKind:
		return v.Bool()

	case cue.IntKind:
		n, err := v.Int64()
		if err != nil {
			return nil, err
		}
		return n, nil

	case cue.FloatKind:
		f, err := v.Float64()
		if err != nil {
			return nil, err
		}
		return f, nil

	case cue.NullKind:
		return nil, nil

	case cue.ListKind:
		iter, err := v.List()
		if err != nil {
			return nil, err
		}
		var result []any
		for iter.Next() {
			elem, err := cueValueToGo(iter.Value())
			if err != nil {
				return nil, err
			}
			result = append(result, elem)
		}
		return result, nil

	case cue.StructKind:
		iter, err := v.Fields(cue.Optional(true))
		if err != nil {
			return nil, err
		}
		result := make(map[string]any)
		for iter.Next() {
			sel := iter.Selector()
			key := sel.String()
			if sel.IsString() {
				key = sel.Unquoted() // strip quotes from labels like "PRIVATE-TOKEN"
			}
			val, err := cueValueToGo(iter.Value())
			if err != nil {
				return nil, fmt.Errorf("field %q: %w", key, err)
			}
			result[key] = val
		}
		return result, nil

	case cue.NumberKind:
		// NumberKind means it could be int or float; try int first.
		if n, err := v.Int64(); err == nil {
			return n, nil
		}
		f, err := v.Float64()
		if err != nil {
			return nil, err
		}
		return f, nil

	default:
		return nil, fmt.Errorf("cueValueToGo: unsupported CUE kind %v", v.Kind())
	}
}
