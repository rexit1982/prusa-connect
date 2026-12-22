package simulator

import (
	"strconv"
)

// What a simulated printer says about its tools in the tree shape of the
// public Prusa architecture
// (https://specs.prusa3d.tech/architecture/#/printer_configuration, printer
// configuration and printer telemetry), as render_msg in
// src/connect/render.cpp of Buddy firmware 8.0.0 writes it. Older firmware
// sends the numbered shape in tools.go. See ToolShape for which one a printer
// sends.

// The types the firmware gives a tool, in INFO and in telemetry.
const (
	treeHeadType = "FFF_PRINT_HEAD"
	treeSlotType = "FFF_FEEDER_SLOT"
)

// treeHead is one head and the slots of the feeder on it, if any.
type treeHead struct {
	tool  simTool
	slots []string
}

// treeHeads is the printer's heads. Each XL head has no feeder, an MMU is a
// feeder on the one head, and FeederHeads asks for a feeder on every head.
func (p *Printer) treeHeads() []treeHead {
	if p.cfg.FeederHeads > 0 {
		slots := max(p.cfg.FeederSlots, 1)
		out := make([]treeHead, 0, p.cfg.FeederHeads)

		for h := range p.cfg.FeederHeads {
			head := treeHead{tool: p.fitted(h, simTool{nozzle: standardNozzle, hardened: h%2 == 1})}
			for s := range slots {
				head.slots = append(head.slots, mmuSlots[(h+s)%len(mmuSlots)])
			}

			out = append(out, head)
		}

		return out
	}

	if p.hasMMU() {
		return []treeHead{{tool: p.fitted(0, simTool{nozzle: standardNozzle}), slots: mmuSlots[:]}}
	}

	tools := p.tools()
	out := make([]treeHead, 0, len(tools))

	for _, tool := range tools {
		out = append(out, treeHead{tool: tool})
	}

	return out
}

// treeInfo writes tool_count and the tools object INFO carries.
func (p *Printer) treeInfo(into map[string]any) {
	heads := p.treeHeads()
	tools := map[string]any{}

	for h, head := range heads {
		id := strconv.Itoa(h)
		if p.headDisabled(h) {
			tools[id] = nil

			continue
		}

		entry := map[string]any{
			"type": treeHeadType,
			"features": map[string]any{
				"nozzle_diameter":  head.tool.nozzle,
				"nozzle_high_flow": head.tool.highFlow,
				"nozzle_hardened":  head.tool.hardened,
			},
		}

		// Only a build with MMU support names the feeder, null while no unit
		// is on.
		if CanTakeMMU(p.model.Name) {
			entry["feeder"] = nil
		}

		if len(head.slots) == 0 {
			if !p.cfg.NoMaterial {
				entry["material_package_instance"] = treeMaterial(p.filamentOf(id))
			}
		} else {
			entry["feeder"] = map[string]any{
				"type": "MMU", "model": "MMU3", "base_model": "MMU3", "slot_count": len(head.slots),
			}

			for s := range head.slots {
				slotID := id + "." + strconv.Itoa(s)
				slot := map[string]any{"type": treeSlotType}

				if !p.cfg.NoMaterial {
					slot["material_package_instance"] = treeMaterial(p.filamentOf(slotID))
				}

				tools[slotID] = slot
			}
		}

		tools[id] = entry
	}

	into["tool_count"] = len(heads)
	into["tools"] = tools
}

// treeReadings is what head h reads now. A machine with several heads reads as
// it does in the numbered shape. On any other the first head prints. The caller
// holds the lock.
func (p *Printer) treeReadings(h int, printing bool) headReading {
	if p.multiHead() {
		return p.headReadings(h, printing)
	}

	now := headReading{temp: ambientTemp}
	if printing {
		now.temp = printingNozzleTemp
	}

	if printing && h == 0 {
		now.target = printingNozzleTemp
	}

	// Heads made with FeederHeads differ, so a reader can tell them apart.
	now.temp += float64(h)

	return now
}

// treeTelemetry is the tools object of one telemetry frame. The picked head is
// active. Each head with a feeder has the slot the print has reached loaded
// into it, or out of a print the slot the last load reached, so a head that
// is not picked still has an active slot, as the architecture marks it. The
// caller holds the lock.
func (p *Printer) treeTelemetry(printing bool) map[string]any {
	heads := p.treeHeads()
	tools := map[string]any{}

	for h, head := range heads {
		id := strconv.Itoa(h)
		if p.headDisabled(h) {
			tools[id] = nil

			continue
		}

		now := p.treeReadings(h, printing)
		entry := map[string]any{
			"type":               treeHeadType,
			"active":             h == p.pickedHead(printing),
			"nozzle_temp":        now.temp,
			"nozzle_target_temp": nil,
			"print_fan_rpm":      now.fanPrint,
			"heatbreak_fan_rpm":  xlFanHotend,
		}

		if now.target > 0 {
			entry["nozzle_target_temp"] = now.target
		}

		p.heatForFilament(entry, h)
		tools[id] = entry

		if len(head.slots) == 0 {
			p.filamentReadings(entry, p.filamentOf(id))

			continue
		}

		code, command := p.mmuWork(printing && h == 0)
		unit := map[string]any{"mmu_progress_code": code}

		if command != "" {
			unit["mmu_command_in_progress"] = command
		}

		entry["feeder"] = unit

		loaded := min(p.loadedSlot, len(head.slots)-1)
		if printing {
			loaded = min(p.progress()*len(head.slots)/fullProgress, len(head.slots)-1)
		}

		for s := range head.slots {
			slotID := id + "." + strconv.Itoa(s)
			slot := map[string]any{"type": treeSlotType, "active": s == loaded}
			p.filamentReadings(slot, p.filamentOf(slotID))
			tools[slotID] = slot
		}
	}

	return tools
}
