package main

import (
	"encoding/csv"
	"encoding/json"
	"flag"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/arl/go-detour/recast"
)

const (
	agentHeight  = 2.0
	agentClimb   = 0.4
	agentRadius  = 0.75
	cellHeight   = 0.2
	slopeDeg     = 45.0
	maxPolyVerts = 6
)

type Vec2 struct {
	X float64 `json:"x"`
	Z float64 `json:"z"`
}

type Segment struct {
	Name string
	A    Vec2
	B    Vec2
}

type Polygon struct {
	Case   string  `json:"case,omitempty"`
	Name   string  `json:"name"`
	Layer  string  `json:"layer"`
	Points []Vec2  `json:"points"`
	Area   float64 `json:"area"`
}

type SafetyReport struct {
	Valid                bool    `json:"valid"`
	Samples              int     `json:"samples"`
	MinSignedDistance    float64 `json:"min_signed_distance"`
	MinRadiusMargin      float64 `json:"min_radius_margin"`
	WorstPoint           Vec2    `json:"worst_point"`
	OutsideSamples       int     `json:"outside_samples"`
	MaxOutsideDepth      float64 `json:"max_outside_depth"`
	ViolationSamples     int     `json:"violation_samples"`
	SamplingStep         float64 `json:"sampling_step"`
	ExactVertexMinMargin float64 `json:"exact_vertex_min_margin"`
}

type LayerReport struct {
	Polygons        int          `json:"polygons"`
	Vertices        int          `json:"vertices"`
	Area            float64      `json:"area"`
	OuterEdges      int          `json:"outer_edges"`
	Safety          SafetyReport `json:"safety"`
	MaxDeviation    float64      `json:"max_deviation_from_raw"`
	RawPointCount   int          `json:"raw_point_count"`
	FinalPointCount int          `json:"final_point_count"`
}

type Counts struct {
	GridCells          int32  `json:"grid_cells"`
	RasterNonEmpty     int    `json:"raster_nonempty_cells"`
	CompactSpansBefore int32  `json:"compact_spans_before_erode"`
	WalkableAfterErode int    `json:"walkable_spans_after_erode"`
	Regions            uint16 `json:"regions"`
	Contours           int32  `json:"contours"`
	RawContourPoints   int32  `json:"raw_contour_points"`
	SimplifiedPoints   int32  `json:"simplified_contour_points"`
	PolyVertices       int32  `json:"poly_vertices"`
	Polys              int32  `json:"polys"`
	MaxPolyVertCount   int    `json:"max_poly_vert_count"`
}

type CoverageReport struct {
	OriginalArea       float64 `json:"original_floor_area"`
	ExactSafeArea      float64 `json:"exact_radius_safe_center_area"`
	DiscreteAreaRatio  float64 `json:"discrete_area_ratio_of_original"`
	FinalAreaRatio     float64 `json:"final_area_ratio_of_original"`
	FinalSafeAreaRatio float64 `json:"final_area_ratio_of_exact_safe_domain"`
	Components         int     `json:"final_polygon_components"`
	StartPoint         Vec2    `json:"arm_start"`
	GoalPoint          Vec2    `json:"arm_goal"`
	StartCovered       bool    `json:"start_covered"`
	GoalCovered        bool    `json:"goal_covered"`
	RouteConnected     bool    `json:"route_connected_across_l"`
	StartPolygon       int     `json:"start_polygon,omitempty"`
	GoalPolygon        int     `json:"goal_polygon,omitempty"`
}
type CaseResult struct {
	Scale             float64            `json:"scale"`
	LevelL            float64            `json:"level_l"`
	ArmWidth          float64            `json:"arm_width"`
	CellSize          float64            `json:"cell_size"`
	ErrorMode         string             `json:"error_mode"`
	RequestedError    float64            `json:"requested_error"`
	ErrorCellValue    float64            `json:"error_cell_value_passed"`
	ContourErrorWorld float64            `json:"contour_error_world_tolerance"`
	RadiusCells       int32              `json:"radius_cells_ceil"`
	GridRadiusBudget  float64            `json:"grid_radius_budget_world"`
	RadiusPadWorld    float64            `json:"radius_pad_world"`
	RadiusExtraCells  int                `json:"radius_extra_cells"`
	BuildOK           bool               `json:"build_ok"`
	Error             string             `json:"error,omitempty"`
	ElapsedMS         float64            `json:"elapsed_ms"`
	TimingsMS         map[string]float64 `json:"timings_ms"`
	Counts            Counts             `json:"counts"`
	Coverage          CoverageReport     `json:"coverage"`
	Discrete          LayerReport        `json:"discrete"`
	Final             LayerReport        `json:"final"`
	InnerCorner       Vec2               `json:"inner_corner"`
}

type AuditOutput struct {
	GeneratedAt string                 `json:"generated_at"`
	Parameters  map[string]interface{} `json:"parameters"`
	Cases       []CaseResult           `json:"cases"`
	Polygons    []Polygon              `json:"polygons,omitempty"`
}

func main() {
	outDir := flag.String("out", "audit-out", "directory for JSON/CSV/Markdown outputs")
	scalesFlag := flag.String("scales", "0.25,0.5,1,2", "comma-separated uniform XZ scales")
	cellsFlag := flag.String("cells", "0.5,0.25", "comma-separated horizontal cell sizes")
	errorsFlag := flag.String("errors", "0.2,1.3,3,6", "comma-separated contour errors in this port's cell units")
	errorUnitsFlag := flag.String("error-units", "cells", "contour error semantics: cells or world")
	radiusPadFlag := flag.Float64("radius-pad", 0, "extra world padding added to agent radius before ceil(r/cs)")
	radiusExtraFlag := flag.Int("radius-extra-cells", 0, "extra erosion cells after ceil(r/cs)")
	stepFlag := flag.Float64("verify-step", 0.0, "verification grid step; 0 selects scale-adaptive step")
	exportPolys := flag.Bool("export-polygons", true, "export all extracted polygons to layers.json")
	flag.Parse()

	scales := parseFloats(*scalesFlag)
	cellSizes := parseFloats(*cellsFlag)
	errors := parseFloats(*errorsFlag)
	if *errorUnitsFlag != "cells" && *errorUnitsFlag != "world" {
		fatal("error-units must be cells or world")
	}
	if len(scales) == 0 || len(cellSizes) == 0 || len(errors) == 0 {
		fatal("scales, cells and errors must contain values")
	}

	if err := os.MkdirAll(*outDir, 0o755); err != nil {
		fatal(err.Error())
	}

	var results []CaseResult
	var exported []Polygon
	for _, scale := range scales {
		level := makeLevel(scale)
		for _, cs := range cellSizes {
			for _, e := range errors {
				res, layers := runCase(level, cs, e, *stepFlag, *errorUnitsFlag, *radiusPadFlag, *radiusExtraFlag)
				results = append(results, res)
				if *exportPolys && res.BuildOK {
					caseName := fmt.Sprintf("s%g_cs%g_e%g", scale, cs, e)
					for i := range layers {
						layers[i].Case = caseName
					}
					exported = append(exported, layers...)
				}
				fmt.Printf("scale=%-4g cs=%-4g reqErr=%-3g cellErr=%-6g ok=%-t finalMargin=%9s discreteMargin=%9s cov=%5.1f%% route=%-5t verts=%3d polys=%3d ms=%8.1f\n",
					scale, cs, e, res.ErrorCellValue, res.BuildOK,
					marginText(res.Final.Safety), marginText(res.Discrete.Safety),
					res.Coverage.FinalAreaRatio*100, res.Coverage.RouteConnected,
					res.Counts.PolyVertices, res.Counts.Polys, res.ElapsedMS)
			}
		}
	}

	out := AuditOutput{
		GeneratedAt: time.Now().UTC().Format(time.RFC3339),
		Parameters: map[string]interface{}{
			"agent_height":       agentHeight,
			"agent_climb":        agentClimb,
			"agent_radius":       agentRadius,
			"cell_height":        cellHeight,
			"slope_degrees":      slopeDeg,
			"region_min_area":    0,
			"region_merge_area":  0,
			"max_edge_len_cells": 0,
			"max_verts_per_poly": maxPolyVerts,
			"partition":          "monotone",
			"contour_error_semantics": map[string]interface{}{
				"mode":             *errorUnitsFlag,
				"note":             "The simplifier compares squared integer-cell distance; cells mode passes CLI values directly. World mode converts requested meters to cell units by dividing by cs.",
				"requested_values": errors,
				"cell_sizes":       cellSizes,
				"scales":           scales,
				"verify_step":      *stepFlag,
			},
			"verify_step_override": *stepFlag,
			"radius_pad_world":     *radiusPadFlag,
			"radius_extra_cells":   *radiusExtraFlag,
		},
		Cases:    results,
		Polygons: exported,
	}

	if *exportPolys {
		writeJSON(filepath.Join(*outDir, "layers.json"), exported)
	}
	writeJSON(filepath.Join(*outDir, "results.json"), out)
	writeCSV(filepath.Join(*outDir, "results.csv"), results)
	writeMarkdown(filepath.Join(*outDir, "report.md"), results)
	fmt.Printf("wrote %s\n", *outDir)
}

func makeLevel(scale float64) Level {
	return Level{Name: fmt.Sprintf("L%g", 20*scale), Scale: scale, L: 20 * scale, W: 6 * scale}
}

type Level struct {
	Name  string
	Scale float64
	L     float64
	W     float64
}

func runCase(level Level, cs, requestedError, stepOverride float64, errorUnits string, radiusPad float64, radiusExtraCells int) (res CaseResult, layers []Polygon) {
	start := time.Now()
	res.Scale = level.Scale
	res.LevelL = level.L
	res.ArmWidth = level.W
	res.CellSize = cs
	res.ErrorMode = errorUnits
	res.RequestedError = requestedError
	cellError := requestedError
	if errorUnits == "world" {
		cellError = requestedError / cs
	}
	res.ErrorCellValue = cellError
	res.ContourErrorWorld = cellError * cs
	res.RadiusPadWorld = radiusPad
	res.RadiusExtraCells = radiusExtraCells
	effectiveRadius := agentRadius + radiusPad
	res.RadiusCells = int32(math.Ceil(effectiveRadius/cs)) + int32(radiusExtraCells)
	res.GridRadiusBudget = float64(res.RadiusCells) * cs
	res.InnerCorner = Vec2{X: level.L - level.W, Z: level.W}
	res.TimingsMS = map[string]float64{}
	defer func() { res.ElapsedMS = float64(time.Since(start).Microseconds()) / 1000.0 }()

	ctx := recast.NewBuildContext(true)
	verts, tris := buildGeometry(level)
	nv := int32(len(verts) / 3)
	nt := int32(len(tris) / 3)
	areas := make([]uint8, nt)
	recast.MarkWalkableTriangles(ctx, float32(slopeDeg), verts, nv, tris, nt, areas)

	cfg := recast.Config{
		Cs:                     float32(cs),
		Ch:                     float32(cellHeight),
		WalkableSlopeAngle:     float32(slopeDeg),
		WalkableHeight:         int32(math.Ceil(agentHeight / cellHeight)),
		WalkableClimb:          int32(math.Floor(agentClimb / cellHeight)),
		WalkableRadius:         res.RadiusCells,
		MaxEdgeLen:             0,
		MaxSimplificationError: float32(cellError),
		MinRegionArea:          0,
		MergeRegionArea:        0,
		MaxVertsPerPoly:        maxPolyVerts,
	}
	cfg.BMin = [3]float32{0, 0, 0}
	cfg.BMax = [3]float32{float32(level.L), 6, float32(level.L)}
	cfg.Width, cfg.Height = recast.CalcGridSize(cfg.BMin[:], cfg.BMax[:], cfg.Cs)
	res.Counts.GridCells = cfg.Width * cfg.Height

	hf := recast.NewHeightfield(cfg.Width, cfg.Height, cfg.BMin[:], cfg.BMax[:], cfg.Cs, cfg.Ch)
	if !recast.RasterizeTriangles(ctx, verts, nv, tris, areas, nt, hf, cfg.WalkableClimb) {
		res.BuildOK = false
		res.Error = "rasterize failed"
		return res, nil
	}
	res.Counts.RasterNonEmpty = countNonEmptyCells(hf)

	recast.FilterLowHangingWalkableObstacles(ctx, cfg.WalkableClimb, hf)
	recast.FilterLedgeSpans(ctx, cfg.WalkableHeight, cfg.WalkableClimb, hf)
	recast.FilterWalkableLowHeightSpans(ctx, cfg.WalkableHeight, hf)

	chf := &recast.CompactHeightfield{}
	if !recast.BuildCompactHeightfield(ctx, cfg.WalkableHeight, cfg.WalkableClimb, hf, chf) {
		res.BuildOK = false
		res.Error = "compact failed"
		return res, nil
	}
	res.Counts.CompactSpansBefore = chf.SpanCount
	if !recast.ErodeWalkableArea(ctx, cfg.WalkableRadius, chf) {
		res.BuildOK = false
		res.Error = "erode failed"
		return res, nil
	}
	for _, a := range chf.Areas {
		if a != 0 {
			res.Counts.WalkableAfterErode++
		}
	}
	if !recast.BuildRegionsMonotone(ctx, chf, 0, cfg.MinRegionArea, cfg.MergeRegionArea) {
		res.BuildOK = false
		res.Error = "monotone partition failed"
		return res, nil
	}
	res.Counts.Regions = chf.MaxRegions

	cset := &recast.ContourSet{}
	if !recast.BuildContours(ctx, chf, cfg.MaxSimplificationError, cfg.MaxEdgeLen, cset, recast.ContourTessWallEdges) {
		res.BuildOK = false
		res.Error = "contour failed"
		return res, nil
	}
	res.Counts.Contours = cset.NConts
	for i := int32(0); i < cset.NConts; i++ {
		res.Counts.RawContourPoints += cset.Conts[i].NRVerts
		res.Counts.SimplifiedPoints += cset.Conts[i].NVerts
	}

	pmesh, ok := recast.BuildPolyMesh(ctx, cset, cfg.MaxVertsPerPoly)
	if !ok || pmesh == nil {
		res.BuildOK = false
		res.Error = "polymesh failed"
		return res, nil
	}
	res.Counts.PolyVertices = pmesh.NVerts
	res.Counts.Polys = pmesh.NPolys
	for i := int32(0); i < pmesh.NPolys; i++ {
		n := 0
		p := pmesh.Polys[i*pmesh.Nvp*2:]
		for j := int32(0); j < pmesh.Nvp; j++ {
			if p[j] == 0xffff {
				break
			}
			n++
		}
		if n > res.Counts.MaxPolyVertCount {
			res.Counts.MaxPolyVertCount = n
		}
	}

	boundary := originalBoundary(level)
	originalPoly := boundaryPolygon(boundary)
	step := stepOverride
	if step <= 0 {
		step = math.Min(0.05, math.Max(0.01, 0.025*level.Scale))
	}

	rawPolys := contourRawPolygons(cset)
	simplePolys := contourSimplifiedPolygons(cset)
	meshPolys := pmeshPolygons(pmesh)

	res.Discrete = analyzeLayer("discrete", rawPolys, originalPoly, boundary, agentRadius, step)
	res.Final = analyzeLayer("final", meshPolys, originalPoly, boundary, agentRadius, step)
	res.Discrete.OuterEdges = len(outerBoundarySegments(rawPolys))
	originalArea := level.L*level.W + level.W*(level.L-level.W)
	res.Coverage = computeCoverage(level, pmesh, meshPolys, originalArea, res.Discrete.Area, res.Final.Area)

	// The simplified contour is the source of the pmesh union. Measure raw
	// boundary vertices against the final outer boundary, not internal
	// triangulation edges.
	finalOuter := outerBoundarySegments(meshPolys)
	res.Final.OuterEdges = len(finalOuter)
	res.Final.MaxDeviation = maxRawToSegments(rawPolys, finalOuter)
	res.Discrete.MaxDeviation = 0
	layers = append(layers, rawPolys...)
	layers = append(layers, simplePolys...)
	layers = append(layers, meshPolys...)

	res.BuildOK = pmesh.NPolys > 0 && res.Final.Safety.Valid
	if pmesh.NPolys == 0 {
		res.Error = "pipeline produced no final polygons"
	}
	for _, label := range []recast.TimerLabel{
		recast.TimerRasterizeTriangles, recast.TimerBuildCompactHeightfield,
		recast.TimerErodeArea, recast.TimerBuildRegions, recast.TimerBuildContours,
		recast.TimerBuildContoursTrace, recast.TimerBuildContoursSimplify,
		recast.TimerBuildPolymesh,
	} {
		d := ctx.AccumulatedTime(label)
		res.TimingsMS[timerName(label)] = float64(d.Microseconds()) / 1000.0
	}
	return res, layers
}

func buildGeometry(level Level) ([]float32, []int32) {
	L, W := level.L, level.W
	a := L - W
	// Eight shared-looking corners; duplicate coordinates are harmless and keep
	// the four prescribed triangles explicit.
	v := []float32{
		0, 0, 0, // 0 A min
		float32(L), 0, float32(W), // 1 A max diagonal end
		float32(L), 0, 0, // 2 A max-x/min-z
		0, 0, float32(W), // 3 A min-x/max-z
		float32(a), 0, float32(W), // 4 B min
		float32(L), 0, float32(L), // 5 B max
		float32(L), 0, float32(W), // 6 B max-x/min-z
		float32(a), 0, float32(L), // 7 B min-x/max-z
	}
	tris := []int32{
		0, 1, 2, // rectangle A, diagonal 0-1, upward normal
		0, 3, 1,
		4, 5, 6, // rectangle B, diagonal 4-5, upward normal
		4, 7, 5,
	}
	return v, tris
}

func originalBoundary(level Level) []Segment {
	L, W, a := level.L, level.W, level.L-level.W
	return []Segment{
		{Name: "outer-z0", A: Vec2{0, 0}, B: Vec2{L, 0}},
		{Name: "outer-xL", A: Vec2{L, 0}, B: Vec2{L, L}},
		{Name: "outer-zL", A: Vec2{L, L}, B: Vec2{a, L}},
		{Name: "inner-x-a", A: Vec2{a, L}, B: Vec2{a, W}},
		{Name: "inner-z-W", A: Vec2{a, W}, B: Vec2{0, W}},
		{Name: "outer-x0", A: Vec2{0, W}, B: Vec2{0, 0}},
	}
}

func countNonEmptyCells(hf *recast.Heightfield) int {
	n := 0
	for x := int32(0); x < hf.Width; x++ {
		for z := int32(0); z < hf.Height; z++ {
			if hf.Spans[x+z*hf.Width] != nil {
				n++
			}
		}
	}
	return n
}

func contourRawPolygons(cset *recast.ContourSet) []Polygon {
	var out []Polygon
	for i := int32(0); i < cset.NConts; i++ {
		c := &cset.Conts[i]
		pts := make([]Vec2, c.NRVerts)
		for j := int32(0); j < c.NRVerts; j++ {
			q := c.RVerts[j*4:]
			pts[j] = Vec2{
				X: float64(cset.BMin[0]) + float64(q[0])*float64(cset.Cs),
				Z: float64(cset.BMin[2]) + float64(q[2])*float64(cset.Cs),
			}
		}
		out = append(out, Polygon{Name: fmt.Sprintf("raw-region-%d", c.Reg), Layer: "discrete", Points: pts, Area: polygonArea(pts)})
	}
	return out
}

func contourSimplifiedPolygons(cset *recast.ContourSet) []Polygon {
	var out []Polygon
	for i := int32(0); i < cset.NConts; i++ {
		c := &cset.Conts[i]
		pts := make([]Vec2, c.NVerts)
		for j := int32(0); j < c.NVerts; j++ {
			q := c.Verts[j*4:]
			pts[j] = Vec2{
				X: float64(cset.BMin[0]) + float64(q[0])*float64(cset.Cs),
				Z: float64(cset.BMin[2]) + float64(q[2])*float64(cset.Cs),
			}
		}
		out = append(out, Polygon{Name: fmt.Sprintf("simplified-region-%d", c.Reg), Layer: "final-contour", Points: pts, Area: polygonArea(pts)})
	}
	return out
}

func pmeshPolygons(pm *recast.PolyMesh) []Polygon {
	var out []Polygon
	for i := int32(0); i < pm.NPolys; i++ {
		p := pm.Polys[i*pm.Nvp*2:]
		var ids []int32
		for j := int32(0); j < pm.Nvp; j++ {
			if p[j] == 0xffff {
				break
			}
			ids = append(ids, int32(p[j]))
		}
		pts := make([]Vec2, len(ids))
		for j, id := range ids {
			v := pm.Verts[id*3:]
			pts[j] = Vec2{
				X: float64(pm.BMin[0]) + float64(v[0])*float64(pm.Cs),
				Z: float64(pm.BMin[2]) + float64(v[2])*float64(pm.Cs),
			}
		}
		out = append(out, Polygon{Name: fmt.Sprintf("poly-%d", i), Layer: "final", Points: pts, Area: polygonArea(pts)})
	}
	return out
}

func outerBoundarySegments(polys []Polygon) []Segment {
	type edgeKey struct{ a, b Vec2 }
	count := map[edgeKey]int{}
	var edges []Segment
	for _, poly := range polys {
		n := len(poly.Points)
		for i := 0; i < n; i++ {
			a := poly.Points[i]
			b := poly.Points[(i+1)%n]
			k := edgeKey{a: canonicalVec(a), b: canonicalVec(b)}
			if k.a != a {
				k = edgeKey{a: canonicalVec(b), b: canonicalVec(a)}
			}
			count[k]++
			edges = append(edges, Segment{A: a, B: b})
		}
	}
	var outer []Segment
	for e, n := range count {
		if n == 1 {
			outer = append(outer, Segment{A: e.a, B: e.b})
		}
	}
	sort.Slice(outer, func(i, j int) bool {
		if outer[i].A.X != outer[j].A.X {
			return outer[i].A.X < outer[j].A.X
		}
		return outer[i].A.Z < outer[j].A.Z
	})
	return outer
}

func canonicalVec(v Vec2) Vec2 {
	return Vec2{X: math.Round(v.X*1e6) / 1e6, Z: math.Round(v.Z*1e6) / 1e6}
}

func analyzeLayer(layer string, polys []Polygon, originalPoly []Vec2, boundary []Segment, radius, step float64) LayerReport {
	rep := LayerReport{Polygons: len(polys), Safety: checkPolygons(polys, boundary, originalPoly, radius, step)}
	for _, p := range polys {
		rep.Area += math.Abs(p.Area)
		rep.Vertices += len(p.Points)
	}
	_ = layer
	return rep
}

func checkPolygons(polys []Polygon, boundary []Segment, originalPoly []Vec2, radius, step float64) SafetyReport {
	r := SafetyReport{MinRadiusMargin: math.Inf(1), MinSignedDistance: math.Inf(1), SamplingStep: step}
	vertexMin := math.Inf(1)
	for _, poly := range polys {
		if len(poly.Points) < 3 {
			continue
		}
		for _, p := range poly.Points {
			sd := signedDistanceToFloor(p, boundary, originalPoly)
			vertexMin = math.Min(vertexMin, sd-radius)
			recordPoint(&r, p, sd, radius)
		}
		// Dense edge samples.
		for i := 0; i < len(poly.Points); i++ {
			a := poly.Points[i]
			b := poly.Points[(i+1)%len(poly.Points)]
			n := int(math.Ceil(distanceVec(a, b) / (step / 2)))
			for k := 1; k < n; k++ {
				t := float64(k) / float64(n)
				p := Vec2{X: a.X + (b.X-a.X)*t, Z: a.Z + (b.Z-a.Z)*t}
				sd := signedDistanceToFloor(p, boundary, originalPoly)
				recordPoint(&r, p, sd, radius)
			}
		}
		// Interior lattice samples.
		minX, maxX := poly.Points[0].X, poly.Points[0].X
		minZ, maxZ := poly.Points[0].Z, poly.Points[0].Z
		for _, p := range poly.Points {
			minX = math.Min(minX, p.X)
			maxX = math.Max(maxX, p.X)
			minZ = math.Min(minZ, p.Z)
			maxZ = math.Max(maxZ, p.Z)
		}
		for x := minX + step/2; x < maxX; x += step {
			for z := minZ + step/2; z < maxZ; z += step {
				p := Vec2{X: x, Z: z}
				if !pointInPolygon(p, poly.Points) {
					continue
				}
				sd := signedDistanceToFloor(p, boundary, originalPoly)
				recordPoint(&r, p, sd, radius)
			}
		}
	}
	r.ExactVertexMinMargin = vertexMin
	if math.IsInf(r.MinRadiusMargin, 1) {
		r.MinRadiusMargin = 0
		r.MinSignedDistance = 0
	}
	r.Valid = r.Samples > 0
	if !r.Valid {
		r.ExactVertexMinMargin = 0
	}
	return r
}

func marginText(r SafetyReport) string {
	if !r.Valid {
		return "NA"
	}
	return fmt.Sprintf("%+.3f", r.MinRadiusMargin)
}

func computeCoverage(level Level, pm *recast.PolyMesh, polys []Polygon, originalArea, discreteArea, finalArea float64) CoverageReport {
	safeArea := exactSafeCenterArea(level, agentRadius)
	cov := CoverageReport{
		OriginalArea:       originalArea,
		ExactSafeArea:      safeArea,
		DiscreteAreaRatio:  safeRatio(discreteArea, originalArea),
		FinalAreaRatio:     safeRatio(finalArea, originalArea),
		FinalSafeAreaRatio: safeRatio(finalArea, safeArea),
		StartPoint:         Vec2{X: level.L * 0.5, Z: level.W * 0.5},
		GoalPoint:          Vec2{X: level.L - level.W/2, Z: (level.L + level.W) / 2},
		StartPolygon:       -1,
		GoalPolygon:        -1,
	}

	parent := make([]int, pm.NPolys)
	for i := range parent {
		parent[i] = int(i)
	}
	var find func(int) int
	find = func(x int) int {
		if parent[x] != x {
			parent[x] = find(parent[x])
		}
		return parent[x]
	}
	union := func(a, b int) {
		ra, rb := find(a), find(b)
		if ra != rb {
			parent[rb] = ra
		}
	}
	vertexOwner := make(map[uint16]int)
	for i := int32(0); i < pm.NPolys; i++ {
		p := pm.Polys[i*pm.Nvp*2:]
		for j := int32(0); j < pm.Nvp; j++ {
			id := p[j]
			if id == 0xffff {
				break
			}
			if owner, ok := vertexOwner[id]; ok {
				union(int(i), owner)
			} else {
				vertexOwner[id] = int(i)
			}
		}
	}
	roots := map[int]bool{}
	for i := int32(0); i < pm.NPolys; i++ {
		roots[find(int(i))] = true
	}
	cov.Components = len(roots)

	for i, poly := range polys {
		if len(poly.Points) < 3 {
			continue
		}
		if !cov.StartCovered && pointInPolygon(cov.StartPoint, poly.Points) {
			cov.StartCovered = true
			cov.StartPolygon = i
		}
		if !cov.GoalCovered && pointInPolygon(cov.GoalPoint, poly.Points) {
			cov.GoalCovered = true
			cov.GoalPolygon = i
		}
	}
	if cov.StartCovered && cov.GoalCovered && cov.StartPolygon >= 0 && cov.GoalPolygon >= 0 {
		cov.RouteConnected = find(cov.StartPolygon) == find(cov.GoalPolygon)
	}
	return cov
}

var safeAreaCache = map[string]float64{}

func exactSafeCenterArea(level Level, radius float64) float64 {
	key := fmt.Sprintf("%g-%g-%g", level.L, level.W, radius)
	if area, ok := safeAreaCache[key]; ok {
		return area
	}
	boundary := originalBoundary(level)
	originalPoly := boundaryPolygon(boundary)
	step := 0.02
	if level.L > 40 {
		step = 0.05
	}
	count := 0
	for x := step / 2; x < level.L; x += step {
		for z := step / 2; z < level.L; z += step {
			p := Vec2{X: x, Z: z}
			if !pointInPolygon(p, originalPoly) {
				continue
			}
			d := math.Inf(1)
			for _, seg := range boundary {
				d = math.Min(d, distancePointSegment(p, seg.A, seg.B))
			}
			if d >= radius-1e-9 {
				count++
			}
		}
	}
	area := float64(count) * step * step
	safeAreaCache[key] = area
	return area
}

func safeRatio(a, b float64) float64 {
	if b <= 0 {
		return 0
	}
	return a / b
}

func recordPoint(r *SafetyReport, p Vec2, signedDist, radius float64) {
	r.Samples++
	margin := signedDist - radius
	if margin < r.MinRadiusMargin {
		r.MinRadiusMargin = margin
		r.WorstPoint = p
		r.MinSignedDistance = signedDist
	}
	if signedDist < 0 {
		r.OutsideSamples++
		r.MaxOutsideDepth = math.Max(r.MaxOutsideDepth, -signedDist)
	}
	if margin < -1e-7 {
		r.ViolationSamples++
	}
}

func signedDistanceToFloor(p Vec2, boundary []Segment, originalPoly []Vec2) float64 {
	inside := pointInPolygon(p, originalPoly)
	d := math.Inf(1)
	for _, s := range boundary {
		d = math.Min(d, distancePointSegment(p, s.A, s.B))
	}
	if inside {
		return d
	}
	return -d
}

func boundaryPolygon(segs []Segment) []Vec2 {
	// Original boundary is stored in ordered traversal. Return endpoints in
	// order by taking each segment's A.
	out := make([]Vec2, len(segs))
	for i, s := range segs {
		out[i] = s.A
	}
	return out
}

func pointInPolygon(p Vec2, poly []Vec2) bool {
	inside := false
	n := len(poly)
	for i, j := 0, n-1; i < n; j, i = i, i+1 {
		a := poly[j]
		b := poly[i]
		if (a.Z > p.Z) != (b.Z > p.Z) {
			xCross := a.X + (p.Z-a.Z)*(b.X-a.X)/(b.Z-a.Z)
			if p.X < xCross {
				inside = !inside
			}
		}
	}
	return inside
}

func distancePointSegment(p, a, b Vec2) float64 {
	vx, vz := b.X-a.X, b.Z-a.Z
	wx, wz := p.X-a.X, p.Z-a.Z
	len2 := vx*vx + vz*vz
	t := 0.0
	if len2 > 0 {
		t = (wx*vx + wz*vz) / len2
		t = math.Max(0, math.Min(1, t))
	}
	q := Vec2{X: a.X + t*vx, Z: a.Z + t*vz}
	return distanceVec(p, q)
}

func distanceVec(a, b Vec2) float64 {
	return math.Hypot(a.X-b.X, a.Z-b.Z)
}

func polygonArea(p []Vec2) float64 {
	if len(p) < 3 {
		return 0
	}
	s := 0.0
	for i := range p {
		j := (i + 1) % len(p)
		s += p[i].X*p[j].Z - p[j].X*p[i].Z
	}
	return s / 2
}

func maxRawToSegments(rawPolys []Polygon, segs []Segment) float64 {
	m := 0.0
	for _, rp := range rawPolys {
		for _, p := range rp.Points {
			d := math.Inf(1)
			for _, s := range segs {
				d = math.Min(d, distancePointSegment(p, s.A, s.B))
			}
			m = math.Max(m, d)
		}
	}
	return m
}

func parseFloats(s string) []float64 {
	parts := strings.Split(s, ",")
	out := make([]float64, 0, len(parts))
	for _, p := range parts {
		p = strings.TrimSpace(p)
		if p == "" {
			continue
		}
		v, err := strconv.ParseFloat(p, 64)
		if err != nil {
			fatalf("invalid number %q: %v", p, err)
		}
		out = append(out, v)
	}
	return out
}

func timerName(label recast.TimerLabel) string {
	switch label {
	case recast.TimerRasterizeTriangles:
		return "raster_ms"
	case recast.TimerBuildCompactHeightfield:
		return "compact_ms"
	case recast.TimerErodeArea:
		return "erode_ms"
	case recast.TimerBuildRegions:
		return "regions_ms"
	case recast.TimerBuildContours:
		return "contours_ms"
	case recast.TimerBuildContoursTrace:
		return "contour_trace_ms"
	case recast.TimerBuildContoursSimplify:
		return "contour_simplify_ms"
	case recast.TimerBuildPolymesh:
		return "polymesh_ms"
	default:
		return fmt.Sprintf("timer_%d_ms", label)
	}
}

func writeJSON(path string, v interface{}) {
	b, err := json.MarshalIndent(v, "", "  ")
	if err != nil {
		fatal(err.Error())
	}
	if err := os.WriteFile(path, b, 0o644); err != nil {
		fatal(err.Error())
	}
}

func writeCSV(path string, cases []CaseResult) {
	f, err := os.Create(path)
	if err != nil {
		fatal(err.Error())
	}
	defer f.Close()
	w := csv.NewWriter(f)
	defer w.Flush()
	header := []string{"scale", "L", "arm", "cs", "error_mode", "requested_error", "error_cell_value", "error_world", "radius_cells", "grid_budget", "ok", "error", "elapsed_ms",
		"grid_cells", "walkable_cells", "regions", "contours", "raw_points", "simple_points", "poly_verts", "polys", "max_poly_verts",
		"original_area", "discrete_area_ratio", "final_area_ratio", "components", "start_covered", "goal_covered", "route_connected",
		"discrete_min_margin", "discrete_min_dist", "discrete_outside", "discrete_violations",
		"final_min_margin", "final_min_dist", "final_outside", "final_violations", "final_max_deviation", "final_area", "discrete_area"}
	_ = w.Write(header)
	for _, c := range cases {
		_ = w.Write([]string{
			str(c.Scale), str(c.LevelL), str(c.ArmWidth), str(c.CellSize), c.ErrorMode, str(c.RequestedError), str(c.ErrorCellValue), str(c.ContourErrorWorld),
			str(c.RadiusCells), str(c.GridRadiusBudget), str(c.BuildOK), c.Error, fmt.Sprintf("%.3f", c.ElapsedMS),
			str(c.Counts.GridCells), str(c.Counts.WalkableAfterErode), str(c.Counts.Regions), str(c.Counts.Contours),
			str(c.Counts.RawContourPoints), str(c.Counts.SimplifiedPoints), str(c.Counts.PolyVertices), str(c.Counts.Polys), str(c.Counts.MaxPolyVertCount),
			fmt.Sprintf("%.3f", c.Coverage.OriginalArea), fmt.Sprintf("%.4f", c.Coverage.DiscreteAreaRatio), fmt.Sprintf("%.4f", c.Coverage.FinalAreaRatio),
			str(c.Coverage.Components), str(c.Coverage.StartCovered), str(c.Coverage.GoalCovered), str(c.Coverage.RouteConnected),
			marginCSV(c.Discrete.Safety), distCSV(c.Discrete.Safety),
			str(c.Discrete.Safety.OutsideSamples), str(c.Discrete.Safety.ViolationSamples),
			marginCSV(c.Final.Safety), distCSV(c.Final.Safety),
			str(c.Final.Safety.OutsideSamples), str(c.Final.Safety.ViolationSamples),
			fmt.Sprintf("%.4f", c.Final.MaxDeviation), fmt.Sprintf("%.2f", c.Final.Area), fmt.Sprintf("%.2f", c.Discrete.Area),
		})
	}
}

func writeMarkdown(path string, cases []CaseResult) {
	var b strings.Builder
	b.WriteString("# Safety audit results\n\n")
	b.WriteString("Margins are dense sampled center clearance to the exact six-edge L boundary minus radius 0.75. Negative means the proposed polygon contains a center whose radius disk leaves the original floor. Coverage is final polygon area divided by exact L area; route means representative centers in both arms belong to one shared-vertex polygon component.\n\n")
	b.WriteString("| scale | L | cs | mode | req err | cell err | world tol | R | discrete margin | final margin | final viol. | coverage | route | dev | V/P | ms |\n")
	b.WriteString("|---:|---:|---:|---|---:|---:|---:|---:|---:|---:|---:|---:|:---:|---:|---:|---:|\n")
	for _, c := range cases {
		fmt.Fprintf(&b, "| %g | %g | %g | %s | %g | %.3f | %.3f | %d | %s | %s | %d | %.1f%% | %t | %.3f | %d/%d | %.1f |\n",
			c.Scale, c.LevelL, c.CellSize, c.ErrorMode, c.RequestedError, c.ErrorCellValue, c.ContourErrorWorld, c.RadiusCells,
			marginText(c.Discrete.Safety), marginText(c.Final.Safety), c.Final.Safety.ViolationSamples,
			c.Coverage.FinalAreaRatio*100, c.Coverage.RouteConnected, c.Final.MaxDeviation,
			c.Counts.PolyVertices, c.Counts.Polys, c.ElapsedMS)
	}
	if err := os.WriteFile(path, []byte(b.String()), 0o644); err != nil {
		fatal(err.Error())
	}
}

func marginCSV(r SafetyReport) string {
	if !r.Valid {
		return ""
	}
	return fmt.Sprintf("%.4f", r.MinRadiusMargin)
}

func distCSV(r SafetyReport) string {
	if !r.Valid {
		return ""
	}
	return fmt.Sprintf("%.4f", r.MinSignedDistance)
}

func str(v interface{}) string {
	switch x := v.(type) {
	case float64:
		return strconv.FormatFloat(x, 'f', -1, 64)
	case int32:
		return strconv.FormatInt(int64(x), 10)
	case uint16:
		return strconv.FormatInt(int64(x), 10)
	case int:
		return strconv.Itoa(x)
	case bool:
		if x {
			return "true"
		}
		return "false"
	default:
		return fmt.Sprint(x)
	}
}

func fatal(msg string) {
	fmt.Fprintln(os.Stderr, msg)
	os.Exit(1)
}

func fatalf(format string, args ...interface{}) {
	fatal(fmt.Sprintf(format, args...))
}
