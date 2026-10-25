// Package ui implements the gobees user interface with Ebitengine.
package ui

import (
	"errors"
	"fmt"
	"image"
	"image/png"
	"os"
	"os/exec"
	"path/filepath"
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
	Dir           string // directory of the NetLogo input files
	ParameterFile string // relative to Dir
	Seed          int64  // NetLogo RAND_SEED, 0 means random
	MaxTicks      int    // <= 0 means no limit

	Screenshot     string // if set, save a screenshot to this file and exit
	ScreenshotDays int    // days to simulate before the screenshot
}

// doubleClick is the maximum time between the two clicks of a double click.
const doubleClick = 400 * time.Millisecond

// speeds are the selectable simulation speeds in days per second.
var speeds = []float64{1, 2, 5, 10, 20, 50, 100, 365}

// Game is the ebiten.Game of the UI. It owns one model run.
type Game struct {
	cfg Config

	app       *app.App
	ticks     *globals.Ticks
	world     *params.World
	land      *landscape
	model     *modelState
	hist      history
	snap      snapshot // model state at the end of the day
	finished  bool
	runErr    error
	mapImage  *ebiten.Image
	mapSource string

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

	explain     *exec.Cmd   // process of the explanation window
	explainOpen atomic.Bool // true while the explanation window is open

	frames  int   // drawn frames, for the screenshot
	shotErr error // error of saving the screenshot
}

// Run opens the window and blocks until it is closed.
func Run(cfg Config) error {
	g := &Game{cfg: cfg, paused: true, speed: 3}
	if err := g.newRun(); err != nil {
		return err
	}
	g.loadMapImage()
	for range cfg.ScreenshotDays {
		g.step()
	}

	ebiten.SetWindowTitle("gobees")
	ebiten.SetWindowSize(1440, 860)
	ebiten.SetWindowResizingMode(ebiten.WindowResizingModeEnabled)
	err := ebiten.RunGame(g)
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
	p.Termination.MaxTicks = g.cfg.MaxTicks
	file, err := params.ReadParameterFile(filepath.Join(g.cfg.Dir, g.cfg.ParameterFile))
	if err != nil {
		return err
	}
	p.File = file

	a := model.Default(p, nil)
	a.Initialize()

	g.app = a
	g.ticks = ecs.GetResource[globals.Ticks](a.World)
	g.world = ecs.GetResource[params.World](a.World)
	g.mapSource = filepath.Join(g.cfg.Dir, ecs.GetResource[params.Interface](a.World).MyMap)
	g.land = newLandscape(a.World, g.cfg.Dir)
	g.model = newModel(a.World)
	g.hist = history{}
	g.snap = g.model.read()
	g.hist.record(&g.snap, g.model)
	g.finished = false
	g.runErr = nil
	g.pending = 0
	g.hover, g.selected = nil, nil
	return nil
}

// loadMapImage loads the map image as background. NetLogo: import-pcolors MyMap [FSRC-01].
// Without the image, the map stays grey, as in NetLogo.
func (g *Game) loadMapImage() {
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
	// CropRotationProc replaces all foodsources on day 365 [CROP]: read the new patches.
	if len(g.land.Patches) > 0 && !g.app.World.Alive(g.land.Patches[0].Entity) {
		g.land = newLandscape(g.app.World, g.cfg.Dir)
		g.hover, g.selected = nil, nil
	}
	g.snap = g.model.read()
	g.hist.record(&g.snap, g.model)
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
		g.pending += speeds[g.speed] / float64(ebiten.TPS())
		for g.pending >= 1 && !g.finished {
			g.step()
			g.pending--
		}
	}
	if g.finished {
		g.paused = true
	}
	return nil
}

func (g *Game) handleInput() {
	if inpututil.IsKeyJustPressed(ebiten.KeySpace) {
		g.togglePause()
	}
	if inpututil.IsKeyJustPressed(ebiten.KeyRight) {
		g.stepOnce()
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
		g.selected, g.nest = nil, nil
	}

	mx, my := ebiten.CursorPosition()
	g.hoverColony = g.colonyAt(float64(mx), float64(my))
	g.hover = nil
	if g.hoverColony == nil {
		g.hover = g.patchAt(float64(mx), float64(my))
	}
	if inpututil.IsMouseButtonJustPressed(ebiten.MouseButtonLeft) {
		for _, b := range g.buttons {
			if b.contains(mx, my) {
				b.action()
				return
			}
		}
		if image.Pt(mx, my).In(g.layout.mapRect) {
			g.selected = g.hover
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
	g.step()
}

func (g *Game) faster() { g.speed = min(g.speed+1, len(speeds)-1) }
func (g *Game) slower() { g.speed = max(g.speed-1, 0) }

func (g *Game) reset() {
	if err := g.newRun(); err != nil {
		g.runErr = err
		g.finished = true
	}
	g.paused = true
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
