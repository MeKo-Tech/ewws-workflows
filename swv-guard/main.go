// Command swv-guard keeps the automated tests that a software validation (SWV)
// cites as evidence from disappearing.
//
// Each SWV in the quality handbook (Orgavision) that names automated tests gets
// a manifest in the repository holding them, docs/swv/SWV-NNN.yaml by default.
// The manifest lists the cited files and, inside them, the scenarios or tests
// by name. `swv-guard check` fails when a listed file or case is missing,
// renamed, emptied or disabled (skip/todo/@manual tags, .only elsewhere).
// New tests are never a problem; only the cited ones are locked.
//
// Usage:
//
//	swv-guard [check] [-root dir] [manifest-glob ...]   (default docs/swv/*.yaml)
//	swv-guard snapshot [-root dir] file ...             print manifest entries for files
package main

import (
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"sort"

	"gopkg.in/yaml.v3"
)

const footer = `
These tests are evidence in a released software validation. Restore them.
If the change is intended, it is a validation change: update the manifest in
the same pull request, name the SWV in the PR body ("SWV-impact: SWV-NNN …")
and have QM update the checklist in Orgavision.`

func main() {
	os.Exit(run(os.Args[1:], os.Stdout, os.Stderr))
}

func run(args []string, stdout, stderr io.Writer) int {
	cmd := "check"
	if len(args) > 0 && (args[0] == "check" || args[0] == "snapshot") {
		cmd, args = args[0], args[1:]
	}

	fs := flag.NewFlagSet("swv-guard "+cmd, flag.ContinueOnError)
	fs.SetOutput(stderr)
	root := fs.String("root", ".", "repository root the manifest paths are relative to")

	if err := fs.Parse(args); err != nil {
		return 2
	}

	if cmd == "snapshot" {
		if err := snapshot(stdout, *root, fs.Args()); err != nil {
			_, _ = fmt.Fprintln(stderr, "swv-guard:", err)

			return 1
		}

		return 0
	}

	return runCheck(stdout, stderr, *root, fs.Args())
}

func runCheck(stdout, stderr io.Writer, root string, globs []string) int {
	if len(globs) == 0 {
		globs = []string{"docs/swv/*.yaml"}
	}

	var files []string

	for _, g := range globs {
		matches, err := filepath.Glob(filepath.Join(root, g))
		if err != nil {
			_, _ = fmt.Fprintln(stderr, "swv-guard:", err)

			return 2
		}

		for _, m := range matches {
			rel, _ := filepath.Rel(root, m)
			files = append(files, filepath.ToSlash(rel))
		}
	}

	sort.Strings(files)

	if len(files) == 0 {
		_, _ = fmt.Fprintf(stderr, "swv-guard: no manifest matches %v under %s\n", globs, root)

		return 2
	}

	annotate := os.Getenv("GITHUB_ACTIONS") == "true"

	var (
		all     []violation
		loadErr error
		cases   int
	)

	for _, f := range files {
		m, err := loadManifest(root, f)
		if err != nil {
			loadErr = errors.Join(loadErr, err)

			continue
		}

		for _, t := range m.Tests {
			cases += max(len(t.Cases), 1)
		}

		all = append(all, check(root, m)...)
	}

	if loadErr != nil {
		_, _ = fmt.Fprintln(stderr, "swv-guard: invalid manifest:", loadErr)

		if annotate {
			_, _ = fmt.Fprintf(stdout, "::error title=swv-guard::%s\n", escapeData(loadErr.Error()))
		}

		return 1
	}

	if len(all) > 0 {
		report(stdout, all, annotate)
		_, _ = fmt.Fprintln(stdout, footer)

		return 1
	}

	_, _ = fmt.Fprintf(stdout, "swv-guard: %d manifest(s), %d cited test(s) present and enabled\n", len(files), cases)

	return 0
}

// snapshot prints manifest `tests:` entries for the given files, listing every
// running, named case currently in each file (an unnamed scenario cannot be
// cited; give it a title first). Use it to write a manifest for a new SWV, then
// delete the cases the SWV does not cite and fill in the requirements.
func snapshot(w io.Writer, root string, files []string) error {
	if len(files) == 0 {
		return errors.New("snapshot needs at least one file")
	}

	var tests []Test

	for _, f := range files {
		f = filepath.ToSlash(filepath.Clean(f))

		src, err := os.ReadFile(filepath.Join(root, f))
		if err != nil {
			return err
		}

		t := Test{Path: f}

		if _, extract := extractorFor(f); extract != nil {
			got, err := extract(src)
			if err != nil {
				return fmt.Errorf("%s: %w", f, err)
			}

			seen := map[string]bool{}

			for _, c := range got {
				if c.Name == "" || seen[c.Name] || c.Disabled != "" {
					continue
				}

				seen[c.Name] = true
				t.Cases = append(t.Cases, Case{Name: c.Name})
			}
		}

		tests = append(tests, t)
	}

	enc := yaml.NewEncoder(w)
	enc.SetIndent(2)

	if err := enc.Encode(map[string][]Test{"tests": tests}); err != nil {
		return err
	}

	return enc.Close()
}
