package ui

import (
	"path/filepath"
	"reflect"
	"testing"

	"gobees/model"
	"gobees/params"

	"github.com/mlange-42/ark/ecs"
)

// patchLayout returns position and size of every flower patch after setup.
func patchLayout(t *testing.T, seed float64, queens string) []flowerPatch {
	t.Helper()
	dir := "../../../gobees/netlogo"
	p := params.Default()
	p.WorkingDirectory.Path = dir
	p.Interface.RAND_SEED = seed
	f, err := params.ReadParameterFile(filepath.Join(dir, scenarios[0].ParameterFile))
	if err != nil {
		t.Fatal(err)
	}
	f.BeeSpeciesInitialQueensListAsString = queens
	p.File = f
	a := model.Default(p, nil)
	a.Initialize()
	out := newLandscape(a.World, dir).Patches
	for i := range out { // entities differ between worlds
		out[i].Entity = ecs.Entity{}
		for j := range out[i].Layers {
			out[i].Layers[j].Entity = ecs.Entity{}
		}
	}
	return out
}

// TestLandscapeSeed: what the map shows of the landscape depends neither on the seed nor on the initial queens.
// CreateFoodsourcesProc draws random numbers [INIT-06], but they change only the who numbers of the patches.
func TestLandscapeSeed(t *testing.T) {
	visible := func(ps []flowerPatch) []flowerPatch {
		for i := range ps {
			ps[i].Who = 0
		}
		return ps
	}
	a := visible(patchLayout(t, 7, "B_terrestris 500"))
	if b := visible(patchLayout(t, 7, "B_terrestris 500 B_pascuorum 300 Psithyrus 100")); !reflect.DeepEqual(a, b) {
		t.Error("same seed, other queens: the landscape differs")
	}
	for seed := 8.0; seed < 12; seed++ {
		if b := visible(patchLayout(t, seed, "B_terrestris 500")); !reflect.DeepEqual(a, b) {
			t.Errorf("seed %v: the landscape differs from seed 7", seed)
		}
	}
}
