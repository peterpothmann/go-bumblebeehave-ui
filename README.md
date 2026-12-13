# go-Bumble-BEEHAVE-ui

Graphical user interface for [go-Bumble-BEEHAVE](https://github.com/peterpothmann/go-bumblebeehave), the Go port of the
bumblebee model Bumble-BEEHAVE (NetLogo) in its BEE-STEWARD version. Built with [Ebitengine](https://ebitengine.org), like
[beecs-ui](https://github.com/mlange-42/beecs-ui).

![go-Bumble-BEEHAVE-ui screenshot](docs/screenshot.png)

## Status

go-Bumble-BEEHAVE is translated step by step. The UI shows what is translated so far:

* **Map:** the map image with one circle per flower patch. The model knows only the position and area of a
  patch, not its shape, so each patch is a circle of the same area. The outline has the habitat colour of the map,
  the yellow fill shows how many of its plant species are in flower today.
* **Test nest:** right-click the map to place a nest. The dashed circle is the foraging range (758 m to the patch
  centre). Patches out of reach fade out. Lines run to the edge of each reachable patch in flower: the stronger the
  line, the more likely a searching bee finds the patch (`exp(Lambda_detectProb × distance to the edge)`, as in
  `DetectionProbREP`). The UI computes this itself until colonies and foraging are translated.
* **Flowering through the year:** number and area of flower patches with at least one plant species in flower,
  computed from the start and stop days in the input files.
* **Bumblebee species:** when the queens emerge (mean ± sd) and when the season ends (`SeasonStop`).
* **Patch info:** point at or click a patch to see its plant species and their flowering periods.

* **How the model works:** the button opens a second window with a schematic animation of the processes in
  BEE-STEWARD, in two views. "A year": hibernation, emergence, nest search, colony growth, males and new queens,
  season end. "A day": the activity loop over the bees' personal times, the task choice by stimulus and threshold,
  foraging, and the end-of-day processes. The animation does not run the model. Start it alone with `go run . -explain`.
  Drag the time slider to move through the year or the day. In "A day", click a bee to follow it: the bars then
  show its thresholds and the list shows its actions.

Bees, colonies and the nectar and pollen dynamics are not translated yet. A run only advances the days.

## Usage

go-Bumble-BEEHAVE is not yet published as a Go module. `go.mod` expects it next to this repository:

```
01-projects/
  go-bumblebeehave/      (module "go-bumblebeehave" in go-bumblebeehave/go, NetLogo input files in go-bumblebeehave/netlogo)
  go-bumblebeehave-ui/
```

Run from the `go-bumblebeehave-ui` folder:

```
go run .
```

Options:

| Flag | Default | Meaning |
| --- | --- | --- |
| `-dir` | `../go-bumblebeehave/netlogo` | directory of the NetLogo input files |
| `-p` | `_SYSTEM_Example_Farm_Parameters.csv` | parameter file, relative to `-dir` |
| `-seed` | `0` | random seed, 0 means random (NetLogo: `RAND_SEED`) |
| `-days` | `365` | maximum number of days, <= 0 means no limit |
| `-screenshot` | | save a screenshot to this PNG file and exit |
| `-shotdays` | `0` | days to simulate before the screenshot |
| `-explain` | `false` | open only the "How the model works" window |
| `-view`, `-warm` | `0` | with `-explain -screenshot`: view (0 = a year, 1 = a day) and seconds of animation before the screenshot |

Controls: `Space` play/pause, `→` one day, `↑`/`↓` speed, `R` new run, `Esc` clear selection and test nest.
Mouse: point at or click a patch, right-click to place a test nest, double right-click to remove it.
