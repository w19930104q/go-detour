# Safety audit results

Margins are dense sampled center clearance to the exact six-edge L boundary minus radius 0.75. Negative means the proposed polygon contains a center whose radius disk leaves the original floor. Coverage is final polygon area divided by exact L area; route means representative centers in both arms belong to one shared-vertex polygon component.

| scale | L | cs | mode | req err | cell err | world tol | R | discrete margin | final margin | final viol. | coverage | route | dev | V/P | ms |
|---:|---:|---:|---|---:|---:|---:|---:|---:|---:|---:|---:|:---:|---:|---:|---:|
| 1 | 20 | 0.5 | cells | 0.2 | 0.200 | 0.100 | 2 | +0.368 | +0.368 | 0 | 46.0% | true | 0.000 | 10/4 | 1799.3 |
| 1 | 20 | 0.5 | cells | 1.3 | 1.300 | 0.650 | 2 | +0.368 | +0.664 | 0 | 45.8% | true | 0.354 | 7/3 | 1755.2 |
| 1 | 20 | 0.5 | cells | 3 | 3.000 | 1.500 | 2 | +0.368 | -0.144 | 8726 | 49.0% | true | 0.926 | 6/2 | 1698.0 |
| 1 | 20 | 0.5 | cells | 6 | 6.000 | 3.000 | 2 | +0.368 | +0.143 | 0 | 29.2% | true | 2.923 | 4/2 | 1555.4 |
| 1 | 20 | 0.25 | cells | 0.2 | 0.200 | 0.050 | 3 | -0.043 | -0.043 | 121 | 62.9% | true | 0.000 | 12/5 | 3245.3 |
| 1 | 20 | 0.25 | cells | 1.3 | 1.300 | 0.325 | 3 | -0.043 | +0.134 | 0 | 62.9% | true | 0.177 | 7/3 | 3239.6 |
| 1 | 20 | 0.25 | cells | 3 | 3.000 | 0.750 | 3 | -0.043 | -0.447 | 87359 | 65.3% | true | 0.709 | 6/2 | 3257.4 |
| 1 | 20 | 0.25 | cells | 6 | 6.000 | 1.500 | 3 | -0.043 | -0.447 | 87359 | 65.3% | true | 0.709 | 6/2 | 3320.2 |
