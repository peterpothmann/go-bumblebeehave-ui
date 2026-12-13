// Command go-bumblebeehave-ui is a graphical user interface for go-Bumble-BEEHAVE, the Go port of Bumble-BEEHAVE (BEE-STEWARD version).
package main

import (
	"flag"
	"log"

	"github.com/peterpothmann/go-bumblebeehave-ui/internal/ui"
)

func main() {
	dir := flag.String("dir", "../go-bumblebeehave/netlogo", "directory of the NetLogo input files")
	file := flag.String("p", "_SYSTEM_Example_Farm_Parameters.csv", "parameter file, relative to -dir")
	seed := flag.Int64("seed", 0, "random seed, 0 means random (NetLogo: RAND_SEED)")
	days := flag.Int("days", 365, "maximum number of days to run, <= 0 means no limit")
	shot := flag.String("screenshot", "", "save a screenshot to this PNG file after -shotdays days and exit")
	shotDays := flag.Int("shotdays", 0, "days to simulate before the screenshot")
	explain := flag.Bool("explain", false, "open only the window that shows how the model works")
	view := flag.Int("view", 0, "with -explain and -screenshot: 0 = a year, 1 = a day")
	warm := flag.Float64("warm", 0, "with -explain and -screenshot: seconds of animation before the screenshot")
	flag.Parse()

	if *explain {
		if err := ui.RunExplain(*view, *warm, *shot); err != nil {
			log.Fatal(err)
		}
		return
	}

	cfg := ui.Config{Dir: *dir, ParameterFile: *file, Seed: *seed, MaxTicks: *days,
		Screenshot: *shot, ScreenshotDays: *shotDays}
	if err := ui.Run(cfg); err != nil {
		log.Fatal(err)
	}
}
