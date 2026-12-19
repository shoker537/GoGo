package main

import (
	"bytes"
	"fmt"
	"go/token"
)

// Temporarily express each conditional as a call so go/types can resolve
// its operands independently. Process the rightmost ? first, so nested
// choices are grouped right-to-left and calls remain single operands.
func normalizeChoices(path string, src []byte) ([]byte, string, error) {
	marker := "__gogoChoice"
	for bytes.Contains(src, []byte(marker)) {
		marker += "_"
	}
	changed := false
	for {
		tokens := scanSyntax(path, src)
		q := -1
		for i, t := range tokens {
			if t.kind == token.ILLEGAL && src[t.offset] == '?' {
				q = i
			}
		}
		if q < 0 {
			break
		}
		first := choiceStart(tokens, q)
		colon, last := choiceEnd(tokens, q)
		if first >= q || colon < 0 || colon+1 >= last {
			line := bytes.Count(src[:tokens[q].offset], []byte("\n")) + 1
			return nil, "", fmt.Errorf("%s:%d: expected condition ? value : alternative or pointer ?: fallback", path, line)
		}
		start, end := tokens[first].offset, tokens[last].before
		var buf bytes.Buffer
		buf.Write(src[:start])
		buf.WriteString(marker + "(")
		buf.Write(src[start:tokens[q].offset])
		if colon != q+1 {
			buf.WriteByte(',')
			buf.Write(src[tokens[q].offset+1 : tokens[colon].offset])
		}
		buf.WriteByte(',')
		buf.Write(src[tokens[colon].offset+1 : end])
		buf.WriteByte(')')
		buf.Write(src[end:])
		src = buf.Bytes()
		changed = true
	}
	if !changed {
		return src, "", nil
	}
	return src, marker, nil
}

func arrowAt(ts []syntaxToken, i int) bool {
	return i >= 0 && i+1 < len(ts) && ts[i].kind == token.SUB && ts[i+1].kind == token.GTR && ts[i].offset+1 == ts[i+1].offset
}

func choiceStart(ts []syntaxToken, q int) int {
	depth, first := 0, q
	for first > 0 {
		i := first - 1
		k := ts[i].kind
		if k == token.RPAREN || k == token.RBRACK || k == token.RBRACE {
			depth++
		}
		if depth == 0 && (k == token.LPAREN || k == token.LBRACK || k == token.LBRACE || k == token.COMMA ||
			k == token.SEMICOLON || k == token.ASSIGN || k == token.DEFINE || k == token.RETURN || k == token.CASE ||
			k == token.VAR || k == token.CONST || k == token.COLON || k == token.ILLEGAL || arrowAt(ts, i-1)) {
			break
		}
		if k == token.LPAREN || k == token.LBRACK || k == token.LBRACE {
			depth--
		}
		first = i
	}
	return first
}

func choiceEnd(ts []syntaxToken, q int) (int, int) {
	depth, colon := 0, -1
	for i := q + 1; i < len(ts); i++ {
		if depth == 0 && arrowAt(ts, i) {
			return colon, i
		}
		switch ts[i].kind {
		case token.LPAREN, token.LBRACK, token.LBRACE:
			depth++
		case token.RPAREN, token.RBRACK, token.RBRACE:
			if depth == 0 {
				return colon, i
			}
			depth--
		case token.COLON:
			if depth != 0 {
				continue
			}
			if colon >= 0 {
				return colon, i
			}
			colon = i
		case token.COMMA, token.SEMICOLON, token.EOF:
			if depth == 0 {
				return colon, i
			}
		}
	}
	return -1, len(ts) - 1
}
