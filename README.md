# gobees-ui

Graphical user interface for [gobees](https://github.com/peterpothmann/gobees), the Go port of the
BEE-STEWARD bumblebee model (NetLogo). Built with [Ebitengine](https://ebitengine.org), like [beecs-ui](https://github.com/mlange-42/beecs-ui).

![gobees-ui screenshot](docs/screenshot.png)

## Status

gobees is translated step by step. The UI shows what is translated so far:

* **Colonies (model output):** every colony as a honeycomb cell at its nest, the larger, the more bees (brood
  included, full size from 400 bees). New colonies get a ring. Point at a colony to see:
  * its foraging range and the flower patches in flower within it (white rings), as the model lists them
    (`FoodsourcesInFlowerAndRangeProc`),
  * lines to the patches its bees know for nectar (yellow) and pollen (blue) (`KnownMasterpatchesNectarList`,
    `KnownMasterpatchesPollenList`). The more bees know a patch, the wider and more opaque the line; the five
    strongest lines show their number of bees,
  * its brood, adults and stores, and its life so far: foundation, first workers, young queens, male eggs and the
    competition point, sorted by date.

  Click a colony to follow it: the plots then show this colony since its foundation, with its events as vertical
  lines. A colony that dies disappears from the map; its plots stay until the selection is cleared. `Esc` or a click on the map returns to all colonies. With more than one species, each
  species has its own colour.
* **Cuckoo bumblebees (Psithyrus, model output):** a colony with a cuckoo bee queen in its nest has a violet ring and
  dot. Cuckoo bees in a colony, their brood included, are counted apart from the colony's own bees.
* **Badgers (model output):** shown with the 735 m range in which they dig up colonies, if the run creates badgers
  (`N_Badgers`).
* **Model output per day,** counted by the UI at the end of each day: nectar and pollen available in the
  landscape; queens hibernating, queens searching a nest and colonies; eggs, larvae and pupae; workers, males and
  queens in colonies; energy and pollen stores of all colonies and the foraging trips of the day. Vertical lines
  mark every year when the queens of each species emerge on average (E) and when their season ends (S, `SeasonStop`). "In flower today"
  on the map is read from the model state as well.
* **Scenarios and parameters:** two scenarios, the example farm and Sussex, each a map with its default parameter
  values. "Change scenario" in the parameters tab changes the map and sets all values back to the defaults of the new
  scenario. The tab shows the random seed, the initial queens per species and the 27 model parameters. Point at a
  parameter for its description. Every change starts a new run. Changed values are yellow, "Back to defaults" sets
  the defaults of the scenario again. To import a parameter file, drag it onto the window: its values replace the
  current ones, the map stays.
* **Going back:** `←` shows the day before, held down it goes back at the selected speed, up to 365 days. Map,
  plots (a yellow line marks the day, the legends show its values) and info show that day. `→`, Step or Play go
  forward through the kept days first and simulate again once the latest day is reached. The model itself cannot
  run backwards: the UI keeps what it showed on each day. A parameter change starts a new run as before, and after
  a crop rotation the days before it can no longer be shown.
* **Map:** the map image with one circle per flower patch. The model knows only the position and area of a
  patch, not its shape, so each patch is a circle of the same area. The outline has the habitat colour of the map,
  the yellow fill shows how many of its plant species are in flower today.
* **Test nest:** right-click the map to place a nest. The dashed circle is the foraging range (758 m to the patch
  centre). Patches out of reach fade out. Lines run to the edge of each reachable patch in flower: the stronger the
  line, the more likely a searching bee finds the patch (`exp(Lambda_detectProb × distance to the edge)`, as in
  `DetectionProbREP`). The UI computes this itself, because the test nest is not part of the model.
* **Patch info:** point at or click a patch to see its plant species and their flowering periods, the nectar and
  pollen left at the end of the day (the plants refill both every morning, `UpdateFoodsourcesProc`), the bee visits
  of the day (difference of `CumulNectarVisits` and `CumulPollenVisits` to the day before) and lines to the colonies
  whose bees know the patch for nectar (yellow) or pollen (blue), drawn like the colony lines (width and the five
  numbers show where most bees come from). The model does not record which colony visited a
  patch, only which patches the bees know: they fly only to known patches or find new ones on search flights.
* **How the model works:** the button opens a second window with a schematic animation of the processes in
  BEE-STEWARD, in two views. "A year": hibernation, emergence, nest search, colony growth, males and new queens,
  season end. "A day": the activity loop over the bees' personal times, the task choice by stimulus and threshold,
  foraging, and the end-of-day processes. The animation does not run the model. Start it alone with `go run . -explain`.
  Drag the time slider to move through the year or the day. In "A day", click a bee to follow it: the bars then
  show its thresholds and the list shows its actions.

The UI shows gobees steps 1 to 7: landscape, queens, nest search, colony foundation, daily flowering, brood,
the daily activity loop with foraging, and the year cycle with the end of the season, badgers and crop rotation.
After a crop rotation the UI reads the new flower patches.

## Usage

gobees is not yet published as a Go module. `go.mod` expects it next to this repository:

```
01-projects/
  gobees/      (module "gobees" in gobees/go, NetLogo input files in gobees/netlogo)
  gobees-ui/
```

Run from the `gobees-ui` folder:

```
go run .
```

Options:

| Flag             | Default                               | Meaning                                                                                                 |
| ---------------- | ------------------------------------- | ------------------------------------------------------------------------------------------------------- |
| `-dir`           | `../gobees/netlogo`                   | directory of the NetLogo input files                                                                    |
| `-scenario`      | `example`                             | scenario: `example` (example farm) or `sussex`                                                          |
| `-import`        |                                       | parameter file to import at the start, as when dropped onto the window                                  |
| `-seed`          | `0`                                   | random seed (NetLogo: `RAND_SEED`), 0: the UI draws one, keeps it for parameter changes and draws a new one for every new run |
| `-days`          | `365`                                 | maximum number of days, <= 0 means no limit                                                             |
| `-screenshot`    |                                       | save a screenshot to this PNG file and exit                                                             |
| `-shotdays`      | `0`                                   | days to simulate before the screenshot                                                                  |
| `-explain`       | `false`                               | open only the "How the model works" window                                                              |
| `-view`, `-warm` | `0`                                   | with `-explain -screenshot`: view (0 = a year, 1 = a day) and seconds of animation before the screenshot |

Controls: `Space` play/pause, `→` one day (held down: runs at the selected speed until released), `←` one day back (held down: goes back), `↑`/`↓` speed, `R` new run, `Esc` clear selection and test nest.
Mouse: point at or click a patch, click a colony to follow it, right-click to place a test nest, double right-click
to remove it, mouse wheel to scroll the parameters, drop a parameter file onto the window to import it.

## Development

The descriptions in the parameters tab are the doc comments of `params.ParameterFile` in gobees. When gobees
changes them, run `go generate ./...`, which rewrites `internal/ui/paramdocs_gen.go`. `go test ./...` fails when
parameters were added, removed or renamed in gobees and the file was not regenerated.
