package ui

import (
	"cmp"
	"image/color"
	"math"
	"path/filepath"
	"slices"

	"go-bumblebeehave/comp"
	"go-bumblebeehave/globals"
	"go-bumblebeehave/params"

	"github.com/mlange-42/ark/ecs"
)

// daysPerYear is the length of the NetLogo year (see Day).
const daysPerYear = 365

// flowerPatch is one flower patch of the map: a masterpatch with all its foodsource layers.
type flowerPatch struct {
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
	FlowerSpecies     string
	RelativeAbundance float64
	StartDay, StopDay float64
	NectarMax_myl     float64
	PollenMax_g       float64
}

// inFlower mirrors the condition in UpdateFoodsourcesProc: day >= startDay and day < StopDay.
func (l *flowerLayer) inFlower(day int) bool {
	d := float64(day)
	return d >= l.StartDay && d < l.StopDay
}

// beeSpecies holds the species data the UI shows.
type beeSpecies struct {
	Name             string
	EmergingDay_mean float64
	EmergingDay_sd   float64
	SeasonStop       float64
}

// habitat is one entry of the map legend.
type habitat struct {
	Name    string
	Colour  color.RGBA
	Patches int
}

// landscape is a snapshot of the static model data, taken once after setup.
type landscape struct {
	Patches  []flowerPatch
	Species  []beeSpecies
	Habitats []habitat
	Scaling  float64 // NetLogo patches per metre

	ForagingRangeMax_m float64
	Lambda_detectProb  float64

	// Calendar, index = day of the year (0 unused).
	PatchesInFlower []float64 // number of flower patches with at least one plant species in flower
	AreaInFlower    []float64 // area of these flower patches [ha]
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
			p.Who = who.Who
			p.X, p.Y = pos.X, pos.Y
			p.Radius = fs.Radius_m * l.Scaling
			p.PatchType = fs.PatchType
			p.Occurrence = fs.Occurrence
			p.Area_sqm = fs.Area_sqm
		}
		p.Layers = append(p.Layers, flowerLayer{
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
	for i := range l.Patches {
		slices.SortFunc(l.Patches[i].Layers, func(a, b flowerLayer) int {
			return cmp.Compare(a.FlowerSpecies, b.FlowerSpecies)
		})
	}

	sq := ecs.NewFilter1[comp.Species](w).Query()
	for sq.Next() {
		s := sq.Get()
		l.Species = append(l.Species, beeSpecies{
			Name:             s.Name,
			EmergingDay_mean: s.EmergingDay_mean,
			EmergingDay_sd:   s.EmergingDay_sd,
			SeasonStop:       s.SeasonStop,
		})
	}
	slices.SortFunc(l.Species, func(a, b beeSpecies) int { return cmp.Compare(a.EmergingDay_mean, b.EmergingDay_mean) })

	l.PatchesInFlower = make([]float64, daysPerYear+1)
	l.AreaInFlower = make([]float64, daysPerYear+1)
	for day := 1; day <= daysPerYear; day++ {
		for i := range l.Patches {
			p := &l.Patches[i]
			if p.layersInFlower(day) > 0 {
				l.PatchesInFlower[day]++
				l.AreaInFlower[day] += p.Area_sqm / 10000
			}
		}
	}
	return l
}

func (p *flowerPatch) layersInFlower(day int) int {
	n := 0
	for i := range p.Layers {
		if p.Layers[i].inFlower(day) {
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
// Replace with the go-Bumble-BEEHAVE functions once steps 3 and 6 are translated.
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

// Day mirrors the NetLogo global Day: round (ticks mod 365.00000001).
// It is 365 at tick 365 and 1 at tick 366.
func Day(ticks int64) int {
	t := float64(ticks)
	m := t - 365.00000001*float64(int64(t/365.00000001))
	return int(m + 0.5)
}
