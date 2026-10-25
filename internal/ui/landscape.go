package ui

import (
	"cmp"
	"image/color"
	"math"
	"path/filepath"
	"slices"

	"gobees/comp"
	"gobees/globals"
	"gobees/params"

	"github.com/mlange-42/ark/ecs"
)

// daysPerYear is the length of the NetLogo year (see Day).
const daysPerYear = 365

// flowerPatch is one flower patch of the map: a masterpatch with all its foodsource layers.
type flowerPatch struct {
	Entity     ecs.Entity // the masterpatch
	Who        int64
	X, Y       float64 // NetLogo patch coordinates
	Radius     float64 // NetLogo patches
	PatchType  string
	Occurrence string
	Area_sqm   float64
	Colour     color.RGBA // habitat colour of the map image
	Layers     []flowerLayer
}

// flowerLayer is one foodsource layer: one flower species on one flower patch.
type flowerLayer struct {
	Entity            ecs.Entity
	Index             int // position in snapshot.Layers
	FlowerSpecies     string
	RelativeAbundance float64
	StartDay, StopDay float64
	NectarMax_myl     float64
	PollenMax_g       float64
}

// habitat is one entry of the map legend.
type habitat struct {
	Name    string
	Colour  color.RGBA
	Patches int
}

// landscape is a snapshot of the static model data, taken after setup and after each crop rotation.
type landscape struct {
	Patches  []flowerPatch
	index    map[ecs.Entity]int // masterpatch -> index in Patches
	layers   map[ecs.Entity]int // foodsource layer -> flowerLayer.Index
	Habitats []habitat
	Scaling  float64 // NetLogo patches per metre

	ForagingRangeMax_m float64
	Lambda_detectProb  float64
}

func newLandscape(w *ecs.World, dir string) *landscape {
	l := &landscape{
		Scaling:            ecs.GetResource[globals.Landscape](w).Scaling_NLpatches_per_m,
		ForagingRangeMax_m: ecs.GetResource[params.Constants](w).ForagingRangeMax_m,
		Lambda_detectProb:  ecs.GetResource[params.ParameterFile](w).Lambda_detectProb,
	}
	colours := readHabitatColours(filepath.Join(dir, ecs.GetResource[globals.Derived](w).FoodsourcesFile))

	byMaster := map[ecs.Entity]*flowerPatch{}
	masters := []ecs.Entity{}

	query := ecs.NewFilter4[comp.Who, comp.Position, comp.Foodsource, comp.Layer](w).Query()
	for query.Next() {
		who, pos, fs, layer := query.Get()
		p, ok := byMaster[layer.MasterpatchID]
		if !ok {
			p = &flowerPatch{}
			byMaster[layer.MasterpatchID] = p
			masters = append(masters, layer.MasterpatchID)
		}
		if layer.Masterpatch {
			p.Entity = query.Entity()
			p.Who = who.Who
			p.X, p.Y = pos.X, pos.Y
			p.Radius = fs.Radius_m * l.Scaling
			p.PatchType = fs.PatchType
			p.Occurrence = fs.Occurrence
			p.Area_sqm = fs.Area_sqm
		}
		p.Layers = append(p.Layers, flowerLayer{
			Entity:            query.Entity(),
			FlowerSpecies:     fs.FlowerSpecies,
			RelativeAbundance: fs.RelativeAbundance,
			StartDay:          fs.StartDay,
			StopDay:           fs.StopDay,
			NectarMax_myl:     fs.NectarMax_myl,
			PollenMax_g:       fs.PollenMax_g,
		})
	}
	counts := map[string]int{}
	for _, m := range masters {
		p := byMaster[m]
		c, ok := colours[p.PatchType]
		if !ok {
			c = color.RGBA{0xc8, 0xc8, 0xc8, 0xff}
		}
		p.Colour = c
		if counts[p.PatchType] == 0 {
			l.Habitats = append(l.Habitats, habitat{Name: p.PatchType, Colour: c})
		}
		counts[p.PatchType]++
		l.Patches = append(l.Patches, *p)
	}
	for i := range l.Habitats {
		l.Habitats[i].Patches = counts[l.Habitats[i].Name]
	}
	slices.SortFunc(l.Habitats, func(a, b habitat) int { return cmp.Compare(b.Patches, a.Patches) })
	// Draw large patches first, so small ones stay visible and clickable on top.
	slices.SortFunc(l.Patches, func(a, b flowerPatch) int { return cmp.Compare(b.Radius, a.Radius) })
	l.index, l.layers = map[ecs.Entity]int{}, map[ecs.Entity]int{}
	for i := range l.Patches {
		l.index[l.Patches[i].Entity] = i
		slices.SortFunc(l.Patches[i].Layers, func(a, b flowerLayer) int {
			return cmp.Compare(a.FlowerSpecies, b.FlowerSpecies)
		})
		for j := range l.Patches[i].Layers {
			ly := &l.Patches[i].Layers[j]
			ly.Index = len(l.layers)
			l.layers[ly.Entity] = ly.Index
		}
	}

	return l
}

// patch returns the flower patch of a masterpatch, or nil.
func (l *landscape) patch(masterpatch ecs.Entity) *flowerPatch {
	i, ok := l.index[masterpatch]
	if !ok {
		return nil
	}
	return &l.Patches[i]
}

// layersInFlower counts the layers of the patch that offer nectar or pollen on the day of the snapshot.
func (p *flowerPatch) layersInFlower(s *snapshot) int {
	n := 0
	for i := range p.Layers {
		if s.inFlower(p.Layers[i].Index) {
			n++
		}
	}
	return n
}

// reach describes how a colony at a nest position reaches a flower patch.
type reach struct {
	Centre_m float64 // distance nest to patch centre [m]
	Edge_m   float64 // distance nest to patch edge [m], 0 if the nest lies inside the patch
	InRange  bool    // patch centre within the foraging range
	FindProb float64 // probability that one search detects the patch
}

// reachFrom computes the reach of patch p from a nest at (x, y) in NetLogo coordinates.
//
// For display only. It mirrors the range condition of PatchesInRangeProc [PRNG-01] (patch centre within
// ForagingRangeMax_m) and DetectionProbREP (exp(Lambda_detectProb * distance to the patch edge)).
// Replace with the gobees functions once steps 3 and 6 are translated.
func (l *landscape) reachFrom(p *flowerPatch, x, y float64) reach {
	d := math.Hypot(p.X-x, p.Y-y)
	r := reach{Centre_m: d / l.Scaling}
	r.InRange = d <= l.ForagingRangeMax_m*l.Scaling
	r.Edge_m = max(r.Centre_m-p.Radius/l.Scaling, 0)
	if r.InRange && r.Edge_m <= l.ForagingRangeMax_m {
		r.FindProb = math.Exp(l.Lambda_detectProb * r.Edge_m)
	}
	return r
}
