package ui

//go:generate go run ../gen/paramdocs ../../../gobees/go/params/parameter_file.go paramdocs_gen.go

import (
	"encoding/csv"
	"fmt"
	"image"
	"io"
	"io/fs"
	"math"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strconv"
	"strings"

	"gobees/params"

	"github.com/hajimehoshi/ebiten/v2"
	"github.com/hajimehoshi/ebiten/v2/inpututil"
	"github.com/hajimehoshi/ebiten/v2/text/v2"
	"github.com/hajimehoshi/ebiten/v2/vector"
)

// paramDoc is one model parameter of params.ParameterFile with its doc comment (generated in paramdocs_gen.go).
type paramDoc struct {
	Field, NetLogo, Doc string
}

// speciesField is the parameter the panel edits as one number per species.
const speciesField = "BeeSpeciesInitialQueensListAsString"

// paramChoices are the values the model knows for string parameters with a fixed set of options.
var paramChoices = map[string][]string{
	// util.Foraging_periodREP [FPER]
	"Weather": {"Constant 1 hrs", "Constant 2 hrs", "Constant 3 hrs", "Constant 4 hrs", "Constant 5 hrs",
		"Constant 6 hrs", "Constant 7 hrs", "Constant 8 hrs", "Constant 9 hrs", "Constant 10 hrs", "Constant 11 hrs",
		"Constant 12 hrs", "Constant 16 hrs", "Constant 20 hrs", "Constant 24 hrs", "foragingHoursExample"},
	// [PAR-04]
	"ForagingMortalityModel": {"high", "intermediate", "low"},
	// insideMapArea [FSRC-08]
	"MapAreaIncluded": {"complete", "top half", "bottom half", "left half", "right half", "top left quarter",
		"top right quarter", "bottom left quarter", "bottom right quarter"},
}

// textEdit is the value box the user is typing into.
type textEdit struct {
	key string
	buf string
	set func(string) error
	err string
}

// scenario is a landscape with its default parameters: a map image (NetLogo MyMap; the flower patches come from
// the file of the same name with _Foodsources.txt, [PAR-05]) and a parameter file, both in the input folder.
type scenario struct {
	Name, Key, Map, ParameterFile string
}

// scenarios are the landscapes the UI offers. Their parameter files differ only in GUI-only parameters.
var scenarios = []scenario{
	{"Example farm", "example", "_SYSTEM_Example_Farm.png", "_SYSTEM_Example_Farm_Parameters.csv"},
	{"Sussex", "sussex", "_SYSTEM_Sussex1.png", "_SYSTEM_Sussex1_Parameters.csv"},
}

// scenarioIndex returns the scenario with the key, e.g. "sussex".
func scenarioIndex(key string) (int, error) {
	for i, s := range scenarios {
		if s.Key == key {
			return i, nil
		}
	}
	return 0, fmt.Errorf("unknown scenario %q", key)
}

// setScenario selects a scenario: its map, and the values of its parameter file as defaults and current values.
func (g *Game) setScenario(i int) error {
	f, err := params.ReadParameterFile(filepath.Join(g.cfg.Dir, scenarios[i].ParameterFile))
	if err != nil {
		return err
	}
	g.scenario, g.defaults, g.imported, g.importErr = i, f, "", ""
	g.setValues(f)
	return nil
}

// setValues sets the current parameter values.
func (g *Game) setValues(f params.ParameterFile) {
	g.file = f
	g.speciesNames = readSpeciesNames(filepath.Join(g.cfg.Dir, f.BeespeciesFile), f.BeeSpeciesInitialQueensListAsString)
}

// importParameterFile takes the values of a parameter file. The map of the scenario stays.
func (g *Game) importParameterFile(name string, r io.Reader) error {
	f, err := params.ParseParameterFile(r)
	if err != nil {
		return fmt.Errorf("%s: %w", name, err)
	}
	g.setValues(f)
	g.imported, g.importErr = name, ""
	return nil
}

// handleDrop imports a parameter file dropped onto the window and starts a new run.
func (g *Game) handleDrop() {
	fsys := ebiten.DroppedFiles()
	if fsys == nil {
		return
	}
	entries, _ := fs.ReadDir(fsys, ".")
	for _, e := range entries {
		if e.IsDir() || !strings.EqualFold(filepath.Ext(e.Name()), ".csv") {
			continue
		}
		f, err := fsys.Open(e.Name())
		if err == nil {
			err = g.importParameterFile(e.Name(), f)
			f.Close()
		}
		if err != nil {
			g.importErr = err.Error()
			return
		}
		g.applyParams()
		return
	}
	g.importErr = "Only parameter files (.csv) can be imported."
}

// readSpeciesNames returns the species of the bee species file (column "species"), followed by species of the
// initial queens list that are not in the file.
func readSpeciesNames(path, queens string) []string {
	names := []string{}
	if f, err := os.Open(path); err == nil {
		rows, _ := csv.NewReader(f).ReadAll()
		f.Close()
		if len(rows) > 0 {
			col := slices.Index(rows[0], "species")
			for _, r := range rows[1:] {
				if col >= 0 && col < len(r) && r[col] != "" {
					names = append(names, r[col])
				}
			}
		}
	}
	for name := range speciesCounts(queens) {
		if !slices.Contains(names, name) {
			names = append(names, name)
		}
	}
	return names
}

// speciesCounts parses an initial queens list such as "B_terrestris 500 Psithyrus 100". Unreadable numbers count
// as 0; the model reports them when the run starts [QINI].
func speciesCounts(s string) map[string]float64 {
	items := strings.Fields(s)
	out := map[string]float64{}
	for i := 0; i+1 < len(items); i += 2 {
		v, _ := strconv.ParseFloat(items[i+1], 64)
		out[items[i]] += v
	}
	return out
}

// setSpeciesCount sets the initial queens of one species and rebuilds the list in the order of the species file.
func (g *Game) setSpeciesCount(name string, v float64) {
	counts := speciesCounts(g.file.BeeSpeciesInitialQueensListAsString)
	counts[name] = v
	parts := []string{}
	for _, n := range g.speciesNames {
		if c := counts[n]; c > 0 {
			parts = append(parts, n+" "+formatNumber(c))
		}
	}
	g.file.BeeSpeciesInitialQueensListAsString = strings.Join(parts, " ")
}

func formatNumber(v float64) string {
	return strconv.FormatFloat(v, 'f', -1, 64)
}

// numberStep is the step of the − and + buttons: a tenth of the place of the leading digit (500 -> 10,
// 0.15 -> 0.01, -0.005 -> 0.0001), at least 1 for whole numbers.
func numberStep(v float64) float64 {
	if v == 0 {
		return 1
	}
	step := math.Pow(10, math.Floor(math.Log10(math.Abs(v)))-1)
	if v == math.Trunc(v) {
		step = max(step, 1)
	}
	return step
}

// stepNumber adds dir steps to v and removes floating point noise.
func stepNumber(v, dir float64) float64 {
	r, _ := strconv.ParseFloat(strconv.FormatFloat(v+dir*numberStep(v), 'g', 12, 64), 64)
	return r
}

// changedParams counts the parameters that differ from the defaults of the scenario, the seed included.
func (g *Game) changedParams() int {
	n := 0
	a, b := reflect.ValueOf(g.file), reflect.ValueOf(g.defaults)
	for i := 0; i < a.NumField(); i++ {
		if a.Field(i).Interface() != b.Field(i).Interface() {
			n++
		}
	}
	if g.seedChanged() {
		n++
	}
	return n
}

// seedChanged reports whether the seed differs from the start: fixed instead of drawn, or another fixed seed.
func (g *Game) seedChanged() bool {
	return g.seedRandom != (g.startSeed == 0) || (!g.seedRandom && g.cfg.Seed != g.startSeed)
}

// restoreSeed sets the seed of the start again. A drawn seed stays until the next "New run".
func (g *Game) restoreSeed() {
	g.seedRandom = g.startSeed == 0
	if !g.seedRandom {
		g.cfg.Seed = g.startSeed
	}
}

// restoreDefaults sets the defaults of the scenario and starts a new run.
func (g *Game) restoreDefaults() {
	g.setValues(g.defaults)
	g.restoreSeed()
	g.imported, g.importErr = "", ""
	g.applyParams()
}

// nextScenario changes to the next scenario with its defaults and starts a new run.
func (g *Game) nextScenario() {
	if err := g.setScenario((g.scenario + 1) % len(scenarios)); err != nil {
		g.importErr = err.Error()
		return
	}
	g.restoreSeed()
	g.applyParams()
}

// applyParams starts a new run with the changed parameters and the same seed.
func (g *Game) applyParams() {
	g.restart()
}

func seedLabel(drawn bool) string {
	if drawn {
		return "Random seed (drawn)"
	}
	return "Random seed"
}

// paramRow is one row of the parameters panel.
type paramRow struct {
	header  string // a section heading; the other fields are unused
	label   string
	help    string
	changed bool
	key     string

	value   string             // shown value
	button  string             // button label
	press   func()             // button
	toggle  func()             // bool
	step    func(dir float64)  // number
	choices []string           // choice
	choose  func(v string)     // choice
	set     func(string) error // number and text: typed value
}

func (g *Game) paramRows() []paramRow {
	rows := []paramRow{{header: "Run"}}
	rows = append(rows, paramRow{
		label: "Scenario: " + scenarios[g.scenario].Name, key: "scenario", button: "Change scenario", press: g.nextScenario,
		help: "The landscape. Changing the scenario changes the map and sets all values back to the defaults of " +
			"the new scenario.",
	})
	if g.imported != "" {
		rows = append(rows, paramRow{
			label: "Imported: " + g.imported, key: "imported",
			help: "The values of this parameter file. Yellow values differ from the defaults of the scenario.",
		})
	}
	rows = append(rows, paramRow{
		label: seedLabel(g.seedRandom), key: "seed", value: strconv.FormatInt(g.cfg.Seed, 10), changed: g.seedChanged(),
		help: "RAND_SEED: the seed of the random numbers. Changing other parameters keeps the seed, so runs stay " +
			"comparable. A drawn seed changes with every \"New run\". Once you set a seed, it stays. Type 0 to " +
			"draw seeds again.",
		step: func(dir float64) {
			g.cfg.Seed, g.seedRandom = max(1, g.cfg.Seed+int64(dir)), false
			g.applyParams()
		},
		set: func(s string) error {
			v, err := strconv.ParseInt(strings.TrimSpace(s), 10, 64)
			if err != nil || v < 0 {
				return fmt.Errorf("a whole number >= 0")
			}
			g.cfg.Seed, g.seedRandom = v, v == 0
			if v == 0 {
				g.cfg.Seed = drawSeed()
			}
			g.applyParams()
			return nil
		},
	})

	rows = append(rows, paramRow{header: "Initial queens per species"})
	counts := speciesCounts(g.file.BeeSpeciesInitialQueensListAsString)
	orig := speciesCounts(g.defaults.BeeSpeciesInitialQueensListAsString)
	for _, name := range g.speciesNames {
		help := fmt.Sprintf("Queens of %s that hibernate at the start (%s).", prettyName(name), speciesField)
		if name == psithyrus {
			help = "Cuckoo bumblebees (Psithyrus). Their queens found no colony: they enter the nest of " +
				"another colony, may kill its queen and lay their own eggs there. " + help
		}
		rows = append(rows, paramRow{
			label: prettyName(name), key: "species:" + name, value: formatNumber(counts[name]),
			changed: counts[name] != orig[name], help: help,
			step: func(dir float64) { g.setSpeciesCount(name, max(0, stepNumber(counts[name], dir))); g.applyParams() },
			set: func(s string) error {
				v, err := strconv.ParseFloat(strings.TrimSpace(s), 64)
				if err != nil || v < 0 || v != math.Trunc(v) {
					return fmt.Errorf("a whole number >= 0")
				}
				g.setSpeciesCount(name, v)
				g.applyParams()
				return nil
			},
		})
	}

	rows = append(rows, paramRow{header: "Model parameters"})
	for _, d := range paramDocs {
		if d.Field == speciesField {
			continue
		}
		f := reflect.ValueOf(&g.file).Elem().FieldByName(d.Field)
		o := reflect.ValueOf(&g.defaults).Elem().FieldByName(d.Field)
		r := paramRow{
			label: d.NetLogo, key: d.Field, changed: f.Interface() != o.Interface(),
			help: fmt.Sprintf("%s. Default: %v.", strings.TrimSuffix(d.Doc, "."), o.Interface()),
		}
		switch f.Kind() {
		case reflect.Bool:
			r.value = strconv.FormatBool(f.Bool())
			r.toggle = func() { f.SetBool(!f.Bool()); g.applyParams() }
		case reflect.Float64:
			r.value = formatNumber(f.Float())
			r.step = func(dir float64) { f.SetFloat(stepNumber(f.Float(), dir)); g.applyParams() }
			r.set = func(s string) error {
				v, err := strconv.ParseFloat(strings.TrimSpace(s), 64)
				if err != nil {
					return fmt.Errorf("a number")
				}
				f.SetFloat(v)
				g.applyParams()
				return nil
			}
		case reflect.String:
			r.value = f.String()
			if c, ok := paramChoices[d.Field]; ok {
				r.choices = c
				r.choose = func(v string) { f.SetString(v); g.applyParams() }
			} else {
				r.set = func(s string) error { f.SetString(s); g.applyParams(); return nil }
			}
		}
		rows = append(rows, r)
	}
	return rows
}

const (
	rowH     = 24.0
	headerH  = 30.0
	editorW  = 220.0
	helpBoxH = 92.0
)

// drawParams draws the parameters panel from y down to bottom.
func (g *Game) drawParams(screen *ebiten.Image, x, y, w, bottom float64) {
	n := g.changedParams()
	note := "Every change starts a new run. To import a parameter file, drag it onto the window."
	if n > 0 {
		note = fmt.Sprintf("%d changed (yellow). Every change starts a new run. To import a parameter file, "+
			"drag it onto the window.", n)
	}
	noteW := w
	if n > 0 {
		label := "Back to defaults"
		bw := measure(label) + 20
		noteW = w - bw - 12
		g.addButton(screen, image.Rect(int(x+w-bw), int(y-2), int(x+w), int(y+24)), label, g.restoreDefaults, faceSmall)
	}
	y += drawText(screen, wrap(note, faceSmall, noteW), faceSmall, x, y, colMuted) + 4
	if g.importErr != "" {
		y += drawText(screen, wrap("Import failed: "+g.importErr, faceSmall, w), faceSmall, x, y, colError) + 4
	}
	y += 8

	area := image.Rect(int(x), int(y), int(x+w), int(bottom-helpBoxH-8))
	view := screen.SubImage(area).(*ebiten.Image)
	rows := g.paramRows()

	total := 0.0
	for _, r := range rows {
		if r.header != "" {
			total += headerH
		} else {
			total += rowH
		}
	}
	g.paramScroll = max(0, min(g.paramScroll, total-float64(area.Dy())))

	mx, my := ebiten.CursorPosition()
	help := ""
	ry := y - g.paramScroll
	for _, r := range rows {
		if r.header != "" {
			if ry+headerH > float64(area.Min.Y) && ry < float64(area.Max.Y) {
				drawText(view, r.header, faceBold, x, ry+6, colText)
			}
			ry += headerH
			continue
		}
		rect := image.Rect(int(x), int(ry), int(x+w), int(ry+rowH))
		visible := rect.Overlaps(area)
		if visible {
			if image.Pt(mx, my).In(rect) && image.Pt(mx, my).In(area) {
				help = r.label + ": " + r.help
				vector.DrawFilledRect(view, float32(x-4), float32(ry), float32(w+8), rowH, colButton, false)
			}
			c := colText
			if r.changed {
				c = colAccent
			}
			drawText(view, truncate(r.label, w-editorW-12), faceSmall, x, ry+4, c)
			g.drawEditor(view, area, r, x+w-editorW, ry+1)
		}
		ry += rowH
	}
	if total > float64(area.Dy()) { // scroll bar
		h := float64(area.Dy()) * float64(area.Dy()) / total
		top := float64(area.Min.Y) + g.paramScroll/total*float64(area.Dy())
		vector.DrawFilledRect(screen, float32(x+w+6), float32(top), 3, float32(h), colBorder, false)
	}

	// Help for the row under the mouse, or the error of the value being typed.
	by := bottom - helpBoxH
	vector.StrokeLine(screen, float32(x), float32(by), float32(x+w), float32(by), 1, colBorder, false)
	switch {
	case g.edit != nil && g.edit.err != "":
		drawText(screen, wrap("Expected "+g.edit.err+". Enter applies, Esc cancels.", faceSmall, w), faceSmall, x, by+8, colError)
	case g.edit != nil:
		drawText(screen, "Type the value. Enter applies and starts a new run, Esc cancels.", faceSmall, x, by+8, colMuted)
	case help != "":
		drawText(screen, wrap(help, faceSmall, w), faceSmall, x, by+8, colMuted)
	default:
		drawText(screen, wrap("Point at a parameter for help. Scroll with the mouse wheel.", faceSmall, w), faceSmall, x, by+8, colMuted)
	}
}

// drawEditor draws the editor of a row at (x, y) and registers its buttons if they are visible in area.
func (g *Game) drawEditor(view *ebiten.Image, area image.Rectangle, r paramRow, x, y float64) {
	h := rowH - 2
	box := func(x0, x1 float64) image.Rectangle { return image.Rect(int(x0), int(y), int(x1), int(y+h)) }
	add := func(rect image.Rectangle, label string, action func()) {
		if rect.In(area) {
			g.addButton(view, rect, label, action, faceSmall)
		}
	}
	editing := g.edit != nil && g.edit.key == r.key

	switch {
	case r.press != nil:
		add(box(x, x+editorW), r.button, r.press)

	case r.toggle == nil && r.step == nil && r.choices == nil && r.set == nil: // information only

	case r.toggle != nil:
		rect := box(x, x+editorW)
		add(rect, "", r.toggle)
		c := colMuted
		if r.value == "true" {
			c = colAccent
			vector.DrawFilledRect(view, float32(x+6), float32(y+5), 12, 12, c, false)
		}
		vector.StrokeRect(view, float32(x+6), float32(y+5), 12, 12, 1.5, c, false)
		label := "off"
		if r.value == "true" {
			label = "on"
		}
		drawText(view, label, faceSmall, x+26, y+3, colText)

	case r.choices != nil:
		i := slices.Index(r.choices, r.value)
		add(box(x, x+24), "<", func() { r.choose(r.choices[(max(i, 0)-1+len(r.choices))%len(r.choices)]) })
		add(box(x+editorW-24, x+editorW), ">", func() { r.choose(r.choices[(i+1)%len(r.choices)]) })
		fillRect(view, box(x+26, x+editorW-26), colBackground)
		drawText(view, truncate(r.value, editorW-62), faceSmall, x+32, y+3, colText)

	default: // number or text
		x0, x1 := x, x+editorW
		if r.step != nil {
			add(box(x, x+24), "−", func() { r.step(-1) })
			add(box(x+editorW-24, x+editorW), "+", func() { r.step(1) })
			x0, x1 = x+26, x+editorW-26
		}
		rect := box(x0, x1)
		fillRect(view, rect, colBackground)
		if rect.In(area) {
			g.buttons = append(g.buttons, button{rect: rect, editKey: r.key, action: func() {
				if g.edit == nil || g.edit.key != r.key {
					g.edit = &textEdit{key: r.key, buf: r.value, set: r.set}
				}
			}})
		}
		s := r.value
		if editing {
			s = g.edit.buf + "|"
			vector.StrokeRect(view, float32(rect.Min.X), float32(rect.Min.Y), float32(rect.Dx()), float32(rect.Dy()), 1.5, colAccent, false)
		}
		drawText(view, truncate(s, float64(rect.Dx())-12), faceSmall, x0+6, y+3, colText)
	}
}

// addButton draws a button and registers it for clicks.
func (g *Game) addButton(dst *ebiten.Image, rect image.Rectangle, label string, action func(), face *text.GoTextFace) {
	b := button{rect: rect, label: label, action: action}
	g.buttons = append(g.buttons, b)
	c := colButton
	mx, my := ebiten.CursorPosition()
	if b.contains(mx, my) {
		c = colButtonHi
	}
	fillRect(dst, rect, c)
	if label != "" {
		tw, th := measureFace(label, face)
		drawText(dst, label, face, float64(rect.Min.X)+(float64(rect.Dx())-tw)/2, float64(rect.Min.Y)+(float64(rect.Dy())-th)/2-1, colText)
	}
}

// truncate shortens s with "…" to at most width pixels in the small font.
func truncate(s string, width float64) string {
	if w, _ := measureFace(s, faceSmall); w <= width {
		return s
	}
	r := []rune(s)
	for len(r) > 0 {
		r = r[:len(r)-1]
		if w, _ := measureFace(string(r)+"…", faceSmall); w <= width {
			return string(r) + "…"
		}
	}
	return ""
}

// handleTextEdit handles the keyboard while a value is typed. It reports whether the keys are taken.
func (g *Game) handleTextEdit() bool {
	if g.edit == nil {
		return false
	}
	e := g.edit
	e.buf = string(ebiten.AppendInputChars([]rune(e.buf)))
	if d := inpututil.KeyPressDuration(ebiten.KeyBackspace); d == 1 || (d > 20 && d%3 == 0) {
		if r := []rune(e.buf); len(r) > 0 {
			e.buf = string(r[:len(r)-1])
		}
	}
	switch {
	case inpututil.IsKeyJustPressed(ebiten.KeyEnter) || inpututil.IsKeyJustPressed(ebiten.KeyNumpadEnter):
		g.edit = nil
		if err := e.set(e.buf); err != nil {
			e.err = err.Error()
			g.edit = e
		}
	case inpututil.IsKeyJustPressed(ebiten.KeyEscape):
		g.edit = nil
	}
	return true
}
