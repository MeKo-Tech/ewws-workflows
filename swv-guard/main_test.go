package main

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

const featureSrc = `# language: de
Funktionalität: Hüllrohr erstellen
  Szenario: Hüllrohr mit gueltiger Größe erstellen
    Wenn ich ein Hüllrohr anlege
    Dann erhalte ich keinen Fehler

  Szenario: Hüllrohr mit ungueltiger Größe erstellen
    Wenn ich ein Hüllrohr mit Länge 0 anlege
    Dann erhalte ich den Fehler "invalid-size"
`

const manifestSrc = `swv: SWV-039
title: MeKoRP Lagerverwaltung
orgavision: https://meko.orgavision.net/lesen/#!documentation;id=x
checklist_changed: "2026-01-08"
tests:
  - path: features/huellrohr_erstellen.feature
    cases:
      - name: Hüllrohr mit gueltiger Größe erstellen
        requirement: "2.1 Hüllrohre können mit gültigen Dimensionen erstellt werden."
      - name: Hüllrohr mit ungueltiger Größe erstellen
        requirement: "2.1 Hüllrohre mit ungültigen Dimensionen werden abgelehnt."
  - path: docs/protocol.txt
`

func writeRepo(t *testing.T, files map[string]string) string {
	t.Helper()

	root := t.TempDir()

	for name, content := range files {
		p := filepath.Join(root, name)
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}

		if err := os.WriteFile(p, []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
	}

	return root
}

func baseRepo() map[string]string {
	return map[string]string{
		"docs/swv/SWV-039.yaml":                manifestSrc,
		"features/huellrohr_erstellen.feature": featureSrc,
		"docs/protocol.txt":                    "signed",
	}
}

func runIn(t *testing.T, root string, args ...string) (int, string) {
	t.Helper()
	t.Setenv("GITHUB_ACTIONS", "")

	var out, errOut bytes.Buffer

	code := run(append(args, "-root", root), &out, &errOut)

	return code, out.String() + errOut.String()
}

func TestCheck(t *testing.T) {
	tests := []struct {
		name   string
		change func(map[string]string)
		code   int
		want   []string
	}{
		{
			name:   "all present",
			change: func(map[string]string) {},
			code:   0,
			want:   []string{"1 manifest(s), 3 cited test(s) present and enabled"},
		},
		{
			name: "scenario renamed",
			change: func(f map[string]string) {
				f["features/huellrohr_erstellen.feature"] = strings.Replace(featureSrc,
					"mit gueltiger Größe", "mit gültiger Größe", 1)
			},
			code: 1,
			want: []string{
				`gherkin case "Hüllrohr mit gueltiger Größe erstellen" is missing`,
				`closest existing name: "Hüllrohr mit gültiger Größe erstellen"`,
				"evidence for checklist row: 2.1 Hüllrohre können mit gültigen Dimensionen",
				"SWV-impact",
			},
		},
		{
			name: "scenario tagged manual",
			change: func(f map[string]string) {
				f["features/huellrohr_erstellen.feature"] = strings.Replace(featureSrc,
					"  Szenario: Hüllrohr mit ungueltiger", "  @manual\n  Szenario: Hüllrohr mit ungueltiger", 1)
			},
			code: 1,
			want: []string{`does not run: tagged @manual`, "huellrohr_erstellen.feature:8"},
		},
		{
			name:   "file deleted",
			change: func(f map[string]string) { delete(f, "features/huellrohr_erstellen.feature") },
			code:   1,
			want:   []string{"features/huellrohr_erstellen.feature: file is missing"},
		},
		{
			name:   "locked file emptied",
			change: func(f map[string]string) { f["docs/protocol.txt"] = "  \n" },
			code:   1,
			want:   []string{"docs/protocol.txt: file is empty"},
		},
		{
			name: "unknown manifest field",
			change: func(f map[string]string) {
				f["docs/swv/SWV-039.yaml"] = strings.Replace(manifestSrc, "title:", "titel:", 1)
			},
			code: 1,
			want: []string{"invalid manifest", "field titel not found"},
		},
		{
			name: "path escaping the repository",
			change: func(f map[string]string) {
				f["docs/swv/SWV-039.yaml"] = strings.Replace(manifestSrc, "docs/protocol.txt", "../secret", 1)
			},
			code: 1,
			want: []string{`path "../secret" must be clean and relative`},
		},
		{
			name: "cases on an unreadable file type",
			change: func(f map[string]string) {
				f["docs/swv/SWV-039.yaml"] = manifestSrc + "    cases:\n      - name: x\n"
			},
			code: 1,
			want: []string{"cases cannot be read from this file type"},
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			files := baseRepo()
			tc.change(files)

			code, out := runIn(t, writeRepo(t, files))
			if code != tc.code {
				t.Errorf("exit code %d, want %d\n%s", code, tc.code, out)
			}

			for _, w := range tc.want {
				if !strings.Contains(out, w) {
					t.Errorf("output lacks %q:\n%s", w, out)
				}
			}
		})
	}
}

func TestCheckNoManifest(t *testing.T) {
	code, out := runIn(t, writeRepo(t, map[string]string{"README.md": "x"}))
	if code != 2 || !strings.Contains(out, "no manifest matches") {
		t.Errorf("code %d, out %s", code, out)
	}
}

func TestCheckAnnotations(t *testing.T) {
	files := baseRepo()
	delete(files, "features/huellrohr_erstellen.feature")

	root := writeRepo(t, files)
	t.Setenv("GITHUB_ACTIONS", "true")

	var out bytes.Buffer
	if code := run([]string{"check", "-root", root}, &out, &out); code != 1 {
		t.Fatalf("code %d", code)
	}

	if !strings.Contains(out.String(), "::error file=docs/swv/SWV-039.yaml,title=SWV-039 validation evidence::file is missing") {
		t.Errorf("no annotation on the manifest:\n%s", out.String())
	}
}

func TestSnapshot(t *testing.T) {
	root := writeRepo(t, baseRepo())

	if code, _ := runIn(t, root, "snapshot"); code != 1 {
		t.Errorf("snapshot without files: code %d", code)
	}

	var buf bytes.Buffer
	if code := run([]string{"snapshot", "-root", root, "features/huellrohr_erstellen.feature", "docs/protocol.txt"}, &buf, &buf); code != 0 {
		t.Fatalf("code %d: %s", code, buf.String())
	}

	want := `tests:
  - path: features/huellrohr_erstellen.feature
    cases:
      - name: Hüllrohr mit gueltiger Größe erstellen
      - name: Hüllrohr mit ungueltiger Größe erstellen
  - path: docs/protocol.txt
`
	if buf.String() != want {
		t.Errorf("got\n%s\nwant\n%s", buf.String(), want)
	}
}

func TestSnapshotSkipsUnnamedScenarios(t *testing.T) {
	root := writeRepo(t, map[string]string{"a.feature": "# language: de\nFunktionalität: a\n  Szenario:\n    Wenn x\n  Szenario: benannt\n    Wenn y\n"})

	var buf bytes.Buffer
	if code := run([]string{"snapshot", "-root", root, "a.feature"}, &buf, &buf); code != 0 {
		t.Fatalf("code %d: %s", code, buf.String())
	}

	if strings.Contains(buf.String(), `name: ""`) || !strings.Contains(buf.String(), "name: benannt") {
		t.Errorf("unexpected snapshot:\n%s", buf.String())
	}
}
