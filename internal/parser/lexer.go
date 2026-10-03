package parser

import (
	"strings"

	cueerrors "cuelang.org/go/cue/errors"
	"cuelang.org/go/cue/scanner"
	"cuelang.org/go/cue/token"
)

type lexeme struct {
	kind       token.Token
	lit        string
	start, end int
}

// lex uses CUE's public scanner for both languages' shared lexical syntax.
// Interpolated strings are folded into a single lexeme so commas, braces and
// parentheses inside their expressions cannot terminate an Ewe argument.
func lex(src *source) ([]lexeme, error) {
	var scan scanner.Scanner
	var scanErr *Error
	file := token.NewFile(src.filename, -1, len(src.text))
	scan.Init(file, []byte(src.text), func(pos token.Pos, message string, args []interface{}) {
		if scanErr == nil {
			cause := cueerrors.Newf(pos, message, args...)
			scanErr = src.errorAt(pos.Offset(), pos.Offset(), cause.Error())
			scanErr.Cause = cause
		}
	}, scanner.ScanComments)

	var out []lexeme
	for {
		pos, kind, lit := scan.Scan()
		if scanErr != nil {
			return nil, scanErr
		}
		start := pos.Offset()
		if kind == token.INTERPOLATION {
			if err := finishInterpolation(&scan, src, &scanErr); err != nil {
				return nil, err
			}
			kind = token.STRING
			lit = src.text[start:scan.Offset()]
		}
		end := scan.Offset()
		if kind == token.COMMA && lit == "\n" {
			end = start // synthetic separator; scanner may already be past whitespace
		}
		if kind != token.COMMENT {
			out = append(out, lexeme{kind: kind, lit: lit, start: start, end: end})
		}
		if kind == token.EOF {
			return out, nil
		}
	}
}

func finishInterpolation(scan *scanner.Scanner, src *source, scanErr **Error) error {
	// The scanner leaves each interpolation's opening parenthesis unconsumed.
	// Mark its frame separately from ordinary parentheses. The iterative stack
	// also handles nested interpolated strings without recursive Go calls.
	var frames []bool
	interpolation := true
	for {
		pos, kind, _ := scan.Scan()
		if *scanErr != nil {
			return *scanErr
		}
		switch kind {
		case token.EOF:
			return src.errorAt(pos.Offset(), pos.Offset(), "unterminated CUE string interpolation")
		case token.INTERPOLATION:
			interpolation = true
		case token.LPAREN:
			frames = append(frames, interpolation)
			interpolation = false
		case token.RPAREN:
			if len(frames) == 0 {
				return src.errorAt(pos.Offset(), scan.Offset(), "unexpected ')' in CUE string interpolation")
			}
			frame := frames[len(frames)-1]
			frames = frames[:len(frames)-1]
			if frame {
				segment := scan.ResumeInterpolation()
				if *scanErr != nil {
					return *scanErr
				}
				interpolation = strings.HasSuffix(segment, "(")
				if !interpolation && len(frames) == 0 {
					return nil
				}
			}
		}
	}
}
