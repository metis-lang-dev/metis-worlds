package semworld

import (
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// The semantic world's Go stays neutral (nina-split step 8, 2026-12-22; the user: "metis-worlds: We need to get our
// stuff out of there"): Nina's home, building maps and replay tool are nina-ai-dev/nina-home's. No package of this
// module, nor its tests, imports Nina's repositories, and no home/ or place/ comes back here.
var nina = []string{"github.com/nina-ai-dev/"}

type golist struct {
	ImportPath                         string
	Imports, TestImports, XTestImports []string
}

// ninaImports: what P and its tests import of Nina's repositories.
func ninaImports(p golist) []string {
	var out []string
	for _, l := range [][]string{p.Imports, p.TestImports, p.XTestImports} {
		for _, i := range l {
			for _, n := range nina {
				if strings.HasPrefix(i, n) {
					out = append(out, i)
				}
			}
		}
	}
	return out
}

// CONTROL: a package importing nina-home is caught, and a home/ planted in a module tree is found.
func TestTheSemanticWorldImportsNothingOfNina(t *testing.T) {
	cmd := exec.Command("go", "list", "-json", "./...")
	cmd.Dir = ".."
	out, err := cmd.Output()
	if err != nil {
		t.Fatalf("go list: %v", err)
	}
	d := json.NewDecoder(strings.NewReader(string(out)))
	n := 0
	for d.More() {
		var p golist
		if err := d.Decode(&p); err != nil {
			t.Fatal(err)
		}
		n++
		if b := ninaImports(p); len(b) > 0 {
			t.Errorf("%s imports Nina's %v: the semantic world is neutral (nina-home imports it, never the other way)", p.ImportPath, b)
		}
	}
	if n == 0 {
		t.Fatal("go list found no package")
	}
	for _, dir := range nested("..") {
		t.Errorf("libs/semantic-world/go/%s: Nina's home and building maps live in nina-ai-dev/nina-home", dir)
	}
	if b := ninaImports(golist{Imports: []string{"github.com/nina-ai-dev/nina-home/home"}}); len(b) != 1 {
		t.Errorf("CONTROL: an import of nina-home is not caught: %v", b)
	}
	tree := t.TempDir()
	if err := os.MkdirAll(filepath.Join(tree, "home"), 0o755); err != nil {
		t.Fatal(err)
	}
	if got := nested(tree); len(got) != 1 {
		t.Errorf("CONTROL: a planted home/ is not found: %v", got)
	}
}

// nested: the directories under ROOT named as Nina's (home, place).
func nested(root string) []string {
	var out []string
	for _, d := range []string{"home", "place"} {
		if st, err := os.Stat(filepath.Join(root, d)); err == nil && st.IsDir() {
			out = append(out, d)
		}
	}
	return out
}
