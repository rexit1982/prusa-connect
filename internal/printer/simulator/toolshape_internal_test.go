package simulator

import (
	"encoding/json"
	"errors"
	"maps"
	"slices"
	"strconv"
	"testing"

	"github.com/stretchr/testify/require"
)

// The last release that sends the numbered shape.
const lastNumberedFirmware = "7.0.1"

func shapedPrinter(t *testing.T, cfg Config) *Printer {
	t.Helper()

	cfg.BaseURL = "http://127.0.0.1:1"

	p, err := New(cfg)
	if err != nil {
		t.Fatalf("new %s: %v", cfg.Model, err)
	}

	return p
}

func (p *Printer) frame() map[string]any {
	p.mu.Lock()
	defer p.mu.Unlock()

	return p.telemetryFields()
}

// printTo moves the printer to a print that is this many percent done.
func (p *Printer) printTo(percent int) {
	p.mu.Lock()
	defer p.mu.Unlock()

	p.state, p.job.frames, p.job.printed = statePrinting, fullProgress, percent
}

func jsonOf(t *testing.T, value any) string {
	t.Helper()

	encoded, err := json.Marshal(value)
	if err != nil {
		t.Fatal(err)
	}

	return string(encoded)
}

func TestAnUnknownToolShapeIsRefused(t *testing.T) {
	t.Parallel()

	if _, err := New(Config{Model: "MK4", ToolShape: "flat"}); !errors.Is(err, errToolShape) {
		t.Errorf("the error is %v, want %v", err, errToolShape)
	}
}

// What each model's firmware 8.0.0 writes of its tools. mmu and odometer are
// HAS_MMU2 and HAS_FILAMENT_TRACKER in its ProjectOptions.cmake, and heads is
// PhysicalToolIndex::count.
func treeModels() map[string]struct {
	heads         int
	mmu, odometer bool
} {
	type build = struct {
		heads         int
		mmu, odometer bool
	}

	return map[string]build{
		"MINI":          {heads: 1},
		"MK3.5":         {heads: 1, mmu: true},
		"MK3.5S":        {heads: 1, mmu: true},
		"MK3.9":         {heads: 1, mmu: true, odometer: true},
		"MK3.9S":        {heads: 1, mmu: true, odometer: true},
		"MK4":           {heads: 1, mmu: true, odometer: true},
		"MK4S":          {heads: 1, mmu: true, odometer: true},
		"CoreOne":       {heads: 1, mmu: true, odometer: true},
		"CoreOneL":      {heads: 1, mmu: true, odometer: true},
		"IX":            {heads: 1, odometer: true},
		"XL":            {heads: 5, odometer: true},
		"CoreOne_INDX":  {heads: 8, odometer: true},
		"CoreOneL_INDX": {heads: 8, odometer: true},
	}
}

// Each model on firmware 8.0.0 writes the members render_msg writes for it,
// each of them and no other. The names are the ones the firmware's own test
// expects (tests/unit/connect/render.cpp).
func TestEveryModelOnFirmware8WritesTheFirmwaresMembers(t *testing.T) {
	t.Parallel()

	builds := treeModels()

	models, err := Models()
	require.NoError(t, err)
	require.ElementsMatch(t, models, slices.Collect(maps.Keys(builds)), "a model has no row")

	for model, build := range builds {
		t.Run(model, func(t *testing.T) {
			t.Parallel()

			p := shapedPrinter(t, Config{Model: model, Firmware: TreeFirmware})

			info := p.infoData()
			require.Equal(t, build.heads, info["tool_count"])

			// The simulator leaves out transfer_paused and addon_power.
			require.ElementsMatch(t, []string{
				"firmware", "printer_type", "sn", "appendix", "fingerprint", "storages", "network_info", "tools",
				"tool_count",
			}, slices.Collect(maps.Keys(info)))

			inINFO := []string{"type", "features", "material_package_instance"}
			if build.mmu {
				inINFO = append(inINFO, "feeder")
			}

			inTelemetry := []string{
				"type", "active", "nozzle_temp", "nozzle_target_temp", "heatbreak_fan_rpm", "print_fan_rpm",
				"consumed_weight",
			}
			if build.odometer {
				inTelemetry = append(inTelemetry, "odometer_id", "odometer_e")
			}

			frame := p.frame()
			delete(frame, "chamber") // Only some models have one. See chamber_internal_test.go.
			require.ElementsMatch(t, []string{
				"temp_bed", "target_bed", "speed", "flow", "axis_x", "axis_y", "axis_z", "tools", "state",
			}, slices.Collect(maps.Keys(frame)))

			for h := range build.heads {
				id := strconv.Itoa(h)

				tool := treeTool(t, info["tools"], id)
				require.ElementsMatch(t, inINFO, slices.Collect(maps.Keys(tool)), "head %s in INFO", id)
				require.Equal(t, "FFF_PRINT_HEAD", tool["type"])

				read := treeTool(t, frame["tools"], id)
				require.ElementsMatch(t, inTelemetry, slices.Collect(maps.Keys(read)), "head %s in telemetry", id)
			}

			require.Len(t, info["tools"], build.heads)
			require.Len(t, frame["tools"], build.heads)
		})
	}
}

// The tools of a whole frame, value for value, on a printer with one head and
// on one with an MMU.
func TestTheToolsOfAFirmware8Frame(t *testing.T) {
	t.Parallel()

	mk4s := shapedPrinter(t, Config{Model: "MK4S", Firmware: TreeFirmware})

	require.JSONEq(t, `{"0": {"type": "FFF_PRINT_HEAD", "active": true, "nozzle_temp": 25, "nozzle_target_temp": null,
		"heatbreak_fan_rpm": 8000, "print_fan_rpm": 0, "consumed_weight": null, "odometer_id": 1, "odometer_e": 0}}`,
		jsonOf(t, mk4s.frame()["tools"]))

	mk4s.printTo(50)
	require.JSONEq(t, `{"0": {"type": "FFF_PRINT_HEAD", "active": true, "nozzle_temp": 215, "nozzle_target_temp": 215,
		"heatbreak_fan_rpm": 8000, "print_fan_rpm": 0, "consumed_weight": null, "odometer_id": 1, "odometer_e": 0}}`,
		jsonOf(t, mk4s.frame()["tools"]))

	mmu := shapedPrinter(t, Config{Model: "MK4S", Firmware: TreeFirmware, MMU: true}).frame()["tools"]

	require.JSONEq(t, `{"type": "FFF_PRINT_HEAD", "active": true, "nozzle_temp": 25, "nozzle_target_temp": null,
		"heatbreak_fan_rpm": 8000, "print_fan_rpm": 0, "feeder": {"mmu_progress_code": 0}}`,
		jsonOf(t, treeTool(t, mmu, "0")))

	for s := range mmuSlots {
		require.JSONEq(t, `{"type": "FFF_FEEDER_SLOT", "active": `+strconv.FormatBool(s == 0)+`,
			"consumed_weight": null, "odometer_id": 1, "odometer_e": 0}`,
			jsonOf(t, treeTool(t, mmu, "0."+strconv.Itoa(s))))
	}
}

// headsRead is each head of an XL frame, whichever shape it has: the
// temperature, the part fan, and which head is active, counted from 0.
func headsRead(t *testing.T, frame map[string]any) (temps []float64, fans []int, active int) {
	t.Helper()

	active = -1
	slot, numbered := frame["slot"].(map[string]any)

	for h := range xlTools {
		var tool map[string]any

		temp, fan := "temp", "fan_print"

		if numbered {
			tool = treeTool(t, slot, strconv.Itoa(h+1))
			active, _ = slot["active"].(int)
			active--
		} else {
			tool, temp, fan = treeTool(t, frame["tools"], strconv.Itoa(h)), "nozzle_temp", "print_fan_rpm"
			if tool["active"] == true {
				require.Equal(t, -1, active, "two heads are active")
				active = h
			}
		}

		degrees, _ := tool[temp].(float64)
		rpm, _ := tool[fan].(int)
		temps, fans = append(temps, degrees), append(fans, rpm)
	}

	return temps, fans, active
}

// A print walks an XL from head to head, and a parked head idles below its
// printing temperature. It does so on either firmware.
func TestAnXLChangesHeadsDuringAPrintInEitherShape(t *testing.T) {
	t.Parallel()

	for _, firmware := range []string{lastNumberedFirmware, TreeFirmware} {
		t.Run(firmware, func(t *testing.T) {
			t.Parallel()

			p := shapedPrinter(t, Config{Model: "XL", Firmware: firmware})

			for _, at := range []struct {
				percent, active int
				temps           []float64
				fans            []int
			}{
				{percent: 1, active: 0, temps: []float64{215, 210, 230, 175, 160}, fans: []int{6000, 0, 0, 0, 0}},
				{percent: 50, active: 2, temps: []float64{185, 210, 260, 175, 160}, fans: []int{0, 0, 6000, 0, 0}},
				{percent: 95, active: 4, temps: []float64{185, 210, 230, 175, 190}, fans: []int{0, 0, 0, 0, 6000}},
			} {
				p.printTo(at.percent)

				temps, fans, active := headsRead(t, p.frame())
				require.Equal(t, at.active, active, "the active head at %d%%", at.percent)
				require.Equal(t, at.temps, temps, "the temperatures at %d%%", at.percent)
				require.Equal(t, at.fans, fans, "the part fans at %d%%", at.percent)
			}
		})
	}
}

// T2 is the third head in either shape. Only the tree shape has a target for
// each head.
func TestAnM104NamingAToolHeatsThatHeadInEitherShape(t *testing.T) {
	t.Parallel()

	for _, firmware := range []string{lastNumberedFirmware, TreeFirmware} {
		t.Run(firmware, func(t *testing.T) {
			t.Parallel()

			p := shapedPrinter(t, Config{Model: "XL", Firmware: firmware})
			p.noteToolTarget([]byte("M104 T2 S200"))

			frame := p.frame()
			temps, _, _ := headsRead(t, frame)
			require.Equal(t, []float64{25, 26, 200, 28, 29}, temps)

			if firmware == TreeFirmware {
				require.InDelta(t, 200.0, treeTool(t, frame["tools"], "2")["nozzle_target_temp"], 0)
				require.Nil(t, treeTool(t, frame["tools"], "1")["nozzle_target_temp"])
			}
		})
	}
}

// Each head of an XL feeds filament while it prints, so each odometer has run
// its share of the job at the end.
func TestEachHeadsOdometerRunsWhileItPrints(t *testing.T) {
	t.Parallel()

	p := shapedPrinter(t, Config{Model: "XL", Firmware: TreeFirmware})

	for percent := 1; percent <= fullProgress; percent++ {
		p.printTo(percent)
		p.mu.Lock()
		p.feed(percent-1, percent)
		p.mu.Unlock()
	}

	fed := make([]float64, 0, len(xlTools))

	for h := range xlTools {
		odometer, _ := treeTool(t, p.frame()["tools"], strconv.Itoa(h))["odometer_e"].(float64)
		fed = append(fed, odometer)
	}

	// A head is picked at 20, 40, 60 and 80 percent, so the first has fed 19
	// steps and the last 21.
	require.Equal(t, []float64{
		19 * odometerMMPerPercent, 20 * odometerMMPerPercent, 20 * odometerMMPerPercent, 20 * odometerMMPerPercent,
		21 * odometerMMPerPercent,
	}, fed)
}
