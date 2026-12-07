package main

import (
	"github.com/arl/go-detour/detour"
	"github.com/arl/go-detour/recast"
	"github.com/arl/gogeo/f32/d3"
)

type ConnCount struct {
	From     string  `json:"from"`
	To       string  `json:"to"`
	DyGrid   int32   `json:"dy_grid_cells"`
	DyWorld  float32 `json:"dy_world"`
	Directed int     `json:"directed_span_directions"`
}

type RegionInfo struct {
	ID     uint16         `json:"id"`
	Spans  int            `json:"spans"`
	Labels map[string]int `json:"labels"`
}

type VertexInfo struct {
	X    int32   `json:"gx"`
	Y    int32   `json:"gy"`
	Z    int32   `json:"gz"`
	WX   float32 `json:"wx"`
	WY   float32 `json:"wy"`
	WZ   float32 `json:"wz"`
	Code int32   `json:"code"`
}

type ContourInfo struct {
	Index    int          `json:"index"`
	Region   uint16       `json:"region"`
	Area     uint8        `json:"area"`
	NVerts   int32        `json:"simplified_vertices"`
	NRVerts  int32        `json:"raw_vertices"`
	Vertices []VertexInfo `json:"vertices"`
	MinWorld [3]float32   `json:"min_world"`
	MaxWorld [3]float32   `json:"max_world"`
}

type PolyInfo struct {
	Index     int          `json:"index"`
	Ref       uint32       `json:"ref"`
	VertCount uint8        `json:"vert_count"`
	Center    [3]float32   `json:"center"`
	Vertices  [][3]float32 `json:"vertices_world"`
	Flags     uint16       `json:"flags"`
	Area      uint8        `json:"area"`
	Type      uint8        `json:"type"`
	LinkTo    []uint32     `json:"link_poly_indices"`
}

type PathCheck struct {
	From        string   `json:"from"`
	To          string   `json:"to"`
	Found       bool     `json:"reached_target_ref"`
	Success     bool     `json:"success_without_partial"`
	Count       int      `json:"path_poly_count"`
	Status      uint32   `json:"status"`
	Partial     bool     `json:"partial_result"`
	EndMatches  bool     `json:"last_ref_is_target"`
	Refs        []uint32 `json:"path_refs"`
	PolyIndices []uint32 `json:"path_poly_indices"`
}

type NearestInfo struct {
	Layer     string     `json:"layer"`
	Ref       uint32     `json:"ref"`
	PolyIndex uint32     `json:"poly_index"`
	Point     [3]float32 `json:"nearest_point"`
	Status    uint32     `json:"status"`
}

type ContourSensitivity struct {
	ErrorCells  float32 `json:"max_error_in_cell_units"`
	ErrorMeters float32 `json:"equivalent_xz_meters"`
	Contours    int     `json:"contours"`
	Vertices    int     `json:"simplified_vertices_total"`
	MaxVertices int     `json:"max_contour_vertices"`
}

type ScenarioReport struct {
	Name               string                 `json:"name"`
	Variant            string                 `json:"variant"`
	FilterMode         string                 `json:"filter_mode"`
	ContourError       float32                `json:"contour_error_cell_units"`
	EdgeMaxLen         int32                  `json:"edge_max_len_cells"`
	PresentLayers      []string               `json:"present_layers"`
	FilterCounts       map[string]int         `json:"stage_counts"`
	CompactSpans       int32                  `json:"compact_spans"`
	MultiLayerCells    int                    `json:"cells_with_multiple_spans"`
	MaxRegions         uint16                 `json:"max_region_id"`
	Connections        []ConnCount            `json:"compact_connections"`
	Regions            []RegionInfo           `json:"regions"`
	Contours           []ContourInfo          `json:"contours"`
	Polygons           []PolyInfo             `json:"detour_polygons"`
	Nearest            map[string]NearestInfo `json:"nearest"`
	Paths              []PathCheck            `json:"paths"`
	ContourSensitivity []ContourSensitivity   `json:"contour_sensitivity,omitempty"`
	Checks             map[string]bool        `json:"checks"`
}

func classifyCell(x, z int32, y uint16, ps []Platform, cfg recast.Config) string {
	cx := cfg.BMin[0] + (float32(x)+0.5)*cfg.Cs
	cz := cfg.BMin[2] + (float32(z)+0.5)*cfg.Cs
	best := "?"
	bestDist := int32(0x7fffffff)
	for _, p := range ps {
		if cx < p.X0-1e-5 || cx > p.X1+1e-5 || cz < p.Z0-1e-5 || cz > p.Z1+1e-5 {
			continue
		}
		expectedY := int32(mathRound(p.Y/cfg.Ch)) + 1
		d := int32Abs(int32(y) - expectedY)
		if d < bestDist {
			bestDist = d
			best = p.ID
		}
	}
	return best
}

func mathRound(v float32) int {
	return int(roundInt(v))
}

func int32Abs(v int32) int32 {
	if v < 0 {
		return -v
	}
	return v
}

func analyzeConnections(st *Stage) []ConnCount {
	type key struct {
		from, to string
		dy       int32
	}
	agg := map[key]*ConnCount{}
	for x := int32(0); x < st.Compact.Width; x++ {
		for z := int32(0); z < st.Compact.Height; z++ {
			cell := &st.Compact.Cells[x+z*st.Compact.Width]
			for ii := int32(cell.Index); ii < int32(cell.Index+uint32(cell.Count)); ii++ {
				s := &st.Compact.Spans[ii]
				for dir := int32(0); dir < 4; dir++ {
					layerIdx := recast.GetCon(s, dir)
					if layerIdx == 0x3f { // recast.notConnected is unexported in this port
						continue
					}
					nx := x + recast.GetDirOffsetX(dir)
					nz := z + recast.GetDirOffsetY(dir)
					if nx < 0 || nz < 0 || nx >= st.Compact.Width || nz >= st.Compact.Height {
						continue
					}
					nc := &st.Compact.Cells[nx+nz*st.Compact.Width]
					ns := &st.Compact.Spans[int32(nc.Index)+layerIdx]
					from := classifyCell(x, z, s.Y, st.Platforms, st.Config)
					to := classifyCell(nx, nz, ns.Y, st.Platforms, st.Config)
					dy := int32(ns.Y) - int32(s.Y)
					k := key{from, to, dy}
					c := agg[k]
					if c == nil {
						c = &ConnCount{From: from, To: to, DyGrid: dy, DyWorld: float32(dy) * st.Config.Ch}
						agg[k] = c
					}
					c.Directed++
				}
			}
		}
	}
	out := make([]ConnCount, 0, len(agg))
	for _, c := range agg {
		out = append(out, *c)
	}
	return out
}

func analyzeRegions(st *Stage) []RegionInfo {
	order := make([]uint16, 0)
	counts := map[uint16]int{}
	labels := map[uint16]map[string]int{}
	for x := int32(0); x < st.Compact.Width; x++ {
		for z := int32(0); z < st.Compact.Height; z++ {
			cell := &st.Compact.Cells[x+z*st.Compact.Width]
			for ii := int32(cell.Index); ii < int32(cell.Index+uint32(cell.Count)); ii++ {
				s := &st.Compact.Spans[ii]
				if s.Reg == 0 || (s.Reg&0x8000) != 0 {
					continue
				}
				if _, ok := counts[s.Reg]; !ok {
					order = append(order, s.Reg)
					labels[s.Reg] = map[string]int{}
				}
				counts[s.Reg]++
				labels[s.Reg][classifyCell(x, z, s.Y, st.Platforms, st.Config)]++
			}
		}
	}
	out := make([]RegionInfo, 0, len(order))
	for _, id := range order {
		out = append(out, RegionInfo{ID: id, Spans: counts[id], Labels: labels[id]})
	}
	return out
}

func analyzeContours(st *Stage) []ContourInfo {
	out := make([]ContourInfo, 0, st.Contours.NConts)
	for i := int32(0); i < st.Contours.NConts; i++ {
		c := &st.Contours.Conts[i]
		ci := ContourInfo{Index: int(i), Region: c.Reg, Area: c.Area, NVerts: c.NVerts, NRVerts: c.NRVerts}
		ci.MinWorld = [3]float32{1e9, 1e9, 1e9}
		ci.MaxWorld = [3]float32{-1e9, -1e9, -1e9}
		for j := int32(0); j < c.NVerts; j++ {
			q := c.Verts[j*4:]
			w := [3]float32{
				st.Config.BMin[0] + float32(q[0])*st.Config.Cs,
				st.Config.BMin[1] + float32(q[1])*st.Config.Ch,
				st.Config.BMin[2] + float32(q[2])*st.Config.Cs,
			}
			ci.Vertices = append(ci.Vertices, VertexInfo{
				X: q[0], Y: q[1], Z: q[2], WX: w[0], WY: w[1], WZ: w[2], Code: q[3],
			})
			for axis := 0; axis < 3; axis++ {
				if w[axis] < ci.MinWorld[axis] {
					ci.MinWorld[axis] = w[axis]
				}
				if w[axis] > ci.MaxWorld[axis] {
					ci.MaxWorld[axis] = w[axis]
				}
			}
		}
		out = append(out, ci)
	}
	return out
}

func analyzePolygons(st *Stage) []PolyInfo {
	if st.NavMesh == nil {
		return nil
	}
	tile := &st.NavMesh.Tiles[0]
	if tile.Header == nil {
		for i := range st.NavMesh.Tiles {
			if st.NavMesh.Tiles[i].Header != nil {
				tile = &st.NavMesh.Tiles[i]
				break
			}
		}
	}
	base := uint32(st.NavMesh.TileRef(tile))
	out := make([]PolyInfo, 0, tile.Header.PolyCount)
	for i, p := range tile.Polys {
		if int32(i) >= tile.Header.PolyCount {
			break
		}
		pi := PolyInfo{
			Index: i, Ref: base | uint32(i), VertCount: p.VertCount,
			Flags: p.Flags, Area: p.Area(), Type: p.Type(), LinkTo: []uint32{},
			Vertices: [][3]float32{},
		}
		center := d3.NewVec3()
		for j := uint8(0); j < p.VertCount; j++ {
			v := tile.Verts[p.Verts[j]*3 : p.Verts[j]*3+3]
			w := [3]float32{v[0], v[1], v[2]}
			pi.Vertices = append(pi.Vertices, w)
			center[0] += v[0]
			center[1] += v[1]
			center[2] += v[2]
		}
		if p.VertCount > 0 {
			center = center.Scale(1 / float32(p.VertCount))
			pi.Center = [3]float32{center[0], center[1], center[2]}
		}
		for linkIdx := p.FirstLink; linkIdx != ^uint32(0); {
			if int(linkIdx) >= len(tile.Links) {
				break
			}
			link := &tile.Links[linkIdx]
			var salt, tileID, polyID uint32
			st.NavMesh.DecodePolyID(link.Ref, &salt, &tileID, &polyID)
			pi.LinkTo = append(pi.LinkTo, polyID)
			linkIdx = link.Next
		}
		out = append(out, pi)
	}
	return out
}

func nearestOnStage(st *Stage, layer string, center d3.Vec3, extents d3.Vec3) NearestInfo {
	status, ref, pt := st.Query.FindNearestPoly(center, extents, st.Filter)
	var salt, tileID, polyID uint32
	if ref != 0 {
		st.NavMesh.DecodePolyID(ref, &salt, &tileID, &polyID)
	}
	return NearestInfo{
		Layer: layer, Ref: uint32(ref), PolyIndex: polyID,
		Point: [3]float32{pt[0], pt[1], pt[2]}, Status: uint32(status),
	}
}

func pathBetween(st *Stage, from, to string, startRef, endRef detour.PolyRef, startPos, endPos d3.Vec3) PathCheck {
	path := make([]detour.PolyRef, 512)
	n, status := st.Query.FindPath(startRef, endRef, startPos, endPos, st.Filter, path)
	pc := PathCheck{From: from, To: to, Count: n, Status: uint32(status), Partial: status&detour.PartialResult != 0}
	for i := 0; i < n; i++ {
		pc.Refs = append(pc.Refs, uint32(path[i]))
		var salt, tileID, polyID uint32
		st.NavMesh.DecodePolyID(path[i], &salt, &tileID, &polyID)
		pc.PolyIndices = append(pc.PolyIndices, polyID)
	}
	if n > 0 {
		pc.EndMatches = path[n-1] == endRef
	}
	pc.Found = pc.EndMatches
	pc.Success = pc.EndMatches && !pc.Partial && detour.StatusSucceed(status)
	return pc
}

func contourSensitivity(st *Stage) []ContourSensitivity {
	errs := []float32{0, 0.2, 0.8, 2}
	out := make([]ContourSensitivity, 0, len(errs))
	for _, err := range errs {
		cs := &recast.ContourSet{}
		ok := recast.BuildContours(st.Context, st.Compact, err, 0, cs, recast.ContourTessWallEdges)
		if !ok {
			continue
		}
		totalVerts := 0
		maxVerts := 0
		for i := int32(0); i < cs.NConts; i++ {
			n := int(cs.Conts[i].NVerts)
			totalVerts += n
			if n > maxVerts {
				maxVerts = n
			}
		}
		out = append(out, ContourSensitivity{
			ErrorCells: err, ErrorMeters: err * st.Config.Cs,
			Contours: int(cs.NConts), Vertices: totalVerts, MaxVertices: maxVerts,
		})
	}
	return out
}

func runAutomaticScenario(name, variant, filterMode string, contourError float32, sensitivity bool) (*ScenarioReport, error) {
	ps := scenePlatforms(variant)
	opt := defaultOptions()
	opt.FilterMode = filterMode
	opt.ContourError = contourError
	st, err := buildStage(name, variant, ps, opt)
	if err != nil {
		return nil, err
	}
	ids := presentIDs(ps)
	rep := &ScenarioReport{
		Name: name, Variant: variant, FilterMode: filterMode,
		ContourError: contourError, EdgeMaxLen: opt.EdgeMaxLen, PresentLayers: ids,
		FilterCounts: st.Counts, CompactSpans: st.Compact.SpanCount,
		MaxRegions:  st.Compact.MaxRegions,
		Connections: analyzeConnections(st), Regions: analyzeRegions(st),
		Contours: analyzeContours(st), Polygons: analyzePolygons(st),
		Nearest: map[string]NearestInfo{}, Paths: []PathCheck{}, Checks: map[string]bool{},
	}
	multi := 0
	for _, c := range st.Compact.Cells {
		if c.Count > 1 {
			multi++
		}
	}
	rep.MultiLayerCells = multi
	if sensitivity {
		rep.ContourSensitivity = contourSensitivity(st)
	}

	nearest := map[string]NearestInfo{}
	positions := map[string]d3.Vec3{}
	refs := map[string]detour.PolyRef{}
	for _, id := range ids {
		n := nearestOnStage(st, id, centerFor(id), d3.Vec3{2, 4, 2})
		nearest[id] = n
		rep.Nearest[id] = n
		refs[id] = detour.PolyRef(n.Ref)
		positions[id] = vec3FromArray(n.Point)
	}
	for _, from := range ids {
		for _, to := range ids {
			if from == to {
				continue
			}
			pc := pathBetween(st, from, to, refs[from], refs[to], positions[from], positions[to])
			rep.Paths = append(rep.Paths, pc)
		}
	}

	rep.Checks["all_polygons_within_6_vertices"] = st.PolyMesh.Nvp <= 6
	for _, p := range rep.Polygons {
		if int(p.VertCount) > 6 {
			rep.Checks["all_polygons_within_6_vertices"] = false
		}
	}
	required := [][2]string{{"L0", "M"}, {"M", "L0"}, {"M", "LH"}, {"LH", "M"}}
	for _, pair := range required {
		if !containsID(ids, pair[0]) || !containsID(ids, pair[1]) {
			continue
		}
		key := pair[0] + "->" + pair[1]
		rep.Checks["required_"+key] = pathCheckOK(rep.Paths, pair[0], pair[1])
	}
	return rep, nil
}

func containsID(ids []string, id string) bool {
	for _, x := range ids {
		if x == id {
			return true
		}
	}
	return false
}

func pathCheckOK(paths []PathCheck, from, to string) bool {
	for _, p := range paths {
		if p.From == from && p.To == to {
			return p.Success
		}
	}
	return false
}
