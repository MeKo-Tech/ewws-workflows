package main

import (
	"strings"
)

// jsCall is one describe/it/test call found in a JS/TS test file.
type jsCall struct {
	title     string
	line      int
	group     bool // describe
	skip      bool // .skip, .todo, x-prefix
	only      bool // .only, f-prefix
	start     int  // offset of the call's opening parenthesis
	end       int  // offset of its closing parenthesis
	todo      bool
	titleOkay bool
}

var jsCallees = map[string]struct{ group, skip, only bool }{
	"describe":  {group: true},
	"suite":     {group: true},
	"context":   {group: true},
	"it":        {},
	"test":      {},
	"xdescribe": {group: true, skip: true},
	"xit":       {skip: true},
	"xtest":     {skip: true},
	"fdescribe": {group: true, only: true},
	"fit":       {only: true},
}

// extractJS lists the tests of a Jest/Vitest/Playwright file by their own
// title (the string passed to it/test/describe). A test is disabled when it
// or an enclosing describe is skipped or todo, or when another call in the
// file is focused with .only.
//
// The scanner understands strings, template literals and comments; it does not
// parse regular-expression literals, so an unbalanced parenthesis inside a
// regex literal can shift the describe ranges. Test titles are still found.
func extractJS(src []byte) ([]found, error) {
	s := string(src)
	calls := scanJSCalls(s)

	anyOnly := false

	for _, c := range calls {
		if c.only {
			anyOnly = true
		}
	}

	var out []found

	for i, c := range calls {
		if !c.titleOkay {
			continue
		}

		f := found{Name: c.title, Line: c.line}

		switch {
		case c.todo:
			f.Disabled = "marked .todo"
		case c.skip:
			f.Disabled = "skipped"
		}

		inOnly := c.only

		for j, outer := range calls {
			if j == i || !outer.group || outer.start > c.start || outer.end < c.end {
				continue
			}

			if outer.skip && f.Disabled == "" {
				f.Disabled = "inside a skipped describe " + quote(outer.title)
			}

			if outer.only {
				inOnly = true
			}
		}

		if anyOnly && !inOnly && f.Disabled == "" {
			f.Disabled = "not run: another test in this file is focused with .only"
		}

		if c.group && f.Disabled == "" {
			// A describe is evidence only through its tests; it carries no
			// disabled state of its own beyond the above.
			f.Empty = !hasChild(calls, i)
		}

		out = append(out, f)
	}

	return out, nil
}

func hasChild(calls []jsCall, i int) bool {
	for j, c := range calls {
		if j != i && c.start > calls[i].start && c.end < calls[i].end {
			return true
		}
	}

	return false
}

func quote(s string) string { return "\"" + s + "\"" }

func scanJSCalls(s string) []jsCall {
	var calls []jsCall

	for i := 0; i < len(s); {
		if n := skipTrivia(s, i); n != i {
			i = n

			continue
		}

		if q := s[i]; q == '\'' || q == '"' || q == '`' {
			_, i = readString(s, i)

			continue
		}

		if !isIdentStart(s[i]) {
			i++

			continue
		}

		j := i
		for j < len(s) && isIdentPart(s[j]) {
			j++
		}

		word := s[i:j]
		kind, ok := jsCallees[word]

		if !ok || (i > 0 && (s[i-1] == '.' || isIdentPart(s[i-1]))) {
			i = j

			continue
		}

		call, next, ok := parseJSCall(s, i, j, kind.group, kind.skip, kind.only)
		if ok {
			calls = append(calls, call)
		}

		i = next
	}

	return calls
}

// parseJSCall reads `name(.mod)*[.each(...)|.each`...`]('title', ...)` from j
// on. It returns the offset to continue scanning from: just after the title,
// so nested calls inside the callback are found too.
func parseJSCall(s string, i, j int, group, skip, only bool) (jsCall, int, bool) {
	c := jsCall{group: group, skip: skip, only: only, line: 1 + strings.Count(s[:i], "\n")}

	for {
		k := skipSpace(s, j)
		if k >= len(s) || s[k] != '.' {
			j = k

			break
		}

		m := skipSpace(s, k+1)
		e := m

		for e < len(s) && isIdentPart(s[e]) {
			e++
		}

		mod := s[m:e]
		j = e

		switch mod {
		case "skip", "skipIf", "runIf":
			c.skip = c.skip || mod == "skip"
		case "todo":
			c.todo = true
		case "only":
			c.only = true
		case "each", "for":
			k = skipSpace(s, j)
			if k < len(s) && s[k] == '`' {
				_, j = readString(s, k)
			} else if k < len(s) && s[k] == '(' {
				j = matchParen(s, k) + 1
			}
		case "":
			return c, j, false
		}
	}

	if j >= len(s) || s[j] != '(' {
		return c, j, false
	}

	c.start = j
	c.end = matchParen(s, j)

	k := skipSpace(s, j+1)
	if k < len(s) && (s[k] == '\'' || s[k] == '"' || s[k] == '`') {
		title, next := readString(s, k)
		c.title = title
		c.titleOkay = true

		return c, next, true
	}

	return c, j + 1, true
}

func skipSpace(s string, i int) int {
	for i < len(s) {
		if n := skipTrivia(s, i); n != i {
			i = n

			continue
		}

		if s[i] == ' ' || s[i] == '\t' || s[i] == '\n' || s[i] == '\r' {
			i++

			continue
		}

		break
	}

	return i
}

// skipTrivia skips one comment at i, returning i unchanged when there is none.
func skipTrivia(s string, i int) int {
	if i+1 >= len(s) || s[i] != '/' {
		return i
	}

	switch s[i+1] {
	case '/':
		if n := strings.IndexByte(s[i:], '\n'); n >= 0 {
			return i + n + 1
		}

		return len(s)
	case '*':
		if n := strings.Index(s[i+2:], "*/"); n >= 0 {
			return i + 2 + n + 2
		}

		return len(s)
	}

	return i
}

// readString reads the string literal starting at i and returns its unescaped
// content and the offset after the closing quote. Template literals keep their
// ${...} placeholders verbatim.
func readString(s string, i int) (string, int) {
	q := s[i]

	var b strings.Builder

	depth := 0

	for k := i + 1; k < len(s); k++ {
		ch := s[k]

		switch {
		case ch == '\\' && k+1 < len(s):
			k++
			b.WriteByte(s[k])
		case q == '`' && ch == '$' && k+1 < len(s) && s[k+1] == '{':
			depth++
			b.WriteByte(ch)
		case q == '`' && ch == '}' && depth > 0:
			depth--
			b.WriteByte(ch)
		case ch == q && depth == 0:
			return b.String(), k + 1
		case ch == '\n' && q != '`':
			return b.String(), k
		default:
			b.WriteByte(ch)
		}
	}

	return b.String(), len(s)
}

// matchParen returns the offset of the parenthesis closing the one at i, or
// len(s)-1 when it is not closed.
func matchParen(s string, i int) int {
	depth := 0

	for k := i; k < len(s); {
		if n := skipTrivia(s, k); n != k {
			k = n

			continue
		}

		switch s[k] {
		case '\'', '"', '`':
			_, k = readString(s, k)

			continue
		case '(':
			depth++
		case ')':
			depth--
			if depth == 0 {
				return k
			}
		}

		k++
	}

	return len(s) - 1
}

func isIdentStart(c byte) bool {
	return c == '_' || c == '$' || (c >= 'a' && c <= 'z') || (c >= 'A' && c <= 'Z')
}

func isIdentPart(c byte) bool { return isIdentStart(c) || (c >= '0' && c <= '9') }
