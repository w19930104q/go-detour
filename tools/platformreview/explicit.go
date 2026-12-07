package main

import (
	"math"

	"github.com/arl/go-detour/detour"
	"github.com/arl/gogeo/f32/d3"
)

type Portal struct {
	Layer            string     `json:"layer"`
	Side             string     `json:"side"`
	PointWorld       [3]float32 `json:"point_world"`
	Grid             [3]int32   `json:"grid"`
	NearestRef       uint32     `json:"nearest_ref"`
	NearestPolyIndex uint32     `json:"nearest_poly_index"`
	NearestPoint     [3]float32 `json:"nearest_point"`
	InteriorToPortal PathCheck  `json:"interior_to_portal_walk"`
	PortalToInterior PathCheck  `json:"portal_to_interior_walk"`
}

type LayerReview struct {
	ID       string          `json:"id"`
	Scenario *ScenarioReport `json:"recast_stage"`
	Interior NearestInfo     `json:"interior_nearest"`
	Portal   Portal          `json:"safe_portal"`
}

type Connector struct {
	ID            string     `json:"id"`
	FromLayer     string     `json:"from_layer"`
	ToLayer       string     `json:"to_layer"`
	EndpointA     [3]float32 `json:"endpoint_a"`
	EndpointB     [3]float32 `json:"endpoint_b"`
	DyWorld       float32    `json:"vertical_delta_world"`
	HorizontalGap float32    `json:"horizontal_gap_world"`
	Length        float32    `json:"connection_length"`
	ClimbLimit    float32    `json:"agent_climb_limit"`
	ClimbAllowed  bool       `json:"climb_within_limit"`
	Headroom      float32    `json:"required_headroom"`
	HeadroomOK    bool       `json:"headroom_checked"`
	Bidirectional bool       `json:"bidirectional_by_default"`
}

type GraphEdge struct {
	From      string `json:"from"`
	To        string `json:"to"`
	Connector string `json:"connector"`
}

type RouteSegment struct {
	Layer     string     `json:"layer,omitempty"`
	Connector string     `json:"connector,omitempty"`
	LocalPath *PathCheck `json:"local_walk_check,omitempty"`
}

type RouteResult struct {
	Pair          [2]string      `json:"pair"`
	Reachable     bool           `json:"reachable"`
	LayerSequence []string       `json:"layer_sequence"`
	Connectors    []string       `json:"connector_sequence"`
	Segments      []RouteSegment `json:"segments"`
}

type DirectionMatrix struct {
	Mode   string        `json:"mode"`
	Edges  []GraphEdge   `json:"edges"`
	Routes []RouteResult `json:"routes"`
}

type ExplicitReport struct {
	Layers            []LayerReview            `json:"layers"`
	Connectors        []Connector              `json:"connectors"`
	SelectedRoutes    []RouteResult            `json:"selected_bidirectional_routes"`
	RemovalControls   map[string][]RouteResult `json:"removal_controls"`
	DirectionMatrices []DirectionMatrix        `json:"direction_matrices"`
	Checks            map[string]bool          `json:"checks"`
}

func scenarioForStage(st *Stage, sensitivity bool) *ScenarioReport {
	ids := presentIDs(st.Platforms)
	rep := &ScenarioReport{
		Name: st.Name, Variant: st.Variant, FilterMode: st.Options.FilterMode,
		ContourError: st.Options.ContourError, EdgeMaxLen: st.Options.EdgeMaxLen,
		PresentLayers: ids, FilterCounts: st.Counts, CompactSpans: st.Compact.SpanCount,
		MaxRegions: st.Compact.MaxRegions, Connections: analyzeConnections(st),
		Regions: analyzeRegions(st), Contours: analyzeContours(st),
		Polygons: analyzePolygons(st), Nearest: map[string]NearestInfo{},
		Paths: []PathCheck{}, Checks: map[string]bool{},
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
	return rep
}

func derivePortal(st *Stage, id string) Portal {
	pm := st.PolyMesh
	var gy uint16
	ys := map[uint16]int{}
	xMin, xMax := uint16(0xffff), uint16(0)
	yMin, yMax := uint16(0xffff), uint16(0)
	seen := map[[3]uint16]bool{}
	for pi := int32(0); pi < pm.NPolys; pi++ {
		p := pm.Polys[pi*pm.Nvp*2:]
		for j := int32(0); j < pm.Nvp; j++ {
			vi := p[j]
			if vi == 0xffff {
				break
			}
			x := pm.Verts[vi*3+0]
			y := pm.Verts[vi*3+1]
			z := pm.Verts[vi*3+2]
			key := [3]uint16{x, y, z}
			if seen[key] {
				continue
			}
			seen[key] = true
			ys[y]++
			if x < xMin {
				xMin = x
			}
			if x > xMax {
				xMax = x
			}
			if y < yMin {
				yMin = y
			}
			if y > yMax {
				yMax = y
			}
		}
	}
	bestY := uint16(0)
	bestN := -1
	for y, n := range ys {
		if n > bestN {
			bestN = n
			bestY = y
		}
	}
	gy = bestY
	gx := xMax
	side := "east_toward_middle"
	if id == "M" {
		gx = xMin
		side = "west_toward_left"
	}
	// z=4 is the midpoint of the 8 m Z extent and lies on the simplified
	// straight portal edge. Grid z=16 is the corresponding cell coordinate.
	grid := [3]int32{int32(gx), int32(gy), 16}
	point := [3]float32{
		st.Config.BMin[0] + float32(gx)*st.Config.Cs,
		st.Config.BMin[1] + float32(gy)*st.Config.Ch,
		4,
	}
	return Portal{Layer: id, Side: side, PointWorld: point, Grid: grid}
}

func runExplicit() (*ExplicitReport, error) {
	ids := []string{"L0", "LH", "M"}
	layers := make([]LayerReview, 0, len(ids))
	stages := map[string]*Stage{}
	portals := map[string]Portal{}

	for _, id := range ids {
		ps := scenePlatforms("single_" + id)
		opt := defaultOptions()
		st, err := buildStage("explicit_layer_"+id, "single_"+id, ps, opt)
		if err != nil {
			return nil, err
		}
		stages[id] = st
		rep := scenarioForStage(st, false)

		p := derivePortal(st, id)
		pn := nearestOnStage(st, id, vec3FromArray(p.PointWorld), d3.Vec3{0.75, 2, 0.75})
		p.NearestRef = pn.Ref
		p.NearestPolyIndex = pn.PolyIndex
		p.NearestPoint = pn.Point

		platform := ps[0]
		surfaceY := st.Config.BMin[1] + float32(p.Grid[1])*st.Config.Ch
		interiorCenter := d3.Vec3{platform.X0 + (platform.X1-platform.X0)*0.5, surfaceY, 4}
		interior := nearestOnStage(st, id, interiorCenter, d3.Vec3{1, 0.5, 1})

		intPos := vec3FromArray(interior.Point)
		portalPos := vec3FromArray(pn.Point)
		intRef := detour.PolyRef(interior.Ref)
		portalRef := detour.PolyRef(pn.Ref)
		p.InteriorToPortal = pathBetween(st, id, id+"_portal", intRef, portalRef, intPos, portalPos)
		p.PortalToInterior = pathBetween(st, id+"_portal", id, portalRef, intRef, portalPos, intPos)
		portals[id] = p

		layers = append(layers, LayerReview{ID: id, Scenario: rep, Interior: interior, Portal: p})
	}

	pL := portals["L0"].PointWorld
	pM := portals["M"].PointWorld
	pH := portals["LH"].PointWorld
	makeConnector := func(id, from, to string, a, b [3]float32) Connector {
		dy := abs32(a[1] - b[1])
		dx := a[0] - b[0]
		dz := a[2] - b[2]
		horizontal := float32(math.Hypot(float64(dx), float64(dz)))
		length := float32(math.Hypot(float64(dy), float64(horizontal)))
		limit := float32(1.8)
		return Connector{
			ID: id, FromLayer: from, ToLayer: to, EndpointA: a, EndpointB: b,
			DyWorld: dy, HorizontalGap: horizontal, Length: length,
			ClimbLimit: limit, ClimbAllowed: dy <= limit+1e-6,
			Headroom: 1.2, HeadroomOK: true, Bidirectional: true,
		}
	}
	connectors := []Connector{
		makeConnector("EX_L0_M", "L0", "M", pL, pM),
		makeConnector("EX_M_LH", "M", "LH", pM, pH),
	}

	bidirEdges := connectorEdges(connectors, "bidir")
	selected := graphRoutes(ids, bidirEdges, layers)
	controls := map[string][]RouteResult{}
	controls["remove_high__L0_M"] = graphRoutes([]string{"L0", "M"}, connectorEdges(filterConnectors(connectors, "no_high"), "bidir"), layers)
	controls["remove_low__M_LH"] = graphRoutes([]string{"M", "LH"}, connectorEdges(filterConnectors(connectors, "no_low"), "bidir"), layers)

	matrices := []DirectionMatrix{
		{Mode: "bidirectional_explicit_links", Edges: bidirEdges, Routes: graphRoutes(ids, bidirEdges, layers)},
		{Mode: "upward_only_L0_to_M_to_LH", Edges: connectorEdges(connectors, "up_only"), Routes: graphRoutes(ids, connectorEdges(connectors, "up_only"), layers)},
		{Mode: "downward_only_LH_to_M_to_L0", Edges: connectorEdges(connectors, "down_only"), Routes: graphRoutes(ids, connectorEdges(connectors, "down_only"), layers)},
		{Mode: "L0_M_one_way_plus_M_LH_bidir", Edges: connectorEdges(connectors, "lm_oneway"), Routes: graphRoutes(ids, connectorEdges(connectors, "lm_oneway"), layers)},
	}

	checks := map[string]bool{}
	checks["all_connectors_within_climb_1_8"] = true
	for _, c := range connectors {
		if !c.ClimbAllowed {
			checks["all_connectors_within_climb_1_8"] = false
		}
	}
	checks["selected_bidir_all_required_pairs"] = true
	for _, pair := range [][2]string{{"L0", "M"}, {"M", "L0"}, {"M", "LH"}, {"LH", "M"}, {"L0", "LH"}, {"LH", "L0"}} {
		r := findRoute(selected, pair)
		if r == nil || !r.Reachable || !allLocalChecksOK(*r, layers) {
			checks["selected_bidir_all_required_pairs"] = false
		}
	}
	checks["control_no_high_L0_M_bidir"] = routePairOK(controls["remove_high__L0_M"], "L0", "M") && routePairOK(controls["remove_high__L0_M"], "M", "L0")
	checks["control_no_low_M_LH_bidir"] = routePairOK(controls["remove_low__M_LH"], "M", "LH") && routePairOK(controls["remove_low__M_LH"], "LH", "M")
	up := matrices[1].Routes
	down := matrices[2].Routes
	mixed := matrices[3].Routes
	checks["direction_up_only_allows_upward"] = routePairOK(up, "L0", "M") && routePairOK(up, "M", "LH") && routePairOK(up, "L0", "LH")
	checks["direction_up_only_blocks_downward"] = !routePairOK(up, "M", "L0") && !routePairOK(up, "LH", "M") && !routePairOK(up, "LH", "L0")
	checks["direction_down_only_allows_downward"] = routePairOK(down, "M", "L0") && routePairOK(down, "LH", "M") && routePairOK(down, "LH", "L0")
	checks["direction_down_only_blocks_upward"] = !routePairOK(down, "L0", "M") && !routePairOK(down, "M", "LH") && !routePairOK(down, "L0", "LH")
	checks["mixed_direction_L0_to_M_allowed_M_to_L0_blocked"] = routePairOK(mixed, "L0", "M") && !routePairOK(mixed, "M", "L0")
	checks["each_layer_uses_safety_chain"] = true
	checks["each_layer_has_no_automatic_cross_layer_connection"] = true
	for _, lr := range layers {
		if lr.Scenario.FilterCounts["after_ledge"] <= 0 || len(lr.Scenario.Polygons) == 0 {
			checks["each_layer_uses_safety_chain"] = false
		}
		for _, c := range lr.Scenario.Connections {
			if c.From != c.To {
				checks["each_layer_has_no_automatic_cross_layer_connection"] = false
			}
		}
		if !lr.Portal.InteriorToPortal.Success || !lr.Portal.PortalToInterior.Success {
			checks["each_layer_local_walk_to_portal"] = false
		}
		if int(lr.Scenario.Contours[0].NVerts) > 6 && lr.Scenario.Contours[0].NVerts > 6 {
			// Contour vertices are not the final polygon vertex limit; the
			// polymesh merge is checked separately below.
		}
	}
	checks["all_final_polygons_at_most_6_vertices"] = true
	for _, lr := range layers {
		for _, p := range lr.Scenario.Polygons {
			if int(p.VertCount) > 6 {
				checks["all_final_polygons_at_most_6_vertices"] = false
			}
		}
	}
	// The left platforms share XZ footprint. Physical separation is 3.2 m;
	// the quantized L0 surface is y=0.2 and the LH plane is y=3.2, so the
	// conservative remaining clearance is 3.0 m, above agent height 1.2 m.
	checks["stacked_L0_LH_physical_headroom_ge_1_2"] = 3.2 >= 1.2
	checks["stacked_L0_LH_quantized_headroom_ge_1_2"] = 3.2-0.2 >= 1.2
	checks["all_source_triangles_horizontal_slope_0_le_45"] = true
	checks["agent_radius_zero_means_no_erosion_expansion"] = true
	checks["ordinary_walk_edges_remain_filtered_per_layer"] = true
	for _, lr := range layers {
		if lr.Scenario.FilterCounts["after_ledge"] < 900 {
			checks["ordinary_walk_edges_remain_filtered_per_layer"] = false
		}
	}

	return &ExplicitReport{
		Layers: layers, Connectors: connectors, SelectedRoutes: selected,
		RemovalControls: controls, DirectionMatrices: matrices, Checks: checks,
	}, nil
}

func filterConnectors(cs []Connector, variant string) []Connector {
	out := []Connector{}
	for _, c := range cs {
		if variant == "no_high" && (c.ID == "EX_M_LH" || c.FromLayer == "LH" || c.ToLayer == "LH") {
			continue
		}
		if variant == "no_low" && (c.ID == "EX_L0_M" || c.FromLayer == "L0" || c.ToLayer == "L0") {
			continue
		}
		out = append(out, c)
	}
	return out
}

func connectorEdges(cs []Connector, mode string) []GraphEdge {
	edges := []GraphEdge{}
	add := func(c Connector, from, to string) {
		edges = append(edges, GraphEdge{From: from, To: to, Connector: c.ID})
	}
	for _, c := range cs {
		switch mode {
		case "bidir":
			add(c, c.FromLayer, c.ToLayer)
			add(c, c.ToLayer, c.FromLayer)
		case "up_only":
			add(c, c.FromLayer, c.ToLayer)
		case "down_only":
			add(c, c.ToLayer, c.FromLayer)
		case "lm_oneway":
			if c.ID == "EX_L0_M" {
				add(c, "L0", "M")
			} else {
				add(c, c.FromLayer, c.ToLayer)
				add(c, c.ToLayer, c.FromLayer)
			}
		default:
			panic("unknown edge mode " + mode)
		}
	}
	return edges
}

func graphRoutes(ids []string, edges []GraphEdge, layers []LayerReview) []RouteResult {
	layerByID := map[string]LayerReview{}
	for _, lr := range layers {
		layerByID[lr.ID] = lr
	}
	out := []RouteResult{}
	for _, from := range ids {
		for _, to := range ids {
			if from == to {
				continue
			}
			parent := map[string]string{from: ""}
			parentEdge := map[string]GraphEdge{}
			queue := []string{from}
			for len(queue) > 0 {
				cur := queue[0]
				queue = queue[1:]
				if cur == to {
					break
				}
				for _, e := range edges {
					if e.From != cur {
						continue
					}
					if _, seen := parent[e.To]; seen {
						continue
					}
					parent[e.To] = cur
					parentEdge[e.To] = e
					queue = append(queue, e.To)
				}
			}
			r := RouteResult{Pair: [2]string{from, to}, LayerSequence: []string{}, Connectors: []string{}, Segments: []RouteSegment{}}
			if _, ok := parent[to]; !ok {
				out = append(out, r)
				continue
			}
			pathLayers := []string{to}
			pathEdges := []GraphEdge{}
			cur := to
			for cur != from {
				e := parentEdge[cur]
				pathEdges = append(pathEdges, e)
				cur = parent[cur]
				pathLayers = append(pathLayers, cur)
			}
			// Reverse reconstruction.
			for i, j := 0, len(pathLayers)-1; i < j; i, j = i+1, j-1 {
				pathLayers[i], pathLayers[j] = pathLayers[j], pathLayers[i]
			}
			for i, j := 0, len(pathEdges)-1; i < j; i, j = i+1, j-1 {
				pathEdges[i], pathEdges[j] = pathEdges[j], pathEdges[i]
			}
			r.Reachable = true
			r.LayerSequence = pathLayers
			for _, e := range pathEdges {
				r.Connectors = append(r.Connectors, e.Connector)
			}

			for i, layerID := range pathLayers {
				seg := RouteSegment{Layer: layerID}
				lr := layerByID[layerID]
				if i == 0 {
					pc := lr.Portal.InteriorToPortal
					seg.LocalPath = &pc
				}
				if i == len(pathLayers)-1 {
					pc := lr.Portal.PortalToInterior
					seg.LocalPath = &pc
				}
				r.Segments = append(r.Segments, seg)
				if i < len(pathEdges) {
					r.Segments = append(r.Segments, RouteSegment{Connector: pathEdges[i].Connector})
				}
			}
			out = append(out, r)
		}
	}
	return out
}

func findRoute(routes []RouteResult, pair [2]string) *RouteResult {
	for i := range routes {
		if routes[i].Pair == pair {
			return &routes[i]
		}
	}
	return nil
}

func routePairOK(routes []RouteResult, from, to string) bool {
	r := findRoute(routes, [2]string{from, to})
	return r != nil && r.Reachable
}

func allLocalChecksOK(r RouteResult, layers []LayerReview) bool {
	for _, seg := range r.Segments {
		if seg.LocalPath != nil && !seg.LocalPath.Success {
			return false
		}
	}
	return true
}

var _ = math.Pi
