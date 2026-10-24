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
	day := Day(g.ticks.Ticks)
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
	drawText(screen, fmt.Sprintf("ticks %d   ·   day %d   ·   year %d", g.ticks.Ticks, day, year), faceBold, x, y, colText)
	drawTextRight(screen, fmt.Sprintf("%s · %g d/s", state, speeds[g.speed]), faceNormal, x+w, y, colMuted)
	y += 28

	y = g.drawButtons(screen, x, y, w)
	g.drawExplainButton(screen, x+w, titleY)
	if g.runErr != nil {
		y += drawText(screen, wrap(g.runErr.Error(), faceSmall, w), faceSmall, x, y, colError) + 8
	}
	y += 10

	y = g.drawCalendar(screen, x, y, w, day)
	y += 14
	y = g.drawPatchInfo(screen, x, y, w, day)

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

// drawCalendar draws the flowering calendar and the emergence periods of the bee species for one year.
func (g *Game) drawCalendar(screen *ebiten.Image, x, y, w float64, day int) float64 {
	l := g.land
	drawText(screen, "Flowering through the year", faceBold, x, y, colText)
	y += 24

	labelW := 150.0
	px, pw := x+labelW, w-labelW
	dayX := func(d float64) float32 { return float32(px + (d-1)/(daysPerYear-1)*pw) }

	series := []struct {
		name   string
		values []float64
		unit   string
		col    color.RGBA
	}{
		{"patches in flower", l.PatchesInFlower, "", colAccent},
		{"area in flower", l.AreaInFlower, " ha", colSecond},
	}
	const plotH = 62.0
	plotTop := y
	for _, s := range series {
		maxV := 0.0
		for _, v := range s.values {
			maxV = max(maxV, v)
		}
		if maxV == 0 {
			maxV = 1
		}
		top, bottom := y, y+plotH
		vector.StrokeLine(screen, float32(px), float32(bottom), float32(px+pw), float32(bottom), 1, colBorder, false)
		fill := withAlpha(s.col, 0.3)
		for d := 1; d < daysPerYear; d++ {
			h := float32(s.values[d] / maxV * plotH)
			vector.DrawFilledRect(screen, dayX(float64(d)), float32(bottom)-h, dayX(float64(d+1))-dayX(float64(d)), h, fill, false)
		}
		for d := 2; d <= daysPerYear; d++ {
			vector.StrokeLine(screen,
				dayX(float64(d-1)), float32(bottom-s.values[d-1]/maxV*plotH),
				dayX(float64(d)), float32(bottom-s.values[d]/maxV*plotH), 1.5, s.col, true)
		}
		drawText(screen, s.name, faceNormal, x, top+8, colText)
		cur := ""
		if day >= 1 {
			cur = fmt.Sprintf("today %.0f%s", s.values[day], s.unit)
		}
		drawText(screen, cur, faceSmall, x, top+28, s.col)
		drawText(screen, fmt.Sprintf("max %.0f%s", maxV, s.unit), faceSmall, x, top+44, colMuted)
		y = bottom + 8
	}

	if day >= 1 {
		dx := dayX(float64(day))
		vector.StrokeLine(screen, dx, float32(plotTop), dx, float32(y-8), 1.5, colText, false)
	}

	// Month ticks
	months := []string{"J", "F", "M", "A", "M", "J", "J", "A", "S", "O", "N", "D"}
	for i, m := range months {
		d := 1 + float64(i)*daysPerYear/12
		vector.StrokeLine(screen, dayX(d), float32(y-8), dayX(d), float32(y-4), 1, colMuted, false)
		drawText(screen, m, faceSmall, float64(dayX(d))+2, y-6, colMuted)
	}
	y += 14

	// Bee species: emergence of the hibernated queens, mean ± sd, and SeasonStop.
	drawText(screen, "Bumblebee species", faceBold, x, y, colText)
	lx := x + labelW
	vector.DrawFilledCircle(screen, float32(lx+5), float32(y+9), 4, colBee, true)
	drawText(screen, "queens emerge", faceSmall, lx+14, y+1, colMuted)
	lx += 130
	vector.StrokeLine(screen, float32(lx+5), float32(y+4), float32(lx+5), float32(y+14), 2, colMuted, false)
	drawText(screen, "season ends", faceSmall, lx+14, y+1, colMuted)
	y += 22
	top := y
	for _, s := range l.Species {
		name := prettyName(s.Name)
		drawText(screen, name, faceSmall, x, y-1, colText)
		cy := float32(y + 8)
		a := max(s.EmergingDay_mean-s.EmergingDay_sd, 1)
		b := min(s.EmergingDay_mean+s.EmergingDay_sd, daysPerYear)
		vector.StrokeLine(screen, dayX(a), cy, dayX(b), cy, 5, withAlpha(colBee, 0.6), false)
		vector.DrawFilledCircle(screen, dayX(s.EmergingDay_mean), cy, 4, colBee, true)
		if s.SeasonStop >= 1 && s.SeasonStop <= daysPerYear {
			vector.StrokeLine(screen, dayX(s.SeasonStop), cy-5, dayX(s.SeasonStop), cy+5, 2, colMuted, false)
		}
		y += 18
	}
	if len(l.Species) == 0 {
		y += drawText(screen, "no bee species in this run", faceSmall, x, y, colMuted)
	}

	if day >= 1 && y > top {
		dx := dayX(float64(day))
		vector.StrokeLine(screen, dx, float32(top), dx, float32(y), 1.5, colText, false)
	}
	return y
}

// drawPatchInfo shows the selected patch, or the one under the mouse.
func (g *Game) drawPatchInfo(screen *ebiten.Image, x, y, w float64, day int) float64 {
	p := g.hover
	if p == nil {
		p = g.selected
	}
	vector.StrokeLine(screen, float32(x), float32(y), float32(x+w), float32(y), 1, colBorder, false)
	y += 10
	if p == nil {
		note := "Each circle is one flower patch. The model knows only its position and area, not its shape. " +
			"Point at a circle to see its plant species."
		if g.nest == nil {
			note += "\n\nRight-click the map to place a test nest."
		} else {
			n := 0
			for i := range g.land.Patches {
				if g.land.reachFrom(&g.land.Patches[i], g.nest[0], g.nest[1]).InRange {
					n++
				}
			}
			note += fmt.Sprintf("\n\nTest nest: %d of %d patches are within reach (centre at most %.0f m away). "+
				"The stronger a line, the more likely a searching bee finds the patch. "+
				"Distance counts to the edge of the circle, so large patches are found more easily.",
				n, len(g.land.Patches), g.land.ForagingRangeMax_m)
		}
		note += "\n\nBees and colonies are not translated yet."
		return y + drawText(screen, wrap(note, faceSmall, w), faceSmall, x, y, colMuted)
	}

	vector.StrokeCircle(screen, float32(x+7), float32(y+10), 7, 2.5, p.Colour, true)
	drawText(screen, fmt.Sprintf("%s · %.2f ha", prettyName(p.PatchType), p.Area_sqm/10000), faceBold, x+22, y, colText)
	y += 22
	info := fmt.Sprintf("%d plant species, %d in flower today", len(p.Layers), p.layersInFlower(day))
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
	maxRows := int((float64(g.layout.panelRect.Max.Y) - 60 - y) / 16)
	rows := 0
	nameW := 170.0
	bx, bw := x+nameW, w-nameW
	dayX := func(d float64) float32 { return float32(bx + (d-1)/(daysPerYear-1)*bw) }
	for pass := 0; pass < 2; pass++ {
		for i := range p.Layers {
			ly := &p.Layers[i]
			if ly.inFlower(day) != (pass == 0) {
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
		vector.StrokeLine(screen, dayX(float64(day)), float32(y-float64(rows)*16), dayX(float64(day)), float32(y), 1, colText, false)
	}
	if rows < len(p.Layers) {
		y += drawText(screen, fmt.Sprintf("… %d more", len(p.Layers)-rows), faceSmall, x, y, colMuted)
	}
	return y
}
