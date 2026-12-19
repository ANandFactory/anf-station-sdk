// Example phase — copy to your product repo as phases/fct/phase.go
//
// Standard pattern: embed PhaseCtx, declare capabilities, flash,
// run UART autotest, return results.
package fct

import (
	"fmt"

	"anf-station-sdk/station"
)

//go:embed embed/merged.hex
var appHex []byte

//go:embed embed/merged_CPUNET.hex
var netHex []byte

type Phase struct{ station.PhaseCtx }

func New() *Phase { return &Phase{} }

func (p *Phase) Info() station.PhaseInfo {
	return station.PhaseInfo{
		ID:       "fct",
		Name:     "FCT",
		FullName: "Functional Component Test",
		Stage:    "fct",
		Purpose:  "Validate all hardware components via on-chip self-test",
		Capabilities: station.Capabilities{
			Programmer:    station.Required,
			DUTIdentifier: station.Required,
			UART:          station.Required,
		},
		FirmwareImages: map[string][]byte{
			"app": appHex,
			"net": netHex, // omit if single-core
		},
	}
}

func (p *Phase) Run(ctx *station.RunContext) error {
	info := p.Info()

	// 1. Preflight — read device identity, verify it's provisioned
	if _, err := ctx.Preflight(); err != nil {
		return err
	}

	// 2. Create run directory for artifacts
	if err := ctx.CreateRunDir(info.ID); err != nil {
		return fmt.Errorf("create run dir: %w", err)
	}
	ctx.PrintHeader(info.Name, info.FullName)

	// 3. Flash firmware
	if err := ctx.Flash(info.FirmwareImages); err != nil {
		return err
	}

	// 4. Run UART autotest — results and meta added to PhaseCtx automatically
	_, _, _, err := ctx.RunUARTTest(station.UARTConfig{
		Commands:   []string{"autotest"},
		StartMark:  "[AUTOTEST START]",
		EndPrefix:  "[AUTOTEST",
		MetaPrefix: "[META]",
	})
	return err
}

func (p *Phase) Doctor() {
	fmt.Println("Checking FCT prerequisites...")
	station.RunPlatformDoctorChecks()
	station.CheckPython()
}
