package main

import (
	"bytes"
	"go/scanner"
	"go/token"
	"slices"
)

type syntaxToken struct {
	kind    token.Token
	offset  int
	before  int // includes trailing comments on the preceding statement
	literal string
}

func scanSyntax(path string, src []byte) []syntaxToken {
	file := token.NewFileSet().AddFile(path, -1, len(src))
	var scan scanner.Scanner
	scan.Init(file, src, nil, scanner.ScanComments)
	var tokens []syntaxToken
	comment := -1
	for {
		pos, kind, literal := scan.Scan()
		offset := file.Offset(pos)
		if kind == token.COMMENT {
			if comment < 0 {
				comment = offset
			}
			continue
		}
		before := offset
		if comment >= 0 {
			before = comment
			comment = -1
		}
		tokens = append(tokens, syntaxToken{kind, offset, before, literal})
		if kind == token.EOF {
			return tokens
		}
	}
}

// Only unambiguous statement starters qualify. In particular, operators,
// selectors and another '(' can continue an ordinary Go condition.
func startsIfBody(kind token.Token) bool {
	switch kind {
	case token.IDENT, token.RETURN, token.BREAK, token.CONTINUE, token.GOTO,
		token.GO, token.DEFER, token.VAR, token.CONST, token.TYPE:
		return true
	}
	return false
}

// Use Go's implicit semicolons to find the end, ignoring separators in
// function literals, composite literals, calls and indexes.
func ifBodyEnd(tokens []syntaxToken) int {
	depth := 0
	for _, t := range tokens {
		switch t.kind {
		case token.LPAREN, token.LBRACK, token.LBRACE:
			depth++
		case token.RPAREN, token.RBRACK, token.RBRACE:
			if depth == 0 {
				return t.before
			}
			depth--
		case token.SEMICOLON, token.ELSE, token.EOF:
			if depth == 0 {
				return t.before
			}
		}
	}
	return -1
}

func lowerSingleIfs(path string, src []byte) []byte {
	tokens := scanSyntax(path, src)
	var edits []edit
	var parens []int
	for i, t := range tokens {
		switch t.kind {
		case token.LPAREN:
			parens = append(parens, i)
		case token.RPAREN:
			if len(parens) == 0 {
				continue
			}
			open := parens[len(parens)-1]
			parens = parens[:len(parens)-1]
			if open == 0 || tokens[open-1].kind != token.IF || !startsIfBody(tokens[i+1].kind) {
				continue
			}
			start := tokens[i+1].offset
			end := ifBodyEnd(tokens[i+1:])
			if end <= start {
				continue
			}
			edits = append(edits, edit{start, start, "{ "}, edit{end, end, " }"})
		}
	}
	if len(edits) == 0 {
		return nil
	}
	// A body can itself contain a function literal with a shorthand if.
	slices.SortFunc(edits, func(a, b edit) int { return a.start - b.start })
	var out bytes.Buffer
	last := 0
	for _, e := range edits {
		out.Write(src[last:e.start])
		out.WriteString(e.text)
		last = e.start
	}
	out.Write(src[last:])
	return out.Bytes()
}
