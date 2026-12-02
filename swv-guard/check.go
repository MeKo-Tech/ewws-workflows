package main

import (
	"fmt"
	"io"
	"os"
	"path"
	"strings"
)

// violation is one way the repository no longer carries the evidence a
// manifest lists.
type violation struct {
	manifest *Manifest
	path     string // the cited test file
	line     int    // line in the test file, when known
	caseName string
	reqs     string
	msg      string
}

// check verifies every test listed in m against the tree under root.
func check(root string, m *Manifest) []violation {
	var out []violation

	for _, t := range m.Tests {
		out = append(out, checkTest(root, m, t)...)
	}

	return out
}

func checkTest(root string, m *Manifest, t Test) []violation {
	v := func(c Case, line int, format string, args ...any) violation {
		return violation{
			manifest: m, path: t.Path, line: line, caseName: c.Name, reqs: c.Requirement,
			msg: fmt.Sprintf(format, args...),
		}
	}

	full := path.Join(root, t.Path)

	info, err := os.Stat(full)
	if err != nil {
		return []violation{v(Case{}, 0, "file is missing")}
	}

	if info.IsDir() {
		if len(t.Cases) > 0 {
			return []violation{v(Case{}, 0, "is a directory; list the cases under each file instead")}
		}

		entries, err := os.ReadDir(full)
		if err != nil || len(entries) == 0 {
			return []violation{v(Case{}, 0, "directory is empty")}
		}

		return nil
	}

	src, err := os.ReadFile(full)
	if err != nil {
		return []violation{v(Case{}, 0, "cannot be read: %v", err)}
	}

	if len(strings.TrimSpace(string(src))) == 0 {
		return []violation{v(Case{}, 0, "file is empty")}
	}

	if len(t.Cases) == 0 {
		return nil
	}

	kind, extract := extractorFor(t.Path)
	if extract == nil {
		return []violation{v(Case{}, 0, "lists cases, but cases cannot be read from this file type; lock the file without cases")}
	}

	got, err := extract(src)
	if err != nil {
		return []violation{v(Case{}, 0, "cannot be parsed as %s: %v", kind, err)}
	}

	byName := map[string][]found{}
	for _, f := range got {
		byName[f.Name] = append(byName[f.Name], f)
	}

	var out []violation

	for _, c := range t.Cases {
		matches := byName[c.Name]
		if len(matches) == 0 {
			msg := fmt.Sprintf("%s case %q is missing (deleted or renamed)", kind, c.Name)
			if near := nearest(c.Name, got); near != "" {
				msg += fmt.Sprintf("; closest existing name: %q", near)
			}

			out = append(out, v(c, 0, "%s", msg))

			continue
		}

		if live := firstLive(matches); live == nil {
			out = append(out, v(c, matches[0].Line, "%s case %q does not run: %s", kind, c.Name, firstReason(matches)))
		}
	}

	return out
}

func firstLive(fs []found) *found {
	for i := range fs {
		if fs[i].Disabled == "" && !fs[i].Empty {
			return &fs[i]
		}
	}

	return nil
}

func firstReason(fs []found) string {
	for _, f := range fs {
		if f.Disabled != "" {
			return f.Disabled
		}
	}

	return "it has no steps, body or example rows"
}

// nearest suggests the existing name closest to want, to make renames obvious.
func nearest(want string, got []found) string {
	best, bestDist := "", len(want)/2+1

	for _, f := range got {
		if d := levenshtein(strings.ToLower(want), strings.ToLower(f.Name)); d < bestDist {
			best, bestDist = f.Name, d
		}
	}

	return best
}

func levenshtein(a, b string) int {
	ra, rb := []rune(a), []rune(b)
	prev := make([]int, len(rb)+1)
	cur := make([]int, len(rb)+1)

	for j := range prev {
		prev[j] = j
	}

	for i := 1; i <= len(ra); i++ {
		cur[0] = i

		for j := 1; j <= len(rb); j++ {
			cost := 1
			if ra[i-1] == rb[j-1] {
				cost = 0
			}

			cur[j] = min(prev[j]+1, cur[j-1]+1, prev[j-1]+cost)
		}

		prev, cur = cur, prev
	}

	return prev[len(rb)]
}

// report writes the violations for people (and, on GitHub Actions, as error
// annotations on the cited file).
func report(w io.Writer, vs []violation, annotate bool) {
	for _, x := range vs {
		where := x.path
		if x.line > 0 {
			where = fmt.Sprintf("%s:%d", x.path, x.line)
		}

		_, _ = fmt.Fprintf(w, "%s %s (%s): %s: %s\n", x.manifest.SWV, x.manifest.Title, x.manifest.file, where, x.msg)

		if x.reqs != "" {
			_, _ = fmt.Fprintf(w, "    evidence for checklist row: %s\n", x.reqs)
		}

		if annotate {
			file := x.path
			if x.msg == "file is missing" {
				file = x.manifest.file
			}

			props := "file=" + escapeProp(file)
			if x.line > 0 {
				props += fmt.Sprintf(",line=%d", x.line)
			}

			props += ",title=" + escapeProp(x.manifest.SWV+" validation evidence")

			body := x.msg
			if x.reqs != "" {
				body += " — evidence for: " + x.reqs
			}

			body += " — " + x.manifest.Orgavision
			_, _ = fmt.Fprintf(w, "::error %s::%s\n", props, escapeData(body))
		}
	}
}

func escapeData(s string) string {
	return strings.NewReplacer("%", "%25", "\r", "%0D", "\n", "%0A").Replace(s)
}

func escapeProp(s string) string {
	return strings.NewReplacer("%", "%25", "\r", "%0D", "\n", "%0A", ":", "%3A", ",", "%2C").Replace(s)
}
