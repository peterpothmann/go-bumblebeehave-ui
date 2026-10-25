package ui

import (
	"gobees/comp"
	"gobees/enum/activity"
	"gobees/enum/caste"
	"gobees/enum/stage"
	"gobees/globals"
	"gobees/params"

	"github.com/mlange-42/ark/ecs"
)

// modelState gives the UI read access to the parts of the model state it shows. It is created after setup.
type modelState struct {
	calendar *globals.Calendar
	food     *globals.FoodsourcesToday
	totals   *globals.Totals
	states   *ecs.Map1[comp.FoodsourceState]
	bees     *ecs.Filter2[comp.Bee, comp.Forager]
	colonies *ecs.Filter6[comp.Who, comp.Position, comp.Colony, comp.ColonyStores, comp.ColonyCounts, comp.ColonyRange]
	badgers  *ecs.Filter2[comp.Position, comp.Badger]
}

func newModel(w *ecs.World) *modelState {
	return &modelState{
		calendar: ecs.GetResource[globals.Calendar](w),
		food:     ecs.GetResource[globals.FoodsourcesToday](w),
		totals:   ecs.GetResource[globals.Totals](w),
		states:   ecs.NewMap1[comp.FoodsourceState](w),
		bees:     ecs.NewFilter2[comp.Bee, comp.Forager](w),
		colonies: ecs.NewFilter6[comp.Who, comp.Position, comp.Colony, comp.ColonyStores, comp.ColonyCounts, comp.ColonyRange](w),
		badgers:  ecs.NewFilter2[comp.Position, comp.Badger](w),
	}
}

// inFlower reports whether a foodsource layer offers nectar or pollen today, as the model sees it
// (FoodsourcesInFlowerAndRangeProc: pollen_g > 0 or nectar_myl > 0).
func (m *modelState) inFlower(e ecs.Entity) bool {
	st := m.states.Get(e)
	return st.Nectar_myl > 0 || st.Pollen_g > 0
}

// beeCounts are the numbers of bees at the end of the day, counted by the UI over all bee agents.
type beeCounts struct {
	Hibernating, Searching float64 // adult queens: hibernating, or emerged and without colony
	Eggs, Larvae, Pupae    float64 // brood, all castes
	Workers, Males, Queens float64 // other adults (queens: in a colony)
}

// colonyView is what the UI shows of a colony.
type colonyView struct {
	Who     int64
	X, Y    float64
	Founded float64 // tick of the foundation
	Species string
	Colony  comp.Colony
	Stores  comp.ColonyStores
	Counts  beeCounts
	InRange int                 // foodsource layers within the foraging range
	Flowers map[ecs.Entity]bool // masterpatches with layers in flower within the foraging range
	// Known holds the masterpatches the colony's bees know for nectar and pollen (KnownMasterpatches...List),
	// with the number of bees that know them.
	KnownNectar, KnownPollen map[ecs.Entity]float64
}

// Size is the number of bees in the colony, brood included.
func (c *colonyView) Size() float64 {
	n := c.Counts
	return n.Eggs + n.Larvae + n.Pupae + n.Workers + n.Males + n.Queens
}

// snapshot is the model state the UI shows at the end of a day.
type snapshot struct {
	Colonies []colonyView
	Bees     beeCounts          // all bees, also without colony
	Badgers  [][2]float64       // NetLogo coordinates
	Energy   float64            // energy stores of all colonies [kJ]
	Pollen   float64            // pollen stores of all colonies [g]
	index    map[ecs.Entity]int // colony entity -> index in Colonies
}

// read collects the snapshot. It runs once per simulated day.
func (m *modelState) read() snapshot {
	s := snapshot{index: map[ecs.Entity]int{}}
	q := m.colonies.Query()
	for q.Next() {
		who, pos, c, st, _, rng := q.Get()
		v := colonyView{
			Who: who.Who, X: pos.X, Y: pos.Y, Founded: c.ColonyFoundationDay, Species: c.SpeciesNameColony,
			Colony: *c, Stores: *st, InRange: len(rng.AllPatchesInRangeList), Flowers: map[ecs.Entity]bool{},
			KnownNectar: map[ecs.Entity]float64{}, KnownPollen: map[ecs.Entity]float64{},
		}
		for _, e := range rng.MasterpatchesWithNectarlayersInFlowerAndRangeList {
			v.Flowers[e] = true
		}
		for _, e := range rng.MasterpatchesWithPollenlayersInFlowerAndRangeList {
			v.Flowers[e] = true
		}
		s.index[q.Entity()] = len(s.Colonies)
		s.Colonies = append(s.Colonies, v)
		s.Energy += st.EnergyStore_kJ
		s.Pollen += st.PollenStore_g
	}

	bq := m.bees.Query()
	for bq.Next() {
		b, fo := bq.Get()
		s.Bees.add(b)
		if i, ok := s.index[b.ColonyID]; ok && !b.ColonyID.IsZero() {
			c := &s.Colonies[i]
			c.Counts.add(b)
			for _, e := range fo.KnownMasterpatchesNectarList {
				c.KnownNectar[e] += b.Number
			}
			for _, e := range fo.KnownMasterpatchesPollenList {
				c.KnownPollen[e] += b.Number
			}
		}
	}

	bd := m.badgers.Query()
	for bd.Next() {
		pos, _ := bd.Get()
		s.Badgers = append(s.Badgers, [2]float64{pos.X, pos.Y})
	}
	return s
}

func (n *beeCounts) add(b *comp.Bee) {
	switch b.Stage {
	case stage.Egg:
		n.Eggs += b.Number
	case stage.Larva:
		n.Larvae += b.Number
	case stage.Pupa:
		n.Pupae += b.Number
	case stage.Adult:
		switch {
		case b.Caste == caste.Queen && b.Activity == activity.Hibernate:
			n.Hibernating += b.Number
		case b.Caste == caste.Queen && b.ColonyID.IsZero():
			n.Searching += b.Number
		case b.Caste == caste.Queen:
			n.Queens += b.Number
		case b.Caste == caste.Worker:
			n.Workers += b.Number
		case b.Caste == caste.Male:
			n.Males += b.Number
		}
	}
}

// dateSet reports whether a colony date such as SwitchPointDate is set.
func dateSet(t float64) bool { return t < params.NotSetHigh }

// history holds one value per day for the plots, index = tick.
type history struct {
	Nectar, Pollen                   []float64 // in the landscape
	Hibernating, Searching, Colonies []float64
	Eggs, Larvae, Pupae              []float64
	Workers, Males, Queens           []float64
	Energy, PollenStore, Trips       []float64
}

func (h *history) record(s *snapshot, m *modelState) {
	b := s.Bees
	h.Nectar = append(h.Nectar, m.food.NectarAvailableTotalToday_l)
	h.Pollen = append(h.Pollen, m.food.PollenAvailableTotalToday_kg)
	h.Hibernating = append(h.Hibernating, b.Hibernating)
	h.Searching = append(h.Searching, b.Searching)
	h.Colonies = append(h.Colonies, float64(len(s.Colonies)))
	h.Eggs = append(h.Eggs, b.Eggs)
	h.Larvae = append(h.Larvae, b.Larvae)
	h.Pupae = append(h.Pupae, b.Pupae)
	h.Workers = append(h.Workers, b.Workers)
	h.Males = append(h.Males, b.Males)
	h.Queens = append(h.Queens, b.Queens)
	h.Energy = append(h.Energy, s.Energy)
	h.PollenStore = append(h.PollenStore, s.Pollen)
	h.Trips = append(h.Trips, m.totals.TotalForagingTripsToday)
}
