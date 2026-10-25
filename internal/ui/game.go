// Package ui implements the gobees user interface with Ebitengine.
package ui

import (
	"errors"
	"fmt"
	"image"
	"image/color"
	"image/png"
	"math"
	"math/rand/v2"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"sync/atomic"
	"time"

	"gobees/globals"
	"gobees/model"
	"gobees/params"

	"github.com/hajimehoshi/ebiten/v2"
	"github.com/hajimehoshi/ebiten/v2/inpututil"
	"github.com/mlange-42/ark-tools/app"
	"github.com/mlange-42/ark/ecs"
)

// Config holds the command line settings.
type Config struct {
	Dir      string // directory of the NetLogo input files
	Scenario string // key of the scenario, e.g. "example"
	Import   string // parameter file to import at the start, "" for none
	Seed     int64  // NetLogo RAND_SEED, 0 means random
	MaxTicks int    // <= 0 means no limit

	Screenshot     string // if set, save a screenshot to this file and exit
	ScreenshotDays int    // days to simulate before the screenshot
}

// doubleClick is the maximum time between the two clicks of a double click.
const doubleClick = 400 * time.Millisecond

// speeds are the selectable simulation speeds in days per second.
var speeds = []float64{0.5, 1, 2, 5, 10, 20, 50, 100, 365}

// Game is the ebiten.Game of the UI. It owns one model run.
type Game struct {
	cfg Config

	app           *app.App
	ticks         *globals.Ticks
	world         *params.World
	land          *landscape
	model         *modelState
	hist          history
	snap          snapshot                 // model state at the end of the latest day
	days          []snapshot               // the latest days, oldest first, the last one is snap
	viewing       bool                     // an earlier day is shown (← key)
	viewTick      int64                    // the tick shown while viewing
	backPending   float64                  // fraction of a day not yet stepped back
	colHist       map[int64]*colonyHistory // by colony who, also for dead colonies
	speciesColour map[string]color.RGBA
	seasons       []season
	finished      bool
	runErr        error
	mapImage      *ebiten.Image
	mapSource     string

	paused  bool
	speed   int     // index into speeds
	pending float64 // fraction of a day not yet simulated

	width, height  int
	layout         layout
	hover          *flowerPatch // patch under the mouse
	hoverColony    *colonyView  // colony under the mouse
	selected       *flowerPatch // clicked patch
	nest           *[2]float64  // test nest in NetLogo coordinates, nil if none
	lastRightClick time.Time
	buttons        []button

	// Parameters panel
	tab          int                  // 0: model output, 1: parameters
	scenario     int                  // index into scenarios
	defaults     params.ParameterFile // the values of the scenario's parameter file
	file         params.ParameterFile // with the changes of the panel, used by every new run
	startSeed    int64                // the seed given at the start, 0 for random
	seedRandom   bool                 // the UI draws the seed: once at the start and for every "New run"
	imported     string               // name of the imported parameter file, "" if none
	importErr    string
	speciesNames []string
	edit         *textEdit
	selColony    *colonyHistory // clicked colony, nil if none
	paramScroll  float64

	explain     *exec.Cmd   // process of the explanation window
	explainOpen atomic.Bool // true while the explanation window is open

	frames  int   // drawn frames, for the screenshot
	shotErr error // error of saving the screenshot
}

// Run opens the window and blocks until it is closed.
func Run(cfg Config) error {
	g := &Game{cfg: cfg, paused: true, speed: 3, startSeed: cfg.Seed, seedRandom: cfg.Seed == 0}
	if g.seedRandom {
		g.cfg.Seed = drawSeed()
	}
	i, err := scenarioIndex(cfg.Scenario)
	if err != nil {
		return err
	}
	if err := g.setScenario(i); err != nil {
		return err
	}
	if cfg.Import != "" {
		f, err := os.Open(cfg.Import)
		if err != nil {
			return err
		}
		err = g.importParameterFile(filepath.Base(cfg.Import), f)
		f.Close()
		if err != nil {
			return err
		}
	}
	if err := g.newRun(); err != nil {
		return err
	}
	for range cfg.ScreenshotDays {
		g.step()
	}

	ebiten.SetWindowTitle("gobees")
	ebiten.SetWindowSize(1440, 860)
	ebiten.SetWindowResizingMode(ebiten.WindowResizingModeEnabled)
	err = ebiten.RunGame(g)
	if g.explainOpen.Load() {
		_ = g.explain.Process.Kill()
	}
	if err != nil && !errors.Is(err, errScreenshotDone) {
		return err
	}
	return nil
}

// openExplain starts the explanation window as a second process, because Ebitengine has one window
// per process. It does nothing if the window is already open.
func (g *Game) openExplain() {
	if g.explainOpen.Load() {
		return
	}
	exe, err := os.Executable()
	if err != nil {
		g.runErr = err
		return
	}
	cmd := exec.Command(exe, "-explain")
	if err := cmd.Start(); err != nil {
		g.runErr = err
		return
	}
	g.explain = cmd
	g.explainOpen.Store(true)
	go func() {
		_ = cmd.Wait()
		g.explainOpen.Store(false)
	}()
}

// newRun sets up a new model run. Setup panics are reported as errors, like a NetLogo error message.
func (g *Game) newRun() (err error) {
	defer func() {
		if r := recover(); r != nil {
			err = fmt.Errorf("setup failed: %v", r)
		}
	}()

	p := params.Default()
	p.WorkingDirectory.Path = g.cfg.Dir
	p.Interface.RAND_SEED = float64(g.cfg.Seed)
	p.Interface.MyMap = scenarios[g.scenario].Map
	p.Termination.MaxTicks = g.cfg.MaxTicks
	p.File = g.file

	a := model.Default(p, nil)
	a.Initialize()

	g.app = a
	g.ticks = ecs.GetResource[globals.Ticks](a.World)
	g.world = ecs.GetResource[params.World](a.World)
	if src := filepath.Join(g.cfg.Dir, ecs.GetResource[params.Interface](a.World).MyMap); src != g.mapSource {
		g.mapSource = src
		g.loadMapImage()
	}
	g.land = newLandscape(a.World, g.cfg.Dir)
	g.model = newModel(a.World)
	g.hist = history{}
	g.colHist = map[int64]*colonyHistory{}
	g.speciesColour = speciesColours(a.World)
	g.seasons = speciesSeasons(a.World)
	g.snap = g.model.read(g.ticks.Ticks, g.land)
	g.days, g.viewing = []snapshot{g.snap}, false
	g.hist.record(&g.snap, g.model)
	recordColonies(g.colHist, &g.snap, g.ticks.Ticks)
	g.finished = false
	g.runErr = nil
	g.pending = 0
	g.hover, g.selected, g.selColony = nil, nil, nil
	return nil
}

// loadMapImage loads the map image as background. NetLogo: import-pcolors MyMap [FSRC-01].
// Without the image, the map stays grey, as in NetLogo.
func (g *Game) loadMapImage() {
	g.mapImage = nil
	f, err := os.Open(g.mapSource)
	if err != nil {
		return
	}
	defer f.Close()
	img, _, err := image.Decode(f)
	if err != nil {
		return
	}
	g.mapImage = ebiten.NewImageFromImage(img)
}

// step simulates one day.
func (g *Game) step() {
	if g.finished {
		return
	}
	defer func() {
		if r := recover(); r != nil {
			g.runErr = fmt.Errorf("day %d: %v", g.ticks.Ticks, r)
			g.finished = true
		}
	}()
	if !g.app.Update() {
		g.finished = true
		g.app.Finalize()
	}
	// CropRotationProc replaces all foodsources on day 365 [CROP]: read the new patches. The days before show
	// the old patches, so they can no longer be viewed.
	if len(g.land.Patches) > 0 && !g.app.World.Alive(g.land.Patches[0].Entity) {
		g.land = newLandscape(g.app.World, g.cfg.Dir)
		g.hover, g.selected = nil, nil
		g.days = nil
	}
	g.snap = g.model.read(g.ticks.Ticks, g.land)
	g.days = append(g.days, g.snap)
	if len(g.days) > maxBackDays+1 {
		g.days = slices.Clone(g.days[1:]) // a copy, so the dropped days are freed
	}
	g.hist.record(&g.snap, g.model)
	recordColonies(g.colHist, &g.snap, g.ticks.Ticks)
}

// maxBackDays is how many days the ← key goes back.
const maxBackDays = 365

// shown is the snapshot on screen: an earlier day while viewing, else the latest.
func (g *Game) shown() *snapshot {
	if g.viewing {
		if i := int(g.viewTick - g.days[0].Tick); i >= 0 && i < len(g.days) {
			return &g.days[i]
		}
	}
	return &g.snap
}

// viewBack shows the day before the shown one, as long as it is kept.
func (g *Game) viewBack() {
	t := g.shown().Tick
	if len(g.days) == 0 || t <= g.days[0].Tick {
		return
	}
	g.viewing, g.viewTick = true, t-1
}

// viewForward shows the next kept day. It reports false if the latest day is shown.
func (g *Game) viewForward() bool {
	if !g.viewing {
		return false
	}
	g.viewTick++
	if g.viewTick >= g.snap.Tick {
		g.viewing = false
	}
	return true
}

func (g *Game) Update() error {
	if g.frames >= 3 {
		if g.shotErr != nil {
			return g.shotErr
		}
		return errScreenshotDone
	}
	g.handleInput()

	if !g.paused && !g.finished {
		g.advance()
	}
	if g.finished {
		g.paused = true
	}
	return nil
}

// advance simulates the days that are due in this frame at the selected speed.
func (g *Game) advance() {
	g.pending += speeds[g.speed] / float64(ebiten.TPS())
	for g.pending >= 1 && !g.finished {
		if !g.viewForward() { // while an earlier day is shown, go through the kept days first
			g.step()
		}
		g.pending--
	}
}

// retreat steps back through the kept days at the selected speed (← held down).
func (g *Game) retreat() {
	g.backPending += speeds[g.speed] / float64(ebiten.TPS())
	for g.backPending >= 1 {
		g.viewBack()
		g.backPending--
	}
}

func (g *Game) handleInput() {
	g.handleDrop()
	if !g.handleTextEdit() {
		g.handleKeys()
	}
	if _, dy := ebiten.Wheel(); dy != 0 && g.tab == 1 {
		g.paramScroll -= dy * 3 * rowH
	}
	g.handleMouse()
}

func (g *Game) handleKeys() {
	if inpututil.IsKeyJustPressed(ebiten.KeySpace) {
		g.togglePause()
	}
	// → simulates one day. Held down, it runs at the selected speed after a short delay, until it is released.
	switch d := inpututil.KeyPressDuration(ebiten.KeyRight); {
	case d == 1:
		g.stepOnce()
	case d > 15:
		g.paused = true
		g.advance()
	}
	// ← shows the day before. Held down, it goes back at the selected speed.
	switch d := inpututil.KeyPressDuration(ebiten.KeyLeft); {
	case d == 1:
		g.paused = true
		g.viewBack()
	case d > 15:
		g.paused = true
		g.retreat()
	}
	if inpututil.IsKeyJustPressed(ebiten.KeyUp) {
		g.faster()
	}
	if inpututil.IsKeyJustPressed(ebiten.KeyDown) {
		g.slower()
	}
	if inpututil.IsKeyJustPressed(ebiten.KeyR) {
		g.reset()
	}
	if inpututil.IsKeyJustPressed(ebiten.KeyEscape) {
		g.selected, g.nest, g.selColony = nil, nil, nil
	}
}

func (g *Game) handleMouse() {
	mx, my := ebiten.CursorPosition()
	g.hoverColony = g.colonyAt(float64(mx), float64(my))
	g.hover = nil
	if g.hoverColony == nil {
		g.hover = g.patchAt(float64(mx), float64(my))
	}
	if inpututil.IsMouseButtonJustPressed(ebiten.MouseButtonLeft) {
		for _, b := range g.buttons {
			if b.contains(mx, my) {
				if g.edit != nil && b.editKey != g.edit.key {
					g.edit = nil // a click elsewhere cancels typing
				}
				b.action()
				return
			}
		}
		g.edit = nil
		if image.Pt(mx, my).In(g.layout.mapRect) {
			g.selected, g.selColony = g.hover, nil
			if g.hoverColony != nil {
				g.selColony = g.colHist[g.hoverColony.Who]
			}
		}
	}
	// Right-click places the test nest. A double right-click removes it.
	if inpututil.IsMouseButtonJustPressed(ebiten.MouseButtonRight) && image.Pt(mx, my).In(g.layout.mapRect) {
		now := time.Now()
		if g.nest != nil && now.Sub(g.lastRightClick) < doubleClick {
			g.nest = nil
		} else {
			x, y := g.layout.fromScreen(float64(mx), float64(my))
			g.nest = &[2]float64{x, y}
		}
		g.lastRightClick = now
	}
}

func (g *Game) togglePause() {
	if !g.finished {
		g.paused = !g.paused
	}
}

func (g *Game) stepOnce() {
	g.paused = true
	if !g.viewForward() {
		g.step()
	}
}

func (g *Game) faster() { g.speed = min(g.speed+1, len(speeds)-1) }
func (g *Game) slower() { g.speed = max(g.speed-1, 0) }

// reset starts a new run ("New run", R). With a drawn seed, it draws a new one.
func (g *Game) reset() {
	if g.seedRandom {
		g.cfg.Seed = drawSeed()
	}
	g.restart()
}

// restart starts a new run with the same seed, e.g. after a parameter change: the landscape stays the same.
func (g *Game) restart() {
	if err := g.newRun(); err != nil {
		g.runErr = err
		g.finished = true
	}
	g.paused = true
}

// drawSeed returns a random seed for RAND_SEED.
func drawSeed() int64 {
	return rand.Int64N(math.MaxInt32) + 1
}

func (g *Game) Layout(outsideWidth, outsideHeight int) (int, int) {
	g.width, g.height = outsideWidth, outsideHeight
	g.layout = newLayout(outsideWidth, outsideHeight, g.world)
	return outsideWidth, outsideHeight
}

func (g *Game) Draw(screen *ebiten.Image) {
	screen.Fill(colBackground)
	g.drawMap(screen)
	g.drawPanel(screen)
	if g.cfg.Screenshot != "" {
		g.frames++
		if g.frames == 3 { // the first frames may not have the final window size
			g.shotErr = saveScreenshot(screen, g.cfg.Screenshot)
		}
	}
}

// errScreenshotDone ends the game loop after a screenshot.
var errScreenshotDone = errors.New("screenshot saved")

func saveScreenshot(screen *ebiten.Image, path string) error {
	b := screen.Bounds()
	img := image.NewRGBA(b)
	screen.ReadPixels(img.Pix)
	f, err := os.Create(path)
	if err != nil {
		return err
	}
	defer f.Close()
	return png.Encode(f, img)
}
