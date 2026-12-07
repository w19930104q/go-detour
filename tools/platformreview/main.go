package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"time"
)

type ReviewReport struct {
	GeneratedAt string                     `json:"generated_at"`
	Parameters  map[string]interface{}     `json:"parameters"`
	Automatic   map[string]*ScenarioReport `json:"automatic_extended_neighbor_layer"`
	Explicit    *ExplicitReport            `json:"layered_grids_with_explicit_connections"`
	KeyFindings map[string]string          `json:"key_findings"`
}

func errString(s string) error { return errors.New(s) }

func writeFile(path string, data []byte) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	return os.WriteFile(path, data, 0o644)
}

func Run(outDir string) (*ReviewReport, error) {
	if err := os.MkdirAll(outDir, 0o755); err != nil {
		return nil, err
	}
	if err := writeOBJ(filepath.Join(outDir, "platforms.obj"), scenePlatforms("full")); err != nil {
		return nil, err
	}

	automatic := map[string]*ScenarioReport{}
	scenarios := []struct {
		key         string
		name        string
		variant     string
		filterMode  string
		errorCells  float32
		sensitivity bool
	}{
		{"full_chain", "full exact filter chain", "full", "chain", 0.2, true},
		{"full_no_ledge", "full without ledge safety", "full", "no_ledge", 0.2, false},
		{"full_no_clearance", "full without low-height clearance filter", "full", "no_clearance", 0.2, false},
		{"full_no_safety", "full with only low-hanging filter", "full", "no_safety", 0.2, false},
		{"full_none", "full with no filter chain", "full", "none", 0.2, false},
		{"no_high_chain", "remove high platform control", "no_high", "chain", 0.2, false},
		{"no_low_chain", "remove low platform control", "no_low", "chain", 0.2, false},
	}
	for _, sc := range scenarios {
		rep, err := runAutomaticScenario(sc.key, sc.variant, sc.filterMode, sc.errorCells, sc.sensitivity)
		if err != nil {
			return nil, fmt.Errorf("%s: %w", sc.key, err)
		}
		automatic[sc.key] = rep
	}

	explicit, err := runExplicit()
	if err != nil {
		return nil, err
	}

	rep := &ReviewReport{
		GeneratedAt: time.Now().UTC().Format(time.RFC3339),
		Parameters: map[string]interface{}{
			"build_bounds":                       [6]float32{0, 0, 0, 16, 6, 8},
			"grid_width_xz":                      0.25,
			"grid_height_y":                      0.2,
			"grid_cells_xz":                      [2]int32{64, 32},
			"agent_height":                       1.2,
			"agent_max_climb":                    1.8,
			"agent_radius":                       0,
			"max_slope_degrees":                  45,
			"walkable_height_cells":              6,
			"walkable_climb_cells":               9,
			"min_region_area":                    0,
			"merge_region_area":                  0,
			"contour_error_cells":                0.2,
			"contour_error_meters_if_cell_units": 0.05,
			"max_edge_length_cells":              0,
			"max_polygon_vertices":               6,
			"partition":                          "recast_monotone",
			"triangulation":                      "each square split on XZ min-to-max diagonal into two upward triangles",
		},
		Automatic: automatic,
		Explicit:  explicit,
		KeyFindings: map[string]string{
			"baseline_chain": "Exact chain retains only inset safe regions and produces three disconnected Detour polygons; all required cross-layer paths return PartialResult.",
			"disable_ledge":  "Removing ledge filtering restores compact cross-layer counts but merges L0+M into one projected quad and creates a fictitious long ramp; M's one packed direction chooses L0 and does not obtain a reverse M-to-LH layer link.",
			"explicit":       "Independent per-layer Recast grids preserve edge/headroom filtering; two bidirectional typed connectors with 1.6 m vertical delta and 0.5 m safe-portal XZ gap satisfy all required routes and direction controls.",
		},
	}

	data, err := json.MarshalIndent(rep, "", "  ")
	if err != nil {
		return nil, err
	}
	if err := writeFile(filepath.Join(outDir, "platform-review.json"), data); err != nil {
		return nil, err
	}
	writeSummary(filepath.Join(outDir, "summary.txt"), rep)
	return rep, nil
}

func writeSummary(path string, r *ReviewReport) {
	var b []byte
	b = append(b, "Platform representation review\n"...)
	b = append(b, "================================\n\n"...)
	for _, key := range []string{"full_chain", "full_no_ledge", "full_no_clearance", "full_no_safety", "full_none", "no_high_chain", "no_low_chain"} {
		s := r.Automatic[key]
		b = append(b, fmt.Sprintf("[%s] spans=%d regions=%d contours=%d polys=%d\n", key, s.CompactSpans, len(s.Regions), len(s.Contours), len(s.Polygons))...)
		for _, p := range s.Paths {
			if p.From < p.To || p.From == "L0" {
				b = append(b, fmt.Sprintf("  %s->%s reachable=%v partial=%v count=%d indices=%v\n", p.From, p.To, p.Success, p.Partial, p.Count, p.PolyIndices)...)
			}
		}
	}
	b = append(b, "\nExplicit layered grids + typed connectors\n"...)
	for k, v := range r.Explicit.Checks {
		b = append(b, fmt.Sprintf("  check %-55s %v\n", k, v)...)
	}
	_ = writeFile(path, b)
}

func main() {
	outDir := "out/platform-review"
	if len(os.Args) > 1 {
		outDir = os.Args[1]
	}
	rep, err := Run(outDir)
	if err != nil {
		fmt.Fprintln(os.Stderr, "review failed:", err)
		os.Exit(1)
	}
	fmt.Printf("wrote %s/platform-review.json and %s/platforms.obj\n", outDir, outDir)
	fmt.Printf("baseline required L0->M success=%v M->LH success=%v\n",
		rep.Automatic["full_chain"].Checks["required_L0->M"],
		rep.Automatic["full_chain"].Checks["required_M->LH"])
	fmt.Printf("explicit bidirectional required check=%v\n", rep.Explicit.Checks["selected_bidir_all_required_pairs"])
	if !rep.Explicit.Checks["selected_bidir_all_required_pairs"] {
		os.Exit(2)
	}
}
