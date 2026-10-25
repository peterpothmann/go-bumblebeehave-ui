package ui

import (
	"fmt"
	"image"
	"image/color"
	"math"
	"strings"

	"github.com/hajimehoshi/ebiten/v2"
	"github.com/hajimehoshi/ebiten/v2/vector"
)

func (g *Game) drawPanel(screen *ebiten.Image) {
	r := g.layout.panelRect
	fillRect(screen, r, colPanel)
	strokeRect(screen, r, colBorder)

	x := float64(r.Min.X + pad)
	w := float64(r.Dx() - 2*pad)
	y := float64(r.Min.Y + pad)

	drawText(screen, "gobees", faceTitle, x, y, colText)
	drawText(screen, "BEE-STEWARD in Go", faceSmall, x+86, y+8, colMuted)
	titleY := y
	y += 36

	// Status line
	year := 0
	if g.ticks.Ticks > 0 {
		year = int((g.ticks.Ticks-1)/daysPerYear) + 1
	}
	state := "running"
	switch {
	case g.runErr != nil:
		state = "error"
	case g.finished:
		state = "finished"
	case g.paused:
		state = "paused"
	}
	drawText(screen, fmt.Sprintf("ticks %d   ·   day %.0f   ·   year %d", g.ticks.Ticks, g.model.calendar.Day, year), faceBold, x, y, colText)
	drawTextRight(screen, fmt.Sprintf("%s · %g d/s", state, speeds[g.speed]), faceNormal, x+w, y, colMuted)
	y += 28

	y = g.drawButtons(screen, x, y, w)
	g.drawExplainButton(screen, x+w, titleY)
	if g.runErr != nil {
		y += drawText(screen, wrap(g.runErr.Error(), faceSmall, w), faceSmall, x, y, colError) + 8
	}
	y += 10

	y = g.drawSeries(screen, x, y, w)
	y += 14
	switch {
	case g.hoverColony != nil:
		y = g.drawColonyInfo(screen, x, y, w, g.hoverColony)
	default:
		y = g.drawPatchInfo(screen, x, y, w)
	}

	help := "Space play/pause · → one day · ↑↓ speed · R new run · click: keep patch · right-click: test nest · double right-click or Esc: remove"
	help = wrap(help, faceSmall, w)
	lines := float64(strings.Count(help, "\n") + 1)
	drawText(screen, help, faceSmall, x, float64(r.Max.Y-pad)-lines*faceSmall.Size*1.35, colMuted)
}

func (g *Game) drawButtons(screen *ebiten.Image, x, y, w float64) float64 {
	play := "Play"
	if !g.paused {
		play = "Pause"
	}
	defs := []struct {
		label  string
		action func()
	}{
		{play, g.togglePause},
		{"Step", g.stepOnce},
		{"Slower", g.slower},
		{"Faster", g.faster},
		{"New run", g.reset},
	}
	gap := 8.0
	bw := (w - gap*float64(len(defs)-1)) / float64(len(defs))
	g.buttons = g.buttons[:0]
	mx, my := ebiten.CursorPosition()
	for i, d := range defs {
		bx := x + float64(i)*(bw+gap)
		rect := image.Rect(int(bx), int(y), int(bx+bw), int(y+30))
		b := button{rect: rect, label: d.label, action: d.action}
		g.buttons = append(g.buttons, b)
		c := colButton
		if b.contains(mx, my) {
			c = colButtonHi
		}
		vector.DrawFilledRect(screen, float32(rect.Min.X), float32(rect.Min.Y), float32(rect.Dx()), float32(rect.Dy()), c, false)
		tw := measure(d.label)
		drawText(screen, d.label, faceNormal, bx+(bw-tw)/2, y+6, colText)
	}
	return y + 30 + 8
}

// drawExplainButton draws the button that opens the explanation window, right-aligned at x.
func (g *Game) drawExplainButton(screen *ebiten.Image, x, y float64) {
	label := "How the model works"
	bw := measure(label) + 24
	rect := image.Rect(int(x-bw), int(y), int(x), int(y+28))
	b := button{rect: rect, label: label, action: g.openExplain}
	g.buttons = append(g.buttons, b)
	c := colButton
	mx, my := ebiten.CursorPosition()
	if b.contains(mx, my) {
		c = colButtonHi
	}
	fillRect(screen, rect, c)
	tc := colText
	if g.explainOpen.Load() {
		tc = colMuted
	}
	drawText(screen, label, faceNormal, x-bw+12, y+5, tc)
}

func measure(s string) float64 {
	w, _ := textMeasure(s)
	return w
}

// line is one series of a plot.
type line struct {
	name   string
	values []float64
	format string // for the value today, e.g. "%.2f l"
	col    color.RGBA
}

// drawSeries draws the daily model output since the start of the run.
func (g *Game) drawSeries(screen *ebiten.Image, x, y, w float64) float64 {
	h := &g.hist
	drawText(screen, "Model output per day", faceBold, x, y, colText)
	y += 24
	y = g.drawPlot(screen, x, y, w, "Nectar and pollen in the landscape", []line{
		{"nectar", h.Nectar, "%.2f l", colAccent},
		{"pollen", h.Pollen, "%.2f kg", colSecond},
	}, true)
	y += 10
	y = g.drawPlot(screen, x, y, w, "Queens and colonies", []line{
		{"queens hibernating", h.Hibernating, "%.0f", colMuted},
		{"queens searching a nest", h.Searching, "%.0f", colBee},
		{"colonies", h.Colonies, "%.0f", colNest},
	}, false)
	return y
}

// drawPlot draws one plot. With ownScale, every line is scaled to its own maximum (different units).
// The x axis covers at least one year.
func (g *Game) drawPlot(screen *ebiten.Image, x, y, w float64, title string, lines []line, ownScale bool) float64 {
	const plotH = 70.0
	drawText(screen, title, faceNormal, x, y, colText)
	y += 22
	labelW := 170.0
	px, pw := x+labelW, w-labelW
	n := len(lines[0].values)
	xmax := max(float64(n-1), daysPerYear)
	tx := func(t int) float32 { return float32(px + float64(t)/xmax*pw) }

	maxAll := 0.0
	for _, l := range lines {
		for _, v := range l.values {
			maxAll = max(maxAll, v)
		}
	}
	top, bottom := y, y+plotH
	vector.StrokeLine(screen, float32(px), float32(bottom), float32(px+pw), float32(bottom), 1, colBorder, false)
	for i, l := range lines {
		m := maxAll
		if ownScale {
			m = 0
			for _, v := range l.values {
				m = max(m, v)
			}
		}
		if m == 0 {
			m = 1
		}
		ty := func(v float64) float32 { return float32(bottom - v/m*plotH) }
		for t := 1; t < len(l.values); t++ {
			vector.StrokeLine(screen, tx(t-1), ty(l.values[t-1]), tx(t), ty(l.values[t]), 1.5, l.col, true)
		}
		// Legend with today's value.
		ly := top + float64(i)*18
		vector.DrawFilledRect(screen, float32(x), float32(ly+6), 10, 3, l.col, false)
		today := 0.0
		if len(l.values) > 0 {
			today = l.values[len(l.values)-1]
		}
		drawText(screen, fmt.Sprintf("%s  "+l.format, l.name, today), faceSmall, x+16, ly, colText)
	}
	if !ownScale {
		drawTextRight(screen, fmt.Sprintf("max %.0f", maxAll), faceSmall, px+pw, top-20, colMuted)
	}
	// Year ticks
	for yr := daysPerYear; float64(yr) <= xmax; yr += daysPerYear {
		vector.StrokeLine(screen, tx(yr), float32(bottom-4), tx(yr), float32(bottom+4), 1, colMuted, false)
	}
	return bottom + 4
}

// drawColonyInfo shows the colony under the mouse.
func (g *Game) drawColonyInfo(screen *ebiten.Image, x, y, w float64, c *colonyView) float64 {
	vector.StrokeLine(screen, float32(x), float32(y), float32(x+w), float32(y), 1, colBorder, false)
	y += 10
	drawHex(screen, x+7, y+10, 7, colNest, colText)
	drawText(screen, fmt.Sprintf("Colony %d · %s", c.Who, prettyName(c.Species)), faceBold, x+22, y, colText)
	y += 24
	text := fmt.Sprintf("Founded on day %.0f (tick %.0f) by a queen that found a nest site here. "+
		"Within its foraging range of %.0f m: %d foodsource layers, %d flower patches in flower today (white rings).",
		math.Mod(c.Founded-1, daysPerYear)+1, c.Founded, g.land.ForagingRangeMax_m, c.InRange, len(c.Flowers))
	y += drawText(screen, wrap(text, faceSmall, w), faceSmall, x, y, colText) + 10
	note := "The colony does not grow yet: egg laying, brood and foraging come with the next steps of the translation."
	return y + drawText(screen, wrap(note, faceSmall, w), faceSmall, x, y, colMuted)
}

// drawPatchInfo shows the selected patch, or the one under the mouse.
func (g *Game) drawPatchInfo(screen *ebiten.Image, x, y, w float64) float64 {
	p := g.hover
	if p == nil {
		p = g.selected
	}
	vector.StrokeLine(screen, float32(x), float32(y), float32(x+w), float32(y), 1, colBorder, false)
	y += 10
	if p == nil {
		note := "Each circle is one flower patch, each small cell a colony. Point at them for details."
		if g.nest == nil {
			note += " Right-click the map to place a test nest."
		} else {
			n := 0
			for i := range g.land.Patches {
				if g.land.reachFrom(&g.land.Patches[i], g.nest[0], g.nest[1]).InRange {
					n++
				}
			}
			note += fmt.Sprintf("\n\nTest nest: %d of %d patches are within reach (centre at most %.0f m away). "+
				"The stronger a line, the more likely a searching bee finds the patch.",
				n, len(g.land.Patches), g.land.ForagingRangeMax_m)
		}
		note += "\n\nTranslated so far: landscape, queens, nest search, colony foundation and the daily flowering. " +
			"Colonies do not grow yet: brood, foraging and the end of the season follow."
		return y + drawText(screen, wrap(note, faceSmall, w), faceSmall, x, y, colMuted)
	}

	vector.StrokeCircle(screen, float32(x+7), float32(y+10), 7, 2.5, p.Colour, true)
	drawText(screen, fmt.Sprintf("%s · %.2f ha", prettyName(p.PatchType), p.Area_sqm/10000), faceBold, x+22, y, colText)
	y += 22
	info := fmt.Sprintf("%d plant species, %d in flower today", len(p.Layers), p.layersInFlower(g.model))
	y += drawText(screen, info, faceSmall, x, y, colMuted) + 4
	if g.nest != nil {
		re := g.land.reachFrom(p, g.nest[0], g.nest[1])
		// Two distances: the centre decides whether the patch is within reach,
		// the edge decides how likely a searching bee finds it.
		centre := fmt.Sprintf("Centre: %.0f m from the test nest, ", re.Centre_m)
		if re.InRange {
			centre += fmt.Sprintf("within reach (max %.0f m).", g.land.ForagingRangeMax_m)
		} else {
			centre += fmt.Sprintf("out of reach (max %.0f m).", g.land.ForagingRangeMax_m)
		}
		y += drawText(screen, wrap(centre, faceSmall, w), faceSmall, x, y, colText) + 2
		if re.InRange {
			edge := fmt.Sprintf("Edge: %.0f m. A search finds the patch with %.0f %%.", re.Edge_m, 100*re.FindProb)
			if re.Edge_m == 0 {
				edge = "Edge: the test nest lies inside the patch. Every search finds it."
			}
			y += drawText(screen, wrap(edge, faceSmall, w), faceSmall, x, y, colText) + 4
		}
	}
	y += 4

	// Layers with their flowering period, those in flower first.
	day := g.model.calendar.Day
	maxRows := int((float64(g.layout.panelRect.Max.Y) - 60 - y) / 16)
	rows := 0
	nameW := 170.0
	bx, bw := x+nameW, w-nameW
	dayX := func(d float64) float32 { return float32(bx + (d-1)/(daysPerYear-1)*bw) }
	for pass := 0; pass < 2; pass++ {
		for i := range p.Layers {
			ly := &p.Layers[i]
			if g.model.inFlower(ly.Entity) != (pass == 0) {
				continue
			}
			if rows >= maxRows {
				break
			}
			c := colMuted
			if pass == 0 {
				c = colAccent
			}
			drawText(screen, prettyName(ly.FlowerSpecies), faceSmall, x, y, c)
			cy := float32(y + 9)
			vector.StrokeLine(screen, dayX(1), cy, dayX(daysPerYear), cy, 1, colBorder, false)
			a, b := math.Max(ly.StartDay, 1), math.Min(ly.StopDay-1, daysPerYear)
			if b >= a {
				vector.StrokeLine(screen, dayX(a), cy, dayX(b), cy, 4, withAlpha(c, 0.8), false)
			}
			y += 16
			rows++
		}
	}
	if day >= 1 {
		vector.StrokeLine(screen, dayX(day), float32(y-float64(rows)*16), dayX(day), float32(y), 1, colText, false)
	}
	if rows < len(p.Layers) {
		y += drawText(screen, fmt.Sprintf("… %d more", len(p.Layers)-rows), faceSmall, x, y, colMuted)
	}
	return y
}
