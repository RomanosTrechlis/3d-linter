package vocab

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func write(t *testing.T, path, body string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
}

// F3: a Contextive glossary loads as is; our avoid/reason layer on its terms.
func TestContextiveGlossary(t *testing.T) {
	root := t.TempDir()
	write(t, filepath.Join(root, "shipping", "shipping.glossary.yml"), `
imports:
  - "../payments/payments.glossary.yml"
contexts:
  - name: Shipping
    domainVisionStatement: To manage the shipping of orders to customers.
    meta:
      "Owner:": Team A
    paths: ["**/shipping/**"]
    terms:
      - name: Cargo
        definition: Goods carried by a ship.
        examples: [The cargo was loaded.]
        aliases: [freight]
        meta: {status: Approved}
        avoid: [load]
        reason: Load is a verb here.
      - name: Order
`)
	gs, err := Discover(root)
	if err != nil {
		t.Fatal(err)
	}
	if len(gs) != 1 || gs[0].Dir != "shipping" {
		t.Fatalf("want one glossary in shipping/, got %+v", gs)
	}
	g := gs[0]
	if len(g.Terms) != 2 || g.Terms[0].Use != "Cargo" || g.Terms[0].Avoid[0] != "load" ||
		g.Terms[0].Reason == "" || g.Terms[0].Definition == "" || g.Terms[1].Use != "Order" {
		t.Errorf("terms: %+v", g.Terms)
	}
	w := strings.Join(g.Warnings, "\n")
	for _, want := range []string{"imports are not followed", `context "Shipping": paths are ignored`} {
		if !strings.Contains(w, want) {
			t.Errorf("warnings miss %q:\n%s", want, w)
		}
	}
}

func TestContextiveProblems(t *testing.T) {
	dir := t.TempDir()
	for _, c := range []struct{ body, want string }{
		{"contexts:\n  - terms:\n      - name: Cargo\n        avoids: [load]\n", "field avoids not found"},
		{"contexts:\n  - terms:\n      - definition: x\n        avoid: [load]\n", "missing `use` (`name`"},
	} {
		p := filepath.Join(dir, "x.glossary.yml")
		write(t, p, c.body)
		if _, err := Load(p, ""); err == nil || !strings.Contains(err.Error(), c.want) {
			t.Errorf("%q: want error %q, got %v", c.body, c.want, err)
		}
	}
	p := filepath.Join(dir, "x.glossary.yml")
	write(t, p, "contexts:\n  - terms:\n      - name: Cargo\n        aliases: [freight]\n")
	g, err := Load(p, "")
	if err != nil || len(g.Warnings) != 1 || !strings.Contains(g.Warnings[0], "flags nothing") {
		t.Errorf("want a no-avoid warning, got %v %v", g, err)
	}
	if len(g.Terms[0].Avoid) != 0 {
		t.Error("aliases must not become avoid words")
	}
}

func TestTwoGlossariesInOneFolder(t *testing.T) {
	root := t.TempDir()
	write(t, filepath.Join(root, ".glossary.yml"), "terms:\n  - use: a\n")
	write(t, filepath.Join(root, "sub", "x.glossary.yml"), "terms:\n  - use: a\n")
	write(t, filepath.Join(root, "y.glossary.yaml"), "terms:\n  - use: a\n")
	if _, err := Discover(root); err == nil || !strings.Contains(err.Error(), "two glossaries in one folder") {
		t.Errorf("want a two-glossaries error, got %v", err)
	}
}
