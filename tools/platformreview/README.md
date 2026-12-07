# Platform representation review

This command rebuilds the three specified horizontal platforms and checks the
Recast/Detour stage chain against two representations:

1. the stock extended multi-span compact heightfield, monotone regions, contours
   and Detour adjacency;
2. independent per-layer Recast grids plus typed directed climb connectors.

Run:

```sh
go run ./tools/platformreview ./out/platform-review
go test -count=1 ./tools/platformreview
```

The command writes:

- `platforms.obj`: the exact six upward triangles;
- `platform-review.json`: stage counts, compact connections, regions, contours,
  Detour polygons/links, path checks and direction matrices;
- `summary.txt`: compact human-readable results.

The test asserts the important comparison: the exact safety chain leaves three
disconnected polygons, while the bidirectional layered-plus-explicit-connection
model satisfies all required L0/M/LH routes and the removal/direction controls.
