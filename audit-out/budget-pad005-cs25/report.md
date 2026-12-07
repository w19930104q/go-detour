# Safety audit results

Margins are dense sampled center clearance to the exact six-edge L boundary minus radius 0.75. Negative means the proposed polygon contains a center whose radius disk leaves the original floor. Coverage is final polygon area divided by exact L area; route means representative centers in both arms belong to one shared-vertex polygon component.

| scale | L | cs | mode | req err | cell err | world tol | R | discrete margin | final margin | final viol. | coverage | route | dev | V/P | ms |
|---:|---:|---:|---|---:|---:|---:|---:|---:|---:|---:|---:|:---:|---:|---:|---:|
| 0.5 | 10 | 0.25 | cells | 0.2 | 0.200 | 0.050 | 4 | +0.151 | +0.151 | 0 | 15.4% | true | 0.000 | 14/6 | 29.1 |
| 0.5 | 10 | 0.25 | cells | 1.3 | 1.300 | 0.325 | 4 | +0.151 | +0.311 | 0 | 15.2% | true | 0.177 | 7/3 | 15.5 |
| 1 | 20 | 0.25 | cells | 0.2 | 0.200 | 0.050 | 4 | +0.151 | +0.151 | 0 | 54.4% | true | 0.000 | 14/6 | 232.1 |
| 1 | 20 | 0.25 | cells | 1.3 | 1.300 | 0.325 | 4 | +0.151 | +0.311 | 0 | 54.3% | true | 0.177 | 7/3 | 186.3 |
| 2 | 40 | 0.25 | cells | 0.2 | 0.200 | 0.050 | 4 | +0.151 | +0.151 | 0 | 76.3% | true | 0.000 | 14/6 | 1740.7 |
| 2 | 40 | 0.25 | cells | 1.3 | 1.300 | 0.325 | 4 | +0.151 | +0.311 | 0 | 76.3% | true | 0.177 | 7/3 | 1597.6 |
