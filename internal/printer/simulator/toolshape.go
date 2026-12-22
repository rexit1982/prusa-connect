package simulator

import (
	"errors"
	"fmt"

	"github.com/prusa3d/prusa-connect/internal/printer/profile"
	"github.com/prusa3d/prusa-connect/sdk/connectorapi"
)

// ToolShape is how a printer describes its tools on the wire.
type ToolShape string

const (
	// ToolShapeByFirmware is the shape the reported firmware sends: the tree
	// from TreeFirmware on, and the numbered shape before it.
	ToolShapeByFirmware ToolShape = ""
	// ToolShapeNumbered is the shape of tools.go: slots and tools keyed from
	// "1" in INFO, and a slot block in telemetry.
	ToolShapeNumbered ToolShape = "numbered"
	// ToolShapeTree is the shape of tooltree.go: tool_count and tools keyed
	// "0" and "0.0" in INFO, and a tools object in telemetry.
	ToolShapeTree ToolShape = "tree"
)

// TreeFirmware is the first Buddy release that sends the tree shape, on every
// model. 7.0.1 is the last one that sends the numbered shape
// (src/connect/render.cpp of each release tag).
const TreeFirmware = "8.0.0"

// treeFirmwareRange is the firmware that sends the tree shape. It starts at the
// lowest prerelease of TreeFirmware, as the profiles start theirs.
//
//nolint:gochecknoglobals // a fixed range, read-only.
var treeFirmwareRange = profile.Range{From: TreeFirmware + "-0"}

// errToolShape is a ToolShape this package does not know.
var errToolShape = errors.New("the simulator does not know this tool shape")

// SendsToolTree reports whether firmware with this label sends the tree shape.
// It reads a label as the profiles do, build number and prerelease included. A
// label that is no version sends the numbered shape.
func SendsToolTree(firmware string) bool {
	return treeFirmwareRange.Contains(connectorapi.NewFirmwareLabel(firmware))
}

// speaksTree reports whether a printer with this config sends the tree shape.
func speaksTree(cfg Config) (bool, error) {
	switch cfg.ToolShape {
	case ToolShapeByFirmware:
		return SendsToolTree(cfg.Firmware), nil
	case ToolShapeNumbered:
		return false, nil
	case ToolShapeTree:
		return true, nil
	default:
		return false, fmt.Errorf("%w: %q", errToolShape, cfg.ToolShape)
	}
}
