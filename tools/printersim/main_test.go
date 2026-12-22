package main

import (
	"strconv"
	"strings"
	"testing"
	"time"
)

func TestJobFrames(t *testing.T) {
	t.Parallel()

	cases := []struct {
		printFor, cadence time.Duration
		want              int
	}{
		{5 * time.Minute, time.Second, 300},
		{0, time.Second, 0},
		{time.Minute, 0, 0},
		{time.Millisecond, time.Second, 1},
	}

	for _, c := range cases {
		if got := jobFrames(c.printFor, c.cadence); got != c.want {
			t.Errorf("jobFrames(%v, %v) = %d, want %d", c.printFor, c.cadence, got, c.want)
		}
	}
}

// -tagged needs a model with an NFC reader, and gives each printer its own
// spool.
func TestBuildTagged(t *testing.T) {
	t.Parallel()

	opts := options{url: "http://127.0.0.1:1", model: "COREONE", serial: "SIM", count: 2, tagged: true}

	printers, err := build(opts, nil)
	if err != nil {
		t.Fatalf("build: %v", err)
	}

	first, _ := printers[0].Spool("0")
	second, _ := printers[1].Spool("0")

	if first.Tag == nil || second.Tag == nil || first.Tag.InstanceUUID == second.Tag.InstanceUUID {
		t.Errorf("the printers hold %+v and %+v, want two tagged spools", first.Tag, second.Tag)
	}

	opts.model = "MK4"
	if _, err = build(opts, nil); err == nil {
		t.Error("an MK4 took a tagged spool")
	}
}

// -filament reports the tree shape and puts the type in every head, one on an
// MK4S and five on an XL, so a change of filament has something to unload.
func TestBuildFilament(t *testing.T) {
	t.Parallel()

	for model, heads := range map[string]int{"MK4S": 1, "XL": 5} {
		opts := options{url: "http://127.0.0.1:1", model: model, serial: "SIM", count: 1, filament: "PETG"}

		printers, err := build(opts, nil)
		if err != nil {
			t.Fatalf("%s: build: %v", model, err)
		}

		for head := range heads + 1 {
			spool, ok := printers[0].Spool(strconv.Itoa(head))
			if want := head < heads; ok != want || (want && spool.Material != "PETG") {
				t.Errorf("%s: head %d holds %+v (a tool: %v), want PETG in %d heads", model, head, spool, ok, heads)
			}
		}
	}
}

// -model takes a model's firmware name, and -reported-model changes the name
// the printer reports while it stays the same model.
func TestBuildReportedModel(t *testing.T) {
	t.Parallel()

	for reported, want := range map[string]string{"": "COREONEINDX", "COREONE_INDX": "COREONE_INDX"} {
		opts := options{
			url: "http://127.0.0.1:1", model: "COREONEINDX", serial: "SIM", count: 1, reported: reported,
		}

		printers, err := build(opts, nil)
		if err != nil {
			t.Fatalf("-reported-model %q: build: %v", reported, err)
		}

		if got := printers[0].ReportedModel(); got != want {
			t.Errorf("-reported-model %q: the printer reports %q, want %q", reported, got, want)
		}

		if got := printers[0].Model().DeviceTypeID; got != "7.10.0" {
			t.Errorf("-reported-model %q: the type code is %q, want 7.10.0", reported, got)
		}
	}
}

// -firmware sets the label, and -mmu, -tagged and -filament report firmware 8
// unless it names one. A tagged spool and a filament need firmware 8.
func TestBuildFirmware(t *testing.T) {
	t.Parallel()

	for name, tc := range map[string]struct {
		opts options
		want string
	}{
		"no option":                   {want: "6.4.0-0"},
		"-firmware":                   {opts: options{firmware: "8.0.3"}, want: "8.0.3"},
		"-mmu":                        {opts: options{mmu: true}, want: "8.0.0"},
		"-tagged":                     {opts: options{tagged: true}, want: "8.0.0"},
		"-filament":                   {opts: options{filament: "PETG"}, want: "8.0.0"},
		"-mmu on 7.0.1":               {opts: options{mmu: true, firmware: "7.0.1"}, want: "7.0.1"},
		"-tagged on a real label":     {opts: options{tagged: true, firmware: "8.0.3-BETA+17094"}, want: "8.0.3-BETA+17094"},
		"-filament on a newer label":  {opts: options{filament: "PETG", firmware: "9.2.0"}, want: "9.2.0"},
		"-tagged on 7.0.1, refused":   {opts: options{tagged: true, firmware: "7.0.1"}},
		"-filament on 7.0.1, refused": {opts: options{filament: "PETG", firmware: "7.0.1"}},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			opts := tc.opts
			opts.url, opts.model, opts.serial, opts.count = "http://127.0.0.1:1", "COREONE", "SIM", 1

			printers, err := build(opts, nil)
			if tc.want == "" {
				if want := "need -firmware 8.0.0 or later, not 7.0.1"; err == nil ||
					!strings.Contains(err.Error(), want) {
					t.Fatalf("the error is %v, want one that says %q", err, want)
				}

				return
			}

			if err != nil {
				t.Fatalf("build: %v", err)
			}

			if got := printers[0].Firmware(); got != tc.want {
				t.Errorf("the printer reports firmware %q, want %q", got, tc.want)
			}
		})
	}
}
