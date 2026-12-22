package simulator_test

import (
	"maps"
	"slices"
	"testing"

	"github.com/prusa3d/prusa-connect/internal/printer/simulator"
)

// numberedXL and treeXL are the keys the INFO of an XL has its tools under.
//
//nolint:gochecknoglobals // two fixed lists, read-only.
var (
	numberedXL = []string{"1", "2", "3", "4", "5"}
	treeXL     = []string{"0", "1", "2", "3", "4"}
)

// The label chooses the shape of INFO on the wire, as each release sends it.
// 7.0.1 and 8.0.0 are neighbours: no Buddy release is between them.
func TestTheFirmwareLabelChoosesTheToolShape(t *testing.T) {
	t.Parallel()

	for _, tc := range []struct {
		firmware string
		shape    simulator.ToolShape
		tree     bool
	}{
		{firmware: ""},
		{firmware: "6.4.0"},
		{firmware: "6.9.2+16500"},
		{firmware: "7.0.1"},
		{firmware: "not a version"},
		{firmware: "8.0.0-RC1", tree: true},
		{firmware: "8.0.0", tree: true},
		{firmware: "8.0.3-BETA+17094", tree: true},
		{firmware: "9.2.1-alpha", tree: true},
		{firmware: "10.0.0", tree: true},
		{firmware: "6.4.0", shape: simulator.ToolShapeTree, tree: true},
		{firmware: "8.0.3", shape: simulator.ToolShapeNumbered},
	} {
		t.Run(tc.firmware+" "+string(tc.shape), func(t *testing.T) {
			t.Parallel()

			_, _, info := introduce(t, simulator.Config{Model: "XL", Firmware: tc.firmware, ToolShape: tc.shape})

			countKey, keys := "slots", numberedXL
			if tc.tree {
				countKey, keys = "tool_count", treeXL
			}

			if info[countKey] != 5.0 {
				t.Errorf("INFO has %s %v, want 5: %v", countKey, info[countKey], info)
			}

			tools, _ := info["tools"].(map[string]any)
			if got := slices.Sorted(maps.Keys(tools)); !slices.Equal(got, keys) {
				t.Errorf("INFO has its tools under %v, want %v", got, keys)
			}

			if tc.firmware != "" && info["firmware"] != tc.firmware {
				t.Errorf("INFO reports the firmware %v, want %q", info["firmware"], tc.firmware)
			}
		})
	}
}
