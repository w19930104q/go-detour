package main

import (
	"os"
	"path/filepath"
	"testing"
)

func TestPlatformReviewVerification(t *testing.T) {
	dir := t.TempDir()
	rep, err := Run(dir)
	if err != nil {
		t.Fatalf("Run review: %v", err)
	}

	for _, name := range []string{"platform-review.json", "platforms.obj", "summary.txt"} {
		if _, err := os.Stat(filepath.Join(dir, name)); err != nil {
			t.Fatalf("expected artifact %s: %v", name, err)
		}
	}

	chain := rep.Automatic["full_chain"]
	if chain == nil {
		t.Fatal("missing full_chain scenario")
	}
	for _, pair := range [][2]string{{"L0", "M"}, {"M", "L0"}, {"M", "LH"}, {"LH", "M"}} {
		key := "required_" + pair[0] + "->" + pair[1]
		if chain.Checks[key] {
			t.Fatalf("exact safety chain unexpectedly connected %s", key)
		}
	}
	if len(chain.Contours) != 3 || len(chain.Polygons) != 3 {
		t.Fatalf("exact chain should leave three layer regions/polygons, got contours=%d polys=%d", len(chain.Contours), len(chain.Polygons))
	}

	noLedge := rep.Automatic["full_no_ledge"]
	if len(noLedge.Regions) != 2 || len(noLedge.Polygons) != 2 {
		t.Fatalf("disabling ledge filtering should merge L0/M projection, got regions=%d polys=%d", len(noLedge.Regions), len(noLedge.Polygons))
	}

	explicit := rep.Explicit
	if !explicit.Checks["selected_bidir_all_required_pairs"] {
		t.Fatal("explicit bidirectional layered representation did not pass all required routes")
	}
	if !explicit.Checks["control_no_high_L0_M_bidir"] {
		t.Fatal("no-high control failed")
	}
	if !explicit.Checks["control_no_low_M_LH_bidir"] {
		t.Fatal("no-low control failed")
	}
	if !explicit.Checks["direction_up_only_blocks_downward"] || !explicit.Checks["direction_down_only_blocks_upward"] {
		t.Fatal("directional connector matrix did not enforce orientation")
	}
	for _, c := range explicit.Connectors {
		if !c.ClimbAllowed || c.DyWorld > 1.8+1e-6 {
			t.Fatalf("connector %s exceeds climb limit: %+v", c.ID, c)
		}
	}
}
