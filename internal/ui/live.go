package ui

import (
	"gobees/comp"
	"gobees/enum/activity"
	"gobees/enum/caste"
	"gobees/enum/stage"
	"gobees/globals"

	"github.com/mlange-42/ark/ecs"
)

// modelState gives the UI read access to the parts of the model state it shows. It is created after setup.
type modelState struct {
	calendar  *globals.Calendar
	food      *globals.FoodsourcesToday
	states    *ecs.Map1[comp.FoodsourceState]
	bees      *ecs.Filter1[comp.Bee]
	colonies  *ecs.Filter5[comp.Who, comp.Position, comp.Colony, comp.ColonyCounts, comp.ColonyRange]
	layerMaps *ecs.Map1[comp.Layer]
}

func newModel(w *ecs.World) *modelState {
	return &modelState{
		calendar:  ecs.GetResource[globals.Calendar](w),
		food:      ecs.GetResource[globals.FoodsourcesToday](w),
		states:    ecs.NewMap1[comp.FoodsourceState](w),
		bees:      ecs.NewFilter1[comp.Bee](w),
		colonies:  ecs.NewFilter5[comp.Who, comp.Position, comp.Colony, comp.ColonyCounts, comp.ColonyRange](w),
		layerMaps: ecs.NewMap1[comp.Layer](w),
	}
}

// inFlower reports whether a foodsource layer offers nectar or pollen today, as the model sees it
// (FoodsourcesInFlowerAndRangeProc: pollen_g > 0 or nectar_myl > 0).
func (m *modelState) inFlower(e ecs.Entity) bool {
	st := m.states.Get(e)
	return st.Nectar_myl > 0 || st.Pollen_g > 0
}

// colonyView is what the UI shows of a colony.
type colonyView struct {
	Who     int64
	X, Y    float64
	Founded float64 // tick of the foundation
	Species string
	Queens  float64
	InRange int                 // foodsource layers within the foraging range
	Flowers map[ecs.Entity]bool // masterpatches with layers in flower within the foraging range
}

func (m *modelState) colonyViews() []colonyView {
	var out []colonyView
	q := m.colonies.Query()
	for q.Next() {
		who, pos, c, counts, rng := q.Get()
		v := colonyView{
			Who: who.Who, X: pos.X, Y: pos.Y, Founded: c.ColonyFoundationDay, Species: c.SpeciesNameColony,
			Queens: counts.AllAdultQueens, InRange: len(rng.AllPatchesInRangeList), Flowers: map[ecs.Entity]bool{},
		}
		for _, e := range rng.MasterpatchesWithNectarlayersInFlowerAndRangeList {
			v.Flowers[e] = true
		}
		for _, e := range rng.MasterpatchesWithPollenlayersInFlowerAndRangeList {
			v.Flowers[e] = true
		}
		out = append(out, v)
	}
	return out
}

// queenCounts counts the queens without a colony: hibernating, and emerged but still searching a nest.
func (m *modelState) queenCounts() (hibernating, searching float64) {
	q := m.bees.Query()
	for q.Next() {
		b := q.Get()
		if b.Caste != caste.Queen || b.Stage != stage.Adult {
			continue
		}
		switch {
		case b.Activity == activity.Hibernate:
			hibernating += b.Number
		case b.ColonyID.IsZero():
			searching += b.Number
		}
	}
	return
}

// history holds one value per day for the plots, index = tick.
type history struct {
	Nectar, Pollen                   []float64
	Hibernating, Searching, Colonies []float64
}

func (h *history) record(m *modelState, colonies int) {
	hib, srch := m.queenCounts()
	h.Nectar = append(h.Nectar, m.food.NectarAvailableTotalToday_l)
	h.Pollen = append(h.Pollen, m.food.PollenAvailableTotalToday_kg)
	h.Hibernating = append(h.Hibernating, hib)
	h.Searching = append(h.Searching, srch)
	h.Colonies = append(h.Colonies, float64(colonies))
}
