package ui

import (
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"gobees/params"
	"gobees/sys"
)

func TestSpeciesList(t *testing.T) {
	g := &Game{speciesNames: []string{"B_terrestris", "B_pascuorum", "Psithyrus"}}
	g.file.BeeSpeciesInitialQueensListAsString = "B_terrestris 500"

	g.setSpeciesCount("Psithyrus", 100)
	g.setSpeciesCount("B_pascuorum", 20)
	want := "B_terrestris 500 B_pascuorum 20 Psithyrus 100" // order of the species file
	if got := g.file.BeeSpeciesInitialQueensListAsString; got != want {
		t.Fatalf("list = %q, want %q", got, want)
	}
	g.setSpeciesCount("B_terrestris", 0) // 0 removes the species
	want = "B_pascuorum 20 Psithyrus 100"
	if got := g.file.BeeSpeciesInitialQueensListAsString; got != want {
		t.Fatalf("list = %q, want %q", got, want)
	}

	// The model reads the list the panel writes [QINI].
	queens, species, err := sys.QueensInitialProc(g.file.BeeSpeciesInitialQueensListAsString)
	if err != nil || len(queens) != 2 || len(species) != 2 {
		t.Fatalf("QueensInitialProc: %v, %v, %v", queens, species, err)
	}
}

func TestStepNumber(t *testing.T) {
	for _, c := range []struct{ v, dir, want float64 }{
		{0, 1, 1},
		{1, 1, 2},
		{25, 1, 26},
		{500, 1, 510},
		{500, -1, 490},
		{-0.005, 1, -0.0049}, // Lambda_detectProb
		{0.15, 1, 0.16},
	} {
		if got := stepNumber(c.v, c.dir); got != c.want {
			t.Errorf("stepNumber(%v, %v) = %v, want %v", c.v, c.dir, got, c.want)
		}
	}
}

func TestChangedParams(t *testing.T) {
	// Started without a seed: the UI drew one, which is no change.
	g := &Game{seedRandom: true}
	g.cfg.Seed = 123
	g.defaults.N_Badgers = 0
	g.file = g.defaults
	if n := g.changedParams(); n != 0 {
		t.Fatalf("changed = %d, want 0", n)
	}
	g.file.N_Badgers = 2
	g.file.Weather = "Constant 9 hrs"
	g.cfg.Seed, g.seedRandom = 7, false // the user sets a seed
	if n := g.changedParams(); n != 3 {
		t.Fatalf("changed = %d, want 3", n)
	}
	g.restoreSeed()
	if !g.seedRandom || g.changedParams() != 2 {
		t.Fatalf("after restoreSeed: drawn %v, changed %d, want true, 2", g.seedRandom, g.changedParams())
	}

	// Started with -seed 5: another seed is a change, the same is none.
	g = &Game{startSeed: 5}
	g.cfg.Seed = 5
	if g.seedChanged() {
		t.Error("seed 5 = start seed 5 counts as change")
	}
	g.cfg.Seed = 6
	if !g.seedChanged() {
		t.Error("seed 6 != start seed 5 counts as no change")
	}
}

// TestParamDocs checks that paramdocs_gen.go matches params.ParameterFile: run go generate if it fails.
func TestParamDocs(t *testing.T) {
	typ := reflect.TypeOf(params.ParameterFile{})
	for _, d := range paramDocs {
		f, ok := typ.FieldByName(d.Field)
		if !ok {
			t.Errorf("%s is not a field of params.ParameterFile", d.Field)
			continue
		}
		if tag := f.Tag.Get("netlogo"); tag != d.NetLogo {
			t.Errorf("%s: NetLogo name %q, want %q", d.Field, d.NetLogo, tag)
		}
		if _, ok := paramChoices[d.Field]; ok && f.Type.Kind() != reflect.String {
			t.Errorf("%s has choices but is no string", d.Field)
		}
	}
	if len(paramDocs) != 27 {
		t.Errorf("%d model parameters, want 27", len(paramDocs))
	}
}

func TestScenarios(t *testing.T) {
	for i, sc := range scenarios {
		g := &Game{cfg: Config{Dir: "../../../gobees/netlogo"}, seedRandom: true}
		if err := g.setScenario(i); err != nil {
			t.Fatalf("%s: %v", sc.Name, err)
		}
		if _, err := os.Stat(filepath.Join(g.cfg.Dir, sc.Map)); err != nil {
			t.Errorf("%s: %v", sc.Name, err)
		}
		foodsources := strings.TrimSuffix(sc.Map, ".png") + "_Foodsources.txt" // [PAR-05]
		if _, err := os.Stat(filepath.Join(g.cfg.Dir, foodsources)); err != nil {
			t.Errorf("%s: %v", sc.Name, err)
		}
		if n := g.changedParams(); n != 0 {
			t.Errorf("%s: %d changed after selecting it, want 0", sc.Name, n)
		}
	}
	if _, err := scenarioIndex("nowhere"); err == nil {
		t.Error("unknown scenario accepted")
	}
}

func TestImport(t *testing.T) {
	g := &Game{cfg: Config{Dir: "../../../gobees/netlogo"}, seedRandom: true}
	if err := g.setScenario(0); err != nil {
		t.Fatal(err)
	}
	// Example_Farm_Parameters.csv differs from the scenario's file only in N_Badgers (4 instead of 0).
	f, err := os.Open(filepath.Join(g.cfg.Dir, "Example_Farm_Parameters.csv"))
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	if err := g.importParameterFile("Example_Farm_Parameters.csv", f); err != nil {
		t.Fatal(err)
	}
	if g.file.N_Badgers != 4 || g.changedParams() != 1 || g.imported != "Example_Farm_Parameters.csv" {
		t.Errorf("after import: N_Badgers %v, %d changed, imported %q", g.file.N_Badgers, g.changedParams(), g.imported)
	}
	if err := g.importParameterFile("bad.csv", strings.NewReader("only a header")); err == nil {
		t.Error("a file without values was imported")
	}
	if g.file.N_Badgers != 4 {
		t.Error("a failed import changed the values")
	}
}
