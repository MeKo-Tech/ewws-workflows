package main

import (
	"bufio"
	"bytes"
	"regexp"
	"strings"
)

var (
	pyDef   = regexp.MustCompile(`^(\s*)(?:async\s+)?def\s+(test\w*)\s*\(`)
	pyClass = regexp.MustCompile(`^(\s*)class\s+(Test\w*)\s*[(:]`)
	pySkip  = regexp.MustCompile(`@(?:pytest\.mark\.(?:skip|xfail)\b(?:\s*\(|\s*$)|unittest\.(?:skip|expectedFailure)\b)`)
)

// extractPython lists pytest/unittest tests: top-level `def test_x` as
// "test_x", classes `class TestX` as "TestX" and their methods as
// "TestX::test_y" (pytest node-id style). A skip or xfail decorator disables
// the function; on a class it disables every method too.
func extractPython(src []byte) ([]found, error) {
	type class struct {
		name     string
		indent   int
		disabled string
	}

	var (
		out        []found
		classes    []class
		decorators []string
	)

	sc := bufio.NewScanner(bytes.NewReader(src))
	sc.Buffer(make([]byte, 0, 64*1024), 1<<20)

	for lineNo := 1; sc.Scan(); lineNo++ {
		line := sc.Text()
		trimmed := strings.TrimSpace(line)

		if trimmed == "" || strings.HasPrefix(trimmed, "#") {
			continue
		}

		indent := len(line) - len(strings.TrimLeft(line, " \t"))

		if strings.HasPrefix(trimmed, "@") {
			decorators = append(decorators, trimmed)

			continue
		}

		for len(classes) > 0 && indent <= classes[len(classes)-1].indent {
			classes = classes[:len(classes)-1]
		}

		disabled := ""

		for _, d := range decorators {
			if pySkip.MatchString(d) {
				disabled = "decorated " + d
			}
		}

		decorators = nil

		if m := pyClass.FindStringSubmatch(line); m != nil {
			if disabled == "" && len(classes) > 0 {
				disabled = classes[len(classes)-1].disabled
			}

			classes = append(classes, class{name: m[2], indent: len(m[1]), disabled: disabled})
			out = append(out, found{Name: m[2], Line: lineNo, Disabled: disabled})

			continue
		}

		if m := pyDef.FindStringSubmatch(line); m != nil {
			name := m[2]

			if len(classes) > 0 {
				c := classes[len(classes)-1]
				name = c.name + "::" + name

				if disabled == "" {
					disabled = c.disabled
				}
			}

			out = append(out, found{Name: name, Line: lineNo, Disabled: disabled})
		}
	}

	return out, sc.Err()
}
