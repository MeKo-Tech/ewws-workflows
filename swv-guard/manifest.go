package main

import (
	"bytes"
	"errors"
	"fmt"
	"os"
	"path"
	"strings"

	"gopkg.in/yaml.v3"
)

// Manifest lists the automated tests one software validation (SWV) cites as
// evidence. It lives in the repository that holds the tests, one file per SWV.
type Manifest struct {
	SWV              string `yaml:"swv"`
	Title            string `yaml:"title"`
	Orgavision       string `yaml:"orgavision"`
	ChecklistChanged string `yaml:"checklist_changed,omitempty"`
	Tests            []Test `yaml:"tests"`

	file string // manifest path, relative to the repository root
}

// Test is one cited file and the cases inside it that the SWV relies on.
// Without cases only the file itself is locked.
type Test struct {
	Path  string `yaml:"path"`
	Cases []Case `yaml:"cases,omitempty"`
}

// Case is one scenario or test, by name, and the checklist row it backs.
type Case struct {
	Name        string `yaml:"name"`
	Requirement string `yaml:"requirement,omitempty"`
}

func loadManifest(root, file string) (*Manifest, error) {
	data, err := os.ReadFile(path.Join(root, file))
	if err != nil {
		return nil, err
	}

	dec := yaml.NewDecoder(bytes.NewReader(data))
	dec.KnownFields(true)

	m := &Manifest{file: file}
	if err := dec.Decode(m); err != nil {
		return nil, fmt.Errorf("%s: %w", file, err)
	}

	if err := m.validate(); err != nil {
		return nil, fmt.Errorf("%s: %w", file, err)
	}

	return m, nil
}

func (m *Manifest) validate() error {
	var errs []error

	if strings.TrimSpace(m.SWV) == "" {
		errs = append(errs, errors.New("swv is required"))
	}

	if strings.TrimSpace(m.Orgavision) == "" {
		errs = append(errs, errors.New("orgavision is required"))
	}

	if len(m.Tests) == 0 {
		errs = append(errs, errors.New("tests must list at least one file"))
	}

	seen := map[string]bool{}

	for i, t := range m.Tests {
		clean := path.Clean(t.Path)

		switch {
		case t.Path == "":
			errs = append(errs, fmt.Errorf("tests[%d]: path is required", i))
		case clean != t.Path || path.IsAbs(t.Path) || strings.HasPrefix(clean, ".."):
			errs = append(errs, fmt.Errorf("tests[%d]: path %q must be clean and relative to the repository root", i, t.Path))
		case seen[t.Path]:
			errs = append(errs, fmt.Errorf("tests[%d]: path %q is listed twice", i, t.Path))
		}

		seen[t.Path] = true

		names := map[string]bool{}

		for j, c := range t.Cases {
			if strings.TrimSpace(c.Name) == "" {
				errs = append(errs, fmt.Errorf("tests[%d].cases[%d]: name is required", i, j))
			}

			if names[c.Name] {
				errs = append(errs, fmt.Errorf("tests[%d].cases[%d]: %q is listed twice", i, j, c.Name))
			}

			names[c.Name] = true
		}
	}

	return errors.Join(errs...)
}
