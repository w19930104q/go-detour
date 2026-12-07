package main

import (
	"fmt"
	"math"
	"strings"

	"github.com/arl/go-detour/detour"
	"github.com/arl/go-detour/recast"
	"github.com/arl/gogeo/f32/d3"
)

type Platform struct {
	ID string
	X0 float32
	X1 float32
	Z0 float32
	Z1 float32
	Y  float32
}

type Options struct {
	FilterMode       string
	ContourError     float32
	EdgeMaxLen       int32
	DetailSampleDist float32
	DetailSampleErr  float32
	BuildNav         bool
}

func defaultOptions() Options {
	return Options{
		FilterMode:       "chain",
		ContourError:     0.2,
		EdgeMaxLen:       0,
		DetailSampleDist: 1.5,
		DetailSampleErr:  0.2,
		BuildNav:         true,
	}
}

// scenePlatforms returns the exact three-platform scene. The variant controls
// the requested removal controls and single-layer builds used by the explicit
// representation comparison.
func scenePlatforms(variant string) []Platform {
	all := []Platform{
		{ID: "L0", X0: 0, X1: 8, Z0: 0, Z1: 8, Y: 0},
		{ID: "LH", X0: 0, X1: 8, Z0: 0, Z1: 8, Y: 3.2},
		{ID: "M", X0: 8, X1: 16, Z0: 0, Z1: 8, Y: 1.6},
	}
	byID := map[string]Platform{}
	for _, p := range all {
		byID[p.ID] = p
	}

	ids := []string{"L0", "LH", "M"}
	switch variant {
	case "full":
	case "no_high":
		ids = []string{"L0", "M"}
	case "no_low":
		ids = []string{"LH", "M"}
	case "single_L0":
		ids = []string{"L0"}
	case "single_LH":
		ids = []string{"LH"}
	case "single_M":
		ids = []string{"M"}
	default:
		panic("unknown scene variant " + variant)
	}

	out := make([]Platform, 0, len(ids))
	for _, id := range ids {
		out = append(out, byID[id])
	}
	return out
}

func presentIDs(ps []Platform) []string {
	ids := make([]string, 0, len(ps))
	for _, p := range ps {
		ids = append(ids, p.ID)
	}
	return ids
}

// buildGeometry creates one square per platform. Each square is split along
// the XZ min corner (x0,z0) to max corner (x1,z1) diagonal. The index order
// gives both triangles +Y normals.
func buildGeometry(ps []Platform) ([]float32, []int32) {
	verts := make([]float32, 0, len(ps)*4*3)
	tris := make([]int32, 0, len(ps)*2*3)

	for _, p := range ps {
		base := int32(len(verts) / 3)
		verts = append(verts,
			p.X0, p.Y, p.Z0, // 0: XZ minimum
			p.X1, p.Y, p.Z0, // 1
			p.X1, p.Y, p.Z1, // 2: XZ maximum
			p.X0, p.Y, p.Z1, // 3
		)
		// Diagonal 0-2. Triangles [0,2,1] and [0,3,2] face +Y.
		tris = append(tris,
			base+0, base+2, base+1,
			base+0, base+3, base+2,
		)
	}
	return verts, tris
}

func writeOBJ(path string, ps []Platform) error {
	var b strings.Builder
	fmt.Fprintln(&b, "# Platform review scene")
	fmt.Fprintln(&b, "# Each square is split on (xmin,zmin)-(xmax,zmax).")
	for _, p := range ps {
		fmt.Fprintf(&b, "o %s\n", p.ID)
		fmt.Fprintf(&b, "v %g %g %g\n", p.X0, p.Y, p.Z0)
		fmt.Fprintf(&b, "v %g %g %g\n", p.X1, p.Y, p.Z0)
		fmt.Fprintf(&b, "v %g %g %g\n", p.X1, p.Y, p.Z1)
		fmt.Fprintf(&b, "v %g %g %g\n", p.X0, p.Y, p.Z1)
	}
	// OBJ indices are 1-based and restart per object is not needed because
	// vertices were appended globally. Recreate faces by global offsets.
	verts, tris := buildGeometry(ps)
	_ = verts
	for i := int32(0); i < int32(len(tris)/3); i++ {
		fmt.Fprintf(&b, "f %d %d %d\n", tris[i*3]+1, tris[i*3+1]+1, tris[i*3+2]+1)
	}
	return writeFile(path, []byte(b.String()))
}

func vec3FromArray(a [3]float32) d3.Vec3 {
	return d3.Vec3{a[0], a[1], a[2]}
}

func baseConfig() recast.Config {
	return recast.Config{
		Width:  64,
		Height: 32,
		BMin:   [3]float32{0, 0, 0},
		BMax:   [3]float32{16, 6, 8},
		Cs:     0.25,
		Ch:     0.2,

		WalkableSlopeAngle: 45,
		WalkableHeight:     6, // ceil(1.2 / 0.2)
		WalkableClimb:      9, // floor(1.8 / 0.2), exactly nine vertical cells
		WalkableRadius:     0,

		MinRegionArea:   0,
		MergeRegionArea: 0,
		MaxVertsPerPoly: 6,
	}
}

type Stage struct {
	Name      string
	Variant   string
	Options   Options
	Platforms []Platform
	Config    recast.Config
	Context   *recast.BuildContext
	Height    *recast.Heightfield
	Compact   *recast.CompactHeightfield
	Contours  *recast.ContourSet
	PolyMesh  *recast.PolyMesh
	Detail    *recast.PolyMeshDetail
	NavMesh   *detour.NavMesh
	Query     *detour.NavMeshQuery
	Filter    *detour.StandardQueryFilter
	Counts    map[string]int
}

func buildStage(name, variant string, ps []Platform, opt Options) (*Stage, error) {
	cfg := baseConfig()
	cfg.MaxSimplificationError = opt.ContourError
	cfg.MaxEdgeLen = opt.EdgeMaxLen

	ctx := recast.NewBuildContext(false)
	hf := recast.NewHeightfield(cfg.Width, cfg.Height, cfg.BMin[:], cfg.BMax[:], cfg.Cs, cfg.Ch)
	verts, tris := buildGeometry(ps)
	triCount := int32(len(tris) / 3)
	areas := make([]uint8, triCount)

	recast.MarkWalkableTriangles(ctx, cfg.WalkableSlopeAngle, verts, int32(len(verts)/3), tris, triCount, areas)
	if !recast.RasterizeTriangles(ctx, verts, int32(len(verts)/3), tris, areas, triCount, hf, cfg.WalkableClimb) {
		return nil, errString(name + ": rasterization failed")
	}

	counts := map[string]int{
		"raster_walkable_spans": int(hf.GetHeightFieldSpanCount(ctx)),
	}

	if opt.FilterMode != "none" {
		recast.FilterLowHangingWalkableObstacles(ctx, cfg.WalkableClimb, hf)
		counts["after_low_hanging"] = int(hf.GetHeightFieldSpanCount(ctx))
	}
	if opt.FilterMode == "chain" || opt.FilterMode == "no_clearance" {
		recast.FilterLedgeSpans(ctx, cfg.WalkableHeight, cfg.WalkableClimb, hf)
		counts["after_ledge"] = int(hf.GetHeightFieldSpanCount(ctx))
	}
	if opt.FilterMode == "chain" || opt.FilterMode == "no_ledge" {
		recast.FilterWalkableLowHeightSpans(ctx, cfg.WalkableHeight, hf)
		counts["after_low_height"] = int(hf.GetHeightFieldSpanCount(ctx))
	}

	chf := &recast.CompactHeightfield{}
	if !recast.BuildCompactHeightfield(ctx, cfg.WalkableHeight, cfg.WalkableClimb, hf, chf) {
		return nil, errString(name + ": compact heightfield failed")
	}
	if !recast.ErodeWalkableArea(ctx, cfg.WalkableRadius, chf) {
		return nil, errString(name + ": erosion failed")
	}
	if !recast.BuildRegionsMonotone(ctx, chf, 0, cfg.MinRegionArea, cfg.MergeRegionArea) {
		return nil, errString(name + ": monotone regions failed")
	}

	cset := &recast.ContourSet{}
	if !recast.BuildContours(ctx, chf, cfg.MaxSimplificationError, cfg.MaxEdgeLen, cset, recast.ContourTessWallEdges) {
		return nil, errString(name + ": contours failed")
	}
	pm, ok := recast.BuildPolyMesh(ctx, cset, cfg.MaxVertsPerPoly)
	if !ok {
		return nil, errString(name + ": polymesh failed")
	}
	dm, ok := recast.BuildPolyMeshDetail(ctx, pm, chf, opt.DetailSampleDist, opt.DetailSampleErr)
	if !ok {
		return nil, errString(name + ": detail mesh failed")
	}

	st := &Stage{
		Name:      name,
		Variant:   variant,
		Options:   opt,
		Platforms: ps,
		Config:    cfg,
		Context:   ctx,
		Height:    hf,
		Compact:   chf,
		Contours:  cset,
		PolyMesh:  pm,
		Detail:    dm,
		Counts:    counts,
	}

	if opt.BuildNav {
		flags := make([]uint16, pm.NPolys)
		areasOut := make([]uint8, pm.NPolys)
		for i := range flags {
			flags[i] = 1
			areasOut[i] = 0
		}
		params := detour.NavMeshCreateParams{
			Verts: pm.Verts, VertCount: pm.NVerts, Polys: pm.Polys,
			PolyAreas: areasOut, PolyFlags: flags, PolyCount: pm.NPolys, Nvp: pm.Nvp,
			DetailMeshes: dm.Meshes, DetailVerts: dm.Verts, DetailVertsCount: dm.NVerts,
			DetailTris: dm.Tris, DetailTriCount: dm.NTris,
			WalkableHeight: 1.2, WalkableRadius: 0, WalkableClimb: 1.8,
			BMin: pm.BMin, BMax: pm.BMax, Cs: pm.Cs, Ch: pm.Ch, BuildBvTree: true,
		}
		data, err := detour.CreateNavMeshData(&params)
		if err != nil {
			return nil, errString(name + ": create detour data: " + err.Error())
		}
		var nav detour.NavMesh
		if status := nav.InitForSingleTile(data, 0); detour.StatusFailed(status) {
			return nil, errString(name + ": init detour: " + status.Error())
		}
		status, query := detour.NewNavMeshQuery(&nav, 4096)
		if detour.StatusFailed(status) {
			return nil, errString(name + ": query init: " + status.Error())
		}
		st.NavMesh = &nav
		st.Query = query
		st.Filter = detour.NewStandardQueryFilter()
	}

	return st, nil
}

func centerFor(id string) d3.Vec3 {
	switch id {
	case "L0":
		return d3.Vec3{4, 0, 4}
	case "LH":
		return d3.Vec3{4, 3.2, 4}
	case "M":
		return d3.Vec3{12, 1.6, 4}
	default:
		return d3.Vec3{0, 0, 0}
	}
}

func quantizedSurfaceY(st *Stage, id string) float32 {
	// The rasterizer expands an exact horizontal grid plane by one vertical
	// cell and CompactSpan.Y stores the top of that snapped span. The observed
	// grid Y values are 1, 9 and 17 for y=0, 1.6 and 3.2.
	expected := map[string]int32{"L0": 1, "M": 9, "LH": 17}[id]
	return st.Config.BMin[1] + float32(expected)*st.Config.Ch
}

func abs32(x float32) float32 {
	if x < 0 {
		return -x
	}
	return x
}

func roundInt(x float32) int32 {
	return int32(math.Round(float64(x)))
}
