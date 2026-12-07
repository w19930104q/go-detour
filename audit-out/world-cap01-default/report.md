# Safety audit results

Margins are dense sampled center clearance to the exact six-edge L boundary minus radius 0.75. Negative means the proposed polygon contains a center whose radius disk leaves the original floor. Coverage is final polygon area divided by exact L area; route means representative centers in both arms belong to one shared-vertex polygon component.

| scale | L | cs | mode | req err | cell err | world tol | R | discrete margin | final margin | final viol. | coverage | route | dev | V/P | ms |
|---:|---:|---:|---|---:|---:|---:|---:|---:|---:|---:|---:|:---:|---:|---:|---:|
| 0.5 | 10 | 0.5 | world | 0.1 | 0.200 | 0.100 | 2 | +0.368 | +0.368 | 0 | 1.5% | false | 0.000 | 6/2 | 12.6 |
| 0.5 | 10 | 0.25 | world | 0.1 | 0.400 | 0.100 | 3 | -0.043 | -0.043 | 15 | 30.1% | true | 0.000 | 12/5 | 22.3 |
| 1 | 20 | 0.5 | world | 0.1 | 0.200 | 0.100 | 2 | +0.368 | +0.368 | 0 | 46.0% | true | 0.000 | 10/4 | 148.3 |
| 1 | 20 | 0.25 | world | 0.1 | 0.400 | 0.100 | 3 | -0.043 | -0.043 | 15 | 62.9% | true | 0.000 | 12/5 | 209.1 |
