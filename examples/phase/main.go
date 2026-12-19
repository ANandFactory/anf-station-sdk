// Example entry point — copy to your product repo as cmd/fct/main.go
package main

import (
	"my-test-station/phases/fct"

	"anf-station-sdk/station"
	_ "anf-station-sdk/nrf" // registers J-Link/nrfutil instrument factories
	// _ "anf-station-sdk/esp32" // uncomment for ESP32 products
)

func init() {
	station.SetProduct(station.ProductConfig{
		Name:       "My Product",
		PartNumber: "MY-PROD-NRF5340",
		ShortName:  "MyProd",
	})
}

func main() { station.RunSingle(fct.New()) }

// For a multi-phase manufacturing pipeline, create an aggregate phase:
//
//   // phases/mfg/phase.go
//   type mfgPhase struct {
//       station.PhaseCtx
//       steps []station.Phase
//   }
//
//   func New() station.Phase {
//       return &mfgPhase{steps: []station.Phase{
//           provision.New(), fct.New(), system.New(), flashgolden.New(),
//       }}
//   }
//
//   func (p *mfgPhase) Run(ctx *station.RunContext) error {
//       for _, step := range p.steps {
//           step.Init(ctx)
//           if err := step.Run(ctx); err != nil {
//               break
//           }
//           for _, r := range step.TestResults() {
//               station.PrefixGroup(&r, step.Info().Name)
//               p.AddResult(r)
//           }
//       }
//       return nil
//   }
//
//   // cmd/mfg/main.go
//   func main() { station.RunSingle(mfg.New()) }
