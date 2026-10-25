package ui

import (
	"image/color"
	"slices"
	"strings"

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
	bees     *ecs.Filter2[comp.Bee, comp.Forager]
	colonies *ecs.Filter6[comp.Who, comp.Position, comp.Colony, comp.ColonyStores, comp.ColonyCounts, comp.ColonyRange]
	layers   *ecs.Filter1[comp.FoodsourceState]
	badgers  *ecs.Filter2[comp.Position, comp.Badger]

	// cumulative visit counters of yesterday, by flowerLayer.Index, nil before the first day of a landscape
	cumulNectar, cumulPollen []float64
}

func newModel(w *ecs.World) *modelState {
	return &modelState{
		calendar: ecs.GetResource[globals.Calendar](w),
		food:     ecs.GetResource[globals.FoodsourcesToday](w),
		totals:   ecs.GetResource[globals.Totals](w),
		bees:     ecs.NewFilter2[comp.Bee, comp.Forager](w),
		colonies: ecs.NewFilter6[comp.Who, comp.Position, comp.Colony, comp.ColonyStores, comp.ColonyCounts, comp.ColonyRange](w),
		badgers:  ecs.NewFilter2[comp.Position, comp.Badger](w),
		layers:   ecs.NewFilter1[comp.FoodsourceState](w),
	}
}

// inFlower reports whether a foodsource layer offers nectar or pollen at the end of the day of the snapshot, as
// the model sees it (FoodsourcesInFlowerAndRangeProc: pollen_g > 0 or nectar_myl > 0).
func (s *snapshot) inFlower(layer int) bool {
	if layer >= len(s.Layers) {
		return false
	}
	l := s.Layers[layer]
	return l.Nectar_myl > 0 || l.Pollen_g > 0
}

// psithyrus is the species name of the cuckoo bumblebees. Their queens do not found colonies but enter the nest
// of another colony [PSI] and lay their eggs there.
const psithyrus = "Psithyrus"

// beeCounts are the numbers of bees at the end of the day, counted by the UI over all bee agents.
// Cuckoo bees in a colony count only as Cuckoos, so the other numbers are the colony's own bees.
type beeCounts struct {
	Hibernating, Searching float64 // adult queens: hibernating, or emerged and without colony (no cuckoo bees)
	CuckooSearching        float64 // adult cuckoo bee queens, emerged and without colony
	Cuckoos                float64 // cuckoo bees in colonies, brood included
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
	CuckooQueen              bool // an adult cuckoo bee queen is in the nest
}

// Size is the number of bees in the colony, brood and cuckoo bees included.
func (c *colonyView) Size() float64 {
	return c.Counts.size()
}

func (n *beeCounts) size() float64 {
	return n.Eggs + n.Larvae + n.Pupae + n.Workers + n.Males + n.Queens + n.Cuckoos
}

// snapshot is the model state the UI shows at the end of a day. The UI keeps the snapshots of the last days to
// show them again (← key).
type snapshot struct {
	Tick     int64
	Colonies []colonyView
	Bees     beeCounts          // all bees, also without colony
	Badgers  [][2]float64       // NetLogo coordinates
	Energy   float64            // energy stores of all colonies [kJ]
	Pollen   float64            // pollen stores of all colonies [g]
	index    map[ecs.Entity]int // colony entity -> index in Colonies
	Layers   []layerDay         // by flowerLayer.Index
}

// layerDay is the state of a foodsource layer at the end of the day. UpdateFoodsourcesProc fills nectar and
// pollen up to their maximum every morning [UFS], foraging takes from them during the day.
// float32 keeps the snapshots of many days small.
type layerDay struct {
	Nectar_myl, Pollen_g       float32 // left at the end of the day
	NectarVisits, PollenVisits float32 // bee visits today: the difference of the cumulative counters to yesterday
}

// read collects the snapshot of the day. It runs once per simulated day.
func (m *modelState) read(tick int64, land *landscape) snapshot {
	s := snapshot{Tick: tick, index: map[ecs.Entity]int{}, Layers: make([]layerDay, len(land.layers))}
	first := len(m.cumulNectar) != len(land.layers) // first day of this landscape: no visits yet
	if first {
		m.cumulNectar, m.cumulPollen = make([]float64, len(land.layers)), make([]float64, len(land.layers))
	}
	lq := m.layers.Query()
	for lq.Next() {
		st := lq.Get()
		i, ok := land.layers[lq.Entity()]
		if !ok {
			continue
		}
		d := layerDay{Nectar_myl: float32(st.Nectar_myl), Pollen_g: float32(st.Pollen_g)}
		if !first {
			d.NectarVisits = float32(visitsToday(st.CumulNectarVisits, m.cumulNectar[i]))
			d.PollenVisits = float32(visitsToday(st.CumulPollenVisits, m.cumulPollen[i]))
		}
		m.cumulNectar[i], m.cumulPollen[i] = st.CumulNectarVisits, st.CumulPollenVisits
		s.Layers[i] = d
	}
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
			if b.SpeciesName == psithyrus && b.Stage == stage.Adult && b.Caste == caste.Queen {
				c.CuckooQueen = true
			}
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

// visitsToday returns the visits of today from the cumulative counter of today and yesterday. The counters are
// reset on 1 January if CumulVisitsOnlyLastYear? is on [SEAS]: then today's counter holds today's visits.
func visitsToday(cumul, yesterday float64) float64 {
	if cumul < yesterday {
		return cumul
	}
	return cumul - yesterday
}

func (n *beeCounts) add(b *comp.Bee) {
	if b.SpeciesName == psithyrus && b.Activity != activity.Hibernate {
		if b.ColonyID.IsZero() {
			n.CuckooSearching += b.Number // only adult queens live outside colonies
		} else {
			n.Cuckoos += b.Number
		}
		return
	}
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
	CuckooSearching, Cuckoos         []float64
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
	h.CuckooSearching = append(h.CuckooSearching, b.CuckooSearching)
	h.Cuckoos = append(h.Cuckoos, b.Cuckoos)
}

// colonyHistory holds one value per day for one colony, from its first day on (index 0 = tick Start).
// It stays after the colony died.
type colonyHistory struct {
	Start       int64      // tick of the first value
	Died        int64      // tick of the first day without the colony, 0 while it lives
	CuckooSince int64      // tick of the first day with an adult cuckoo bee queen in the nest, 0 if none
	Last        colonyView // the colony on its last day

	Size, Cuckoos, Eggs, Larvae, Pupae, Workers, Males, Queens []float64
	Energy, IdealEnergy, Pollen, IdealPollen                   []float64
}

// recordColonies adds the day to the history of every colony and marks the colonies that died.
func recordColonies(hs map[int64]*colonyHistory, s *snapshot, tick int64) {
	alive := map[int64]bool{}
	for i := range s.Colonies {
		c := &s.Colonies[i]
		alive[c.Who] = true
		h := hs[c.Who]
		if h == nil {
			h = &colonyHistory{Start: tick}
			hs[c.Who] = h
		}
		if c.CuckooQueen && h.CuckooSince == 0 {
			h.CuckooSince = tick
		}
		h.Last = *c
		n := c.Counts
		h.Size = append(h.Size, n.size())
		h.Cuckoos = append(h.Cuckoos, n.Cuckoos)
		h.Eggs = append(h.Eggs, n.Eggs)
		h.Larvae = append(h.Larvae, n.Larvae)
		h.Pupae = append(h.Pupae, n.Pupae)
		h.Workers = append(h.Workers, n.Workers)
		h.Males = append(h.Males, n.Males)
		h.Queens = append(h.Queens, n.Queens)
		h.Energy = append(h.Energy, c.Stores.EnergyStore_kJ)
		h.IdealEnergy = append(h.IdealEnergy, c.Stores.IdealEnergyStore_kJ)
		h.Pollen = append(h.Pollen, c.Stores.PollenStore_g)
		h.IdealPollen = append(h.IdealPollen, c.Stores.IdealPollenStore_g)
	}
	for who, h := range hs {
		if h.Died == 0 && !alive[who] {
			h.Died = tick
		}
	}
}

// season is the yearly phenology of a bee species: when its hibernated queens emerge on average, and the day of
// the year from which its colonies die (SeasonStop).
type season struct {
	Name         string
	Emerge, Stop float64 // day of the year
}

func speciesSeasons(w *ecs.World) []season {
	out := []season{}
	q := ecs.NewFilter1[comp.Species](w).Query()
	for q.Next() {
		s := q.Get()
		out = append(out, season{s.Name, s.EmergingDay_mean, s.SeasonStop})
	}
	slices.SortFunc(out, func(a, b season) int { return strings.Compare(a.Name, b.Name) })
	return out
}

// speciesColours gives every bee species that founds colonies its own colour, in the order of the names.
// With one species, its colonies keep the nest colour.
func speciesColours(w *ecs.World) map[string]color.RGBA {
	names := []string{}
	q := ecs.NewFilter1[comp.Species](w).Query()
	for q.Next() {
		if n := q.Get().Name; n != psithyrus {
			names = append(names, n)
		}
	}
	slices.Sort(names)
	palette := []color.RGBA{colNest, {0x7f, 0xc9, 0x7f, 0xff}, {0x9e, 0xb8, 0xf0, 0xff}, {0xf0, 0x80, 0x60, 0xff},
		{0xe0, 0xe0, 0x70, 0xff}, {0x60, 0xd0, 0xd0, 0xff}, {0xd8, 0xa8, 0xd8, 0xff}}
	out := map[string]color.RGBA{}
	for i, n := range names {
		out[n] = palette[i%len(palette)]
	}
	return out
}
