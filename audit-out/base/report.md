# Safety audit results

Margins are sampled center clearance minus radius 0.75. Negative means the proposed navigation polygon contains a center whose radius disk leaves the exact L-shaped floor. `err_world` is `error_cells × cs`; this port's contour simplifier uses cell coordinates.

| scale | L | cs | err(cell) | err(world) | R cells | discrete min margin | final min margin | final outside | final violations | raw→final dev | verts/polys | ms |
|---:|---:|---:|---:|---:|---:|---:|---:|---:|---:|---:|---:|---:|
| 1 | 20 | 0.5 | 0.2 | 0.10 | 2 | +0.368 | +0.368 | 0 | 0 | 0.000 | 10/4 | 109.3 |
| 1 | 20 | 0.5 | 1.3 | 0.65 | 2 | +0.368 | +0.664 | 0 | 0 | 0.354 | 7/3 | 107.9 |
| 1 | 20 | 0.5 | 3 | 1.50 | 2 | +0.368 | -0.144 | 0 | 682 | 0.926 | 6/2 | 108.9 |
| 1 | 20 | 0.5 | 6 | 3.00 | 2 | +0.368 | +0.143 | 0 | 0 | 2.923 | 4/2 | 100.9 |
| 1 | 20 | 0.25 | 0.2 | 0.05 | 3 | -0.043 | -0.043 | 0 | 15 | 0.000 | 12/5 | 205.1 |
| 1 | 20 | 0.25 | 1.3 | 0.33 | 3 | -0.043 | +0.134 | 0 | 0 | 0.177 | 7/3 | 203.1 |
| 1 | 20 | 0.25 | 3 | 0.75 | 3 | -0.043 | -0.447 | 0 | 6139 | 0.709 | 6/2 | 206.2 |
| 1 | 20 | 0.25 | 6 | 1.50 | 3 | -0.043 | -0.447 | 0 | 6139 | 0.709 | 6/2 | 206.0 |
