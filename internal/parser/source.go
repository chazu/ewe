package parser

import (
	"fmt"
	"sort"

	"github.com/chazu/ewe/internal/syntax"
)

// Error is a diagnostic in the original Ewe file. Cause retains an underlying
// CUE error when delegation or scanning failed.
type Error struct {
	Span    syntax.Span
	Message string
	Cause   error
}

func (e *Error) Error() string {
	p := e.Span.Start
	return fmt.Sprintf("%s:%d:%d: %s", p.Filename, p.Line, p.Column, e.Message)
}

func (e *Error) Unwrap() error { return e.Cause }

type source struct {
	filename string
	text     string
	lines    []int
}

func newSource(filename string, src []byte) *source {
	s := &source{filename: filename, text: string(src), lines: []int{0}}
	for i, b := range src {
		if b == '\n' {
			s.lines = append(s.lines, i+1)
		}
	}
	return s
}

func (s *source) position(offset int) syntax.Position {
	offset = max(0, min(offset, len(s.text)))
	line := sort.Search(len(s.lines), func(i int) bool { return s.lines[i] > offset }) - 1
	return syntax.Position{Filename: s.filename, Offset: offset, Line: line + 1, Column: offset - s.lines[line] + 1}
}

func (s *source) span(start, end int) syntax.Span {
	return syntax.Span{Start: s.position(start), End: s.position(end)}
}

func (s *source) located(start, end int) syntax.Located {
	return syntax.Located{Span: s.span(start, end)}
}

func (s *source) errorAt(start, end int, message string) *Error {
	return &Error{Span: s.span(start, end), Message: message}
}
