package ui

import (
	"bufio"
	"image/color"
	"math"
	"os"
	"strconv"
	"strings"
)

// netlogoBase are the NetLogo base colours 5, 15, ..., 135 (gray, red, orange, brown, yellow, green, lime,
// turquoise, cyan, sky, blue, violet, magenta, pink).
var netlogoBase = []color.RGBA{
	{141, 141, 141, 255}, {215, 50, 41, 255}, {241, 106, 21, 255}, {157, 110, 72, 255},
	{237, 237, 49, 255}, {89, 176, 60, 255}, {44, 209, 59, 255}, {29, 159, 120, 255},
	{84, 196, 196, 255}, {45, 141, 190, 255}, {52, 93, 169, 255}, {124, 80, 164, 255},
	{167, 27, 106, 255}, {224, 127, 150, 255},
}

// netlogoColor converts a NetLogo colour number to RGB: shade 0 is black, 5 the base colour, 10 white.
func netlogoColor(c float64) color.RGBA {
	c = math.Mod(c, 140)
	if c < 0 {
		c += 140
	}
	base := netlogoBase[int(c/10)]
	shade := c - 10*math.Floor(c/10)
	mix := func(v uint8) uint8 {
		if shade < 5 {
			return uint8(float64(v) * shade / 5)
		}
		return uint8(float64(v) + (255-float64(v))*(shade-5)/5)
	}
	return color.RGBA{mix(base.R), mix(base.G), mix(base.B), 255}
}

// readHabitatColours reads the colour of each habitat type (column patchColour) from the foodsources file.
// The model does not keep the colour (GUI only), so the UI reads it itself.
func readHabitatColours(path string) map[string]color.RGBA {
	out := map[string]color.RGBA{}
	f, err := os.Open(path)
	if err != nil {
		return out
	}
	defer f.Close()
	sc := bufio.NewScanner(f)
	sc.Buffer(make([]byte, 1<<20), 1<<20)
	for line := 0; sc.Scan(); line++ {
		if line < 2 { // line 1: metres per patch, line 2: header
			continue
		}
		fields := strings.Fields(sc.Text())
		if len(fields) < 3 {
			continue
		}
		name := strings.Trim(fields[1], `"`)
		c, err := strconv.ParseFloat(fields[2], 64)
		if err != nil {
			continue
		}
		if _, ok := out[name]; !ok {
			out[name] = netlogoColor(c)
		}
	}
	return out
}

// prettyName turns an input file name like "Crop_Cereals" into "Crop Cereals".
func prettyName(s string) string {
	return strings.ReplaceAll(s, "_", " ")
}
