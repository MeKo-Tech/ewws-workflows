package main

import (
	"fmt"
	"path"
	"strings"
)

// found is one test case discovered in a source file.
type found struct {
	Name     string
	Line     int
	Disabled string // why the case does not run; empty when it runs
	Empty    bool   // the case has no body worth running (a scenario without steps)
}

// extractor reads the test cases of one kind of source file.
type extractor func(src []byte) ([]found, error)

// extractorFor picks the extractor by file name. It returns nil for files whose
// cases cannot be read; those can be locked as a whole only.
func extractorFor(file string) (string, extractor) {
	base := path.Base(file)

	switch {
	case strings.HasSuffix(base, ".feature"):
		return "gherkin", extractGherkin
	case strings.HasSuffix(base, "_test.go"):
		return "go", extractGo
	case strings.HasSuffix(base, ".py") && (strings.HasPrefix(base, "test_") || strings.HasSuffix(base, "_test.py")):
		return "pytest", extractPython
	case isJSTest(base):
		return "jest/vitest", extractJS
	}

	return "", nil
}

func isJSTest(base string) bool {
	for _, ext := range []string{".ts", ".tsx", ".js", ".jsx", ".mts", ".mjs"} {
		stem, ok := strings.CutSuffix(base, ext)
		if ok && (strings.HasSuffix(stem, ".test") || strings.HasSuffix(stem, ".spec")) {
			return true
		}
	}

	return false
}

// disabledTag reports the first tag that keeps a scenario from being treated
// as evidence.
func disabledTag(tags []string) string {
	for _, t := range tags {
		switch strings.ToLower(t) {
		case "@skip", "@wip", "@manual", "@ignore", "@pending", "@disabled", "@todo":
			return fmt.Sprintf("tagged %s", t)
		}
	}

	return ""
}
