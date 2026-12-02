package main

import (
	"reflect"
	"testing"
)

func names(t *testing.T, fs []found) map[string]string {
	t.Helper()

	out := map[string]string{}

	for _, f := range fs {
		state := "ok"
		if f.Disabled != "" {
			state = "disabled"
		} else if f.Empty {
			state = "empty"
		}

		out[f.Name] = state
	}

	return out
}

func TestExtractGherkin(t *testing.T) {
	src := `# language: de
@feature
Funktionalität: Hüllrohr erstellen

  Grundlage:
    Angenommen ich habe die Rolle "container:manage"

  Szenario: Hüllrohr mit gueltiger Größe erstellen
    Wenn ich ein Hüllrohr HR00001 anlege
    Dann erhalte ich keinen Fehler

  @manual
  Szenario: Am Gerät prüfen
    Wenn ich schaue
    Dann sehe ich es

  Szenariogrundriss: Ungültige Größe <Größe>
    Wenn ich ein Hüllrohr mit <Größe> anlege
    Dann erhalte ich den Fehler "invalid-size"

    Beispiele:
      | Größe |
      | 0cm   |

  Szenariogrundriss: Ohne Beispielzeilen <x>
    Wenn ich <x> tue

    Beispiele:
      | x |

  Szenariogrundriss: Ganz ohne Beispiele <x>
    Wenn ich <x> tue

  Szenariogrundriss: Nur abgeschaltete Beispiele <x>
    Wenn ich <x> tue

    @skip
    Beispiele:
      | x |
      | a |

  Szenariogrundriss: Teilweise abgeschaltet <x>
    Wenn ich <x> tue

    @skip
    Beispiele:
      | x |
      | a |

    Beispiele:
      | x |
      | b |

  Szenario: Leer

  @wip
  Regel: Neue Regel
    Szenario: In Arbeit
      Wenn etwas
`

	got, err := extractGherkin([]byte(src))
	if err != nil {
		t.Fatal(err)
	}

	want := map[string]string{
		"Hüllrohr mit gueltiger Größe erstellen": "ok",
		"Am Gerät prüfen":                        "disabled",
		"Ungültige Größe <Größe>":                "ok",
		"Ohne Beispielzeilen <x>":                "empty",
		"Ganz ohne Beispiele <x>":                "empty",
		"Nur abgeschaltete Beispiele <x>":        "disabled",
		"Teilweise abgeschaltet <x>":             "ok",
		"Leer":                                   "empty",
		"In Arbeit":                              "disabled",
	}

	if g := names(t, got); !reflect.DeepEqual(g, want) {
		t.Errorf("got %v\nwant %v", g, want)
	}
}

func TestExtractGherkinSyntaxError(t *testing.T) {
	if _, err := extractGherkin([]byte("Funktionalität: x\n  Szenario: a\n    Wenn\n  | broken")); err == nil {
		t.Error("want a parse error")
	}
}

func TestExtractGo(t *testing.T) {
	src := `package x

import "testing"

func TestMain(m *testing.M) {}
func Testing(t *testing.T) {}
func helper(t *testing.T) {}

func TestCreate(t *testing.T) {
	t.Parallel()
}

func TestSkipped(t *testing.T) {
	t.Skip("flaky")
}

func TestEmpty(t *testing.T) {}

func TestShortGuard(t *testing.T) {
	if testing.Short() {
		t.Skip("integration")
	}
	t.Log()
}

func TestSkippedLater(t *testing.T) {
	if testing.Short() {
		t.Skip("integration")
	}
	t.Skipf("flaky %d", 1)
}

type Suite struct{}

func (s *Suite) TestBooking() {
	s.Run("x", func() {})
}

func TestÜmlaut(t *testing.T) { t.Log() }
`

	got, err := extractGo([]byte(src))
	if err != nil {
		t.Fatal(err)
	}

	want := map[string]string{
		"TestCreate":        "ok",
		"TestSkipped":       "disabled",
		"TestEmpty":         "empty",
		"TestShortGuard":    "ok",
		"TestSkippedLater":  "disabled",
		"Suite.TestBooking": "ok",
		"TestÜmlaut":        "ok",
	}

	if g := names(t, got); !reflect.DeepEqual(g, want) {
		t.Errorf("got %v\nwant %v", g, want)
	}
}

func TestExtractPython(t *testing.T) {
	src := `import pytest

def helper():
    pass

def test_valid_inputs():
    assert True

@pytest.mark.skip(reason="hardware")
def test_on_device():
    pass

@pytest.mark.skipif(sys.platform == "win32", reason="posix")
def test_posix_only():
    pass

class TestPathUtils:
    def test_join(self):
        pass

    @pytest.mark.xfail
    def test_broken(self):
        pass

@pytest.mark.skip
class TestLater:
    def test_inner(self):
        pass

async def test_async():
    pass
`

	got, err := extractPython([]byte(src))
	if err != nil {
		t.Fatal(err)
	}

	want := map[string]string{
		"test_valid_inputs":          "ok",
		"test_on_device":             "disabled",
		"test_posix_only":            "ok",
		"TestPathUtils":              "ok",
		"TestPathUtils::test_join":   "ok",
		"TestPathUtils::test_broken": "disabled",
		"TestLater":                  "disabled",
		"TestLater::test_inner":      "disabled",
		"test_async":                 "ok",
	}

	if g := names(t, got); !reflect.DeepEqual(g, want) {
		t.Errorf("got %v\nwant %v", g, want)
	}
}

func TestExtractJS(t *testing.T) {
	src := "import { describe, it, expect } from 'vitest'\n" +
		"// it('commented out', () => {})\n" +
		"/* test('block comment', () => {}) */\n" +
		"describe('isWekEligibleForCustomer', () => {\n" +
		"  it(\"offers MeKo's own stock\", () => { expect(f('(')).toBe(')') })\n" +
		"  it.skip('skipped one', () => {})\n" +
		"  test.todo('later')\n" +
		"  it.each([[1, 2], [3, 4]])('adds %i', (a, b) => {})\n" +
		"  it.each`\n    a | b\n  `('table $a', () => {})\n" +
		"  it('detaches by the link\\'s id', async () => {})\n" +
		"  const s = `it('in a template', () => {})`\n" +
		"})\n" +
		"describe.skip('disabled group', () => {\n" +
		"  it('inside skipped', () => {})\n" +
		"})\n" +
		"xit('x-prefixed', () => {})\n" +
		"obj.it('not a test call', () => {})\n" +
		"describe('empty group', () => {})\n"

	got, err := extractJS([]byte(src))
	if err != nil {
		t.Fatal(err)
	}

	want := map[string]string{
		"isWekEligibleForCustomer":  "ok",
		"offers MeKo's own stock":   "ok",
		"skipped one":               "disabled",
		"later":                     "disabled",
		"adds %i":                   "ok",
		"table $a":                  "ok",
		"detaches by the link's id": "ok",
		"disabled group":            "disabled",
		"inside skipped":            "disabled",
		"x-prefixed":                "disabled",
		"empty group":               "empty",
	}

	if g := names(t, got); !reflect.DeepEqual(g, want) {
		t.Errorf("got %v\nwant %v", g, want)
	}
}

func TestExtractJSOnly(t *testing.T) {
	src := `describe('a', () => {
  it.only('focused', () => {})
  it('sibling', () => {})
})
describe.only('b', () => {
  it('inside focused group', () => {})
})
test('outside', () => {})
`

	got, err := extractJS([]byte(src))
	if err != nil {
		t.Fatal(err)
	}

	want := map[string]string{
		"a":                    "disabled",
		"focused":              "ok",
		"sibling":              "disabled",
		"b":                    "ok",
		"inside focused group": "ok",
		"outside":              "disabled",
	}

	if g := names(t, got); !reflect.DeepEqual(g, want) {
		t.Errorf("got %v\nwant %v", g, want)
	}
}

func TestExtractorFor(t *testing.T) {
	cases := map[string]string{
		"features/a.feature":   "gherkin",
		"pkg/a_test.go":        "go",
		"pkg/a.go":             "",
		"tests/test_units.py":  "pytest",
		"tests/units_test.py":  "pytest",
		"tests/conftest.py":    "",
		"src/a.test.ts":        "jest/vitest",
		"src/a.modes.test.tsx": "jest/vitest",
		"e2e/login.spec.ts":    "jest/vitest",
		"src/helper.ts":        "",
		"docs/protocol.pdf":    "",
	}

	for file, want := range cases {
		if got, _ := extractorFor(file); got != want {
			t.Errorf("%s: got %q, want %q", file, got, want)
		}
	}
}
