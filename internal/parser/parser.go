// Package parser parses Ewe and delegates CUE expressions to CUE's public
// parser. Parsing performs no file I/O, module loading, or evaluation.
package parser

import (
	"fmt"

	cueerrors "cuelang.org/go/cue/errors"
	"cuelang.org/go/cue/literal"
	cueparser "cuelang.org/go/cue/parser"
	"cuelang.org/go/cue/token"
	"github.com/chazu/ewe/internal/syntax"
)

// Parse returns a complete AST or a diagnostic. filename identifies the source
// in diagnostics; src is always supplied by the caller, even for an empty file.
// Syntactically valid but unresolved CUE references are accepted.
func Parse(filename string, src []byte) (*syntax.File, error) {
	s := newSource(filename, src)
	tokens, err := lex(s)
	if err != nil {
		return nil, err
	}
	p := &parser{src: s, tokens: tokens}
	f := &syntax.File{Located: s.located(0, len(src)), Source: s.text}
	p.separators()
	for p.current().kind != token.EOF {
		var decl syntax.Decl
		switch p.current().lit {
		case "use":
			decl, err = p.importDecl()
		case "protocol":
			decl, err = p.protocol()
		case "object":
			decl, err = p.object()
		case "ask":
			decl, err = p.query()
		default:
			err = p.error("expected use, protocol, object, or ask")
		}
		if err != nil {
			return nil, err
		}
		f.Decls = append(f.Decls, decl)
		if err := p.statementEnd(token.EOF); err != nil {
			return nil, err
		}
	}
	return f, nil
}

type parser struct {
	src    *source
	tokens []lexeme
	i      int
}

func (p *parser) current() lexeme  { return p.tokens[p.i] }
func (p *parser) previous() lexeme { return p.tokens[p.i-1] }
func (p *parser) advance() lexeme {
	t := p.current()
	if t.kind != token.EOF {
		p.i++
	}
	return t
}

func (p *parser) error(message string) error {
	t := p.current()
	return p.src.errorAt(t.start, t.end, message)
}

func (p *parser) expect(kind token.Token) (lexeme, error) {
	if p.current().kind != kind {
		return lexeme{}, p.error(fmt.Sprintf("expected %s, found %s", kind, p.current().kind))
	}
	return p.advance(), nil
}

func (p *parser) keyword(word string) error {
	if p.current().lit != word {
		return p.error("expected " + word)
	}
	p.advance()
	return nil
}

func (p *parser) name() (lexeme, error) { return p.expect(token.IDENT) }

func (p *parser) separators() {
	for p.current().kind == token.COMMA || p.current().kind == token.SEMICOLON {
		p.advance()
	}
}

func (p *parser) statementEnd(close token.Token) error {
	if p.current().kind == close {
		return nil
	}
	if p.current().kind != token.COMMA && p.current().kind != token.SEMICOLON {
		return p.error("expected a newline or statement separator")
	}
	p.separators()
	return nil
}

func (p *parser) importDecl() (*syntax.Import, error) {
	start := p.advance().start // use
	if err := p.keyword("cue"); err != nil {
		return nil, err
	}
	pathToken, err := p.expect(token.STRING)
	if err != nil {
		return nil, err
	}
	path, err := literal.Unquote(pathToken.lit)
	if err != nil {
		return nil, p.src.errorAt(pathToken.start, pathToken.end, "expected a literal CUE import path")
	}
	if err := p.keyword("as"); err != nil {
		return nil, err
	}
	alias, err := p.name()
	if err != nil {
		return nil, err
	}
	return &syntax.Import{Located: p.src.located(start, alias.end), Path: path, Alias: alias.lit}, nil
}

func (p *parser) protocol() (*syntax.Protocol, error) {
	start := p.advance().start
	name, err := p.name()
	if err != nil {
		return nil, err
	}
	if _, err := p.expect(token.LBRACE); err != nil {
		return nil, err
	}
	n := &syntax.Protocol{Name: name.lit}
	p.separators()
	for p.current().kind != token.RBRACE {
		if p.current().lit != "relation" {
			return nil, p.error("expected relation declaration in protocol")
		}
		r, err := p.relation()
		if err != nil {
			return nil, err
		}
		n.Relations = append(n.Relations, r)
		if err := p.statementEnd(token.RBRACE); err != nil {
			return nil, err
		}
	}
	end := p.advance().end
	n.Located = p.src.located(start, end)
	return n, nil
}

func (p *parser) object() (*syntax.Object, error) {
	start := p.advance().start
	name, err := p.name()
	if err != nil {
		return nil, err
	}
	n := &syntax.Object{Name: name.lit}
	if p.current().kind == token.LPAREN {
		n.Parameters, err = p.parameters()
		if err != nil {
			return nil, err
		}
	}
	if p.current().lit == "implements" {
		p.advance()
		for {
			name, err := p.name()
			if err != nil {
				return nil, err
			}
			n.Implements = append(n.Implements, name.lit)
			if p.current().kind != token.COMMA || p.current().lit == "\n" {
				break
			}
			p.advance()
		}
	}
	if _, err := p.expect(token.LBRACE); err != nil {
		return nil, err
	}
	p.separators()
	for p.current().kind != token.RBRACE {
		var member syntax.Member
		switch {
		case p.current().lit == "relation" || p.current().lit == "public":
			member, err = p.relation()
		case p.current().kind == token.IDENT && p.current().lit == "facts" && p.tokens[p.i+1].kind != token.LPAREN:
			member, err = p.factSource()
		default:
			member, err = p.clause()
		}
		if err != nil {
			return nil, err
		}
		n.Members = append(n.Members, member)
		if err := p.statementEnd(token.RBRACE); err != nil {
			return nil, err
		}
	}
	n.Located = p.src.located(start, p.advance().end)
	return n, nil
}

func (p *parser) relation() (*syntax.Relation, error) {
	start := p.current().start
	public := p.current().lit == "public"
	if public {
		p.advance()
	}
	if err := p.keyword("relation"); err != nil {
		return nil, err
	}
	name, err := p.name()
	if err != nil {
		return nil, err
	}
	parameters, err := p.parameters()
	if err != nil {
		return nil, err
	}
	return &syntax.Relation{Located: p.src.located(start, p.previous().end), Name: name.lit, Public: public, Parameters: parameters}, nil
}

func (p *parser) factSource() (*syntax.FactSource, error) {
	start := p.advance().start
	expr, err := p.cueExpr(false)
	if err != nil {
		return nil, err
	}
	return &syntax.FactSource{Located: p.src.located(start, expr.Span.End.Offset), Expr: expr}, nil
}

func (p *parser) parameters() ([]syntax.Parameter, error) {
	if _, err := p.expect(token.LPAREN); err != nil {
		return nil, err
	}
	var out []syntax.Parameter
	p.argumentNewlines()
	for p.current().kind != token.RPAREN {
		name, err := p.name()
		if err != nil {
			return nil, err
		}
		if _, err := p.expect(token.COLON); err != nil {
			return nil, err
		}
		constraint, err := p.cueExpr(false)
		if err != nil {
			return nil, err
		}
		out = append(out, syntax.Parameter{Located: p.src.located(name.start, constraint.Span.End.Offset), Name: name.lit, Constraint: constraint})
		if err := p.argumentEnd(); err != nil {
			return nil, err
		}
	}
	p.advance()
	return out, nil
}

func (p *parser) clause() (*syntax.Clause, error) {
	head, err := p.goal()
	if err != nil {
		return nil, err
	}
	n := &syntax.Clause{Head: head, Located: head.Located}
	if p.current().kind != token.IF {
		return n, nil
	}
	p.advance()
	n.Rule = true
	if _, err := p.expect(token.LBRACE); err != nil {
		return nil, err
	}
	p.separators()
	for p.current().kind != token.RBRACE {
		goal, err := p.goal()
		if err != nil {
			return nil, err
		}
		n.Body = append(n.Body, goal)
		if err := p.statementEnd(token.RBRACE); err != nil {
			return nil, err
		}
	}
	n.Located = p.src.located(head.Span.Start.Offset, p.advance().end)
	return n, nil
}

func (p *parser) query() (*syntax.Query, error) {
	start := p.advance().start
	goal, err := p.goal()
	if err != nil {
		return nil, err
	}
	n := &syntax.Query{Goal: goal}
	if p.current().lit == "with" {
		p.advance()
		if p.current().kind != token.LBRACE {
			return nil, p.error("expected CUE struct after with")
		}
		n.Options, err = p.cueExpr(false)
		if err != nil {
			return nil, err
		}
	}
	n.Located = p.src.located(start, p.previous().end)
	return n, nil
}

func (p *parser) goal() (syntax.Goal, error) {
	name, err := p.name()
	if err != nil {
		return syntax.Goal{}, err
	}
	n := syntax.Goal{Relation: name.lit}
	if p.current().kind == token.LPAREN {
		n.Args, err = p.arguments()
		if err != nil {
			return n, err
		}
	} else if p.current().kind != token.PERIOD {
		return n, p.error("expected '(' or '.' after goal name")
	}
	if p.current().kind == token.PERIOD {
		n.Receiver = &syntax.ObjectRef{Located: p.src.located(name.start, p.previous().end), Name: name.lit, Instantiated: p.previous().kind == token.RPAREN, Args: n.Args}
		p.advance()
		relation, err := p.name()
		if err != nil {
			return n, err
		}
		n.Relation = relation.lit
		n.Args, err = p.arguments()
		if err != nil {
			return n, err
		}
	}
	n.Located = p.src.located(name.start, p.previous().end)
	return n, nil
}

func (p *parser) arguments() ([]syntax.Term, error) {
	if _, err := p.expect(token.LPAREN); err != nil {
		return nil, err
	}
	var args []syntax.Term
	p.argumentNewlines()
	for p.current().kind != token.RPAREN {
		var term syntax.Term
		if p.current().kind == token.OPTION {
			start := p.advance().start
			name, err := p.name()
			if err != nil {
				return nil, err
			}
			term = &syntax.Variable{Located: p.src.located(start, name.end), Name: name.lit}
		} else {
			explicit := p.current().lit == "cue"
			if explicit {
				p.advance()
				if p.current().kind != token.LBRACE {
					return nil, p.error("expected CUE struct after cue")
				}
			}
			var err error
			term, err = p.cueExpr(explicit)
			if err != nil {
				return nil, err
			}
		}
		args = append(args, term)
		if err := p.argumentEnd(); err != nil {
			return nil, err
		}
	}
	p.advance()
	return args, nil
}

func (p *parser) argumentNewlines() {
	for p.current().kind == token.COMMA && p.current().lit == "\n" {
		p.advance()
	}
}

func (p *parser) argumentEnd() error {
	if p.current().kind == token.RPAREN {
		return nil
	}
	if _, err := p.expect(token.COMMA); err != nil {
		return err
	}
	p.argumentNewlines()
	return nil
}

func (p *parser) cueExpr(explicit bool) (*syntax.CUEExpr, error) {
	start := p.current().start
	end := start
	var closes []token.Token
	for {
		t := p.current()
		if len(closes) == 0 && (t.kind == token.COMMA || t.kind == token.RPAREN || t.kind == token.RBRACE || t.kind == token.SEMICOLON || t.kind == token.EOF) {
			break
		}
		switch t.kind {
		case token.EOF:
			return nil, p.error("unterminated CUE expression")
		case token.LPAREN:
			closes = append(closes, token.RPAREN)
		case token.LBRACK:
			closes = append(closes, token.RBRACK)
		case token.LBRACE:
			closes = append(closes, token.RBRACE)
		case token.RPAREN, token.RBRACK, token.RBRACE:
			if len(closes) == 0 || closes[len(closes)-1] != t.kind {
				return nil, p.error("mismatched delimiter in CUE expression")
			}
			closes = closes[:len(closes)-1]
		}
		end = p.advance().end
	}
	if end == start {
		return nil, p.error("expected CUE expression")
	}
	text := p.src.text[start:end]
	expr, err := cueparser.ParseExpr(p.src.filename, text, cueparser.ParseComments, cueparser.AllErrors)
	if err != nil {
		// Preserve the complete CUE error as a cause, while displaying its first
		// diagnostic in original Ewe coordinates. The AST is not evaluated.
		diagnostics := cueerrors.Errors(err)
		position := start
		message := err.Error()
		if len(diagnostics) > 0 {
			first := diagnostics[0]
			if first.Position().IsValid() {
				position += first.Position().Offset()
			}
			message = first.Error()
		}
		return nil, &Error{Span: p.src.span(position, position), Message: "CUE expression: " + message, Cause: err}
	}
	return &syntax.CUEExpr{Located: p.src.located(start, end), Expr: expr, Text: text, Explicit: explicit}, nil
}
