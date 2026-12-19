package station

import "fmt"

// PlatformSetup creates hardware-platform-specific instruments (programmer, DUT identifier, UART)
// and assigns them to the InstrumentSet. Called by BuildInstrumentSet.
// Registered by chip family packages (nrf/, esp32/) at init() time.
type PlatformSetup func(flags *InstrumentFlags, baud int, set *InstrumentSet) error

// PlatformHooks lets chip-family packages (nrf/, esp32/) provide platform-specific
// behavior without hardcoding it in the generic station core.
type PlatformHooks struct {
	DetectProbes func() []ProbeInfo
	DoctorChecks func() []DoctorCheck
	Cleanup      func()
	ToolVersions func() map[string]string
	PythonDeps   func() []string
	HelpExamples func(bin string) string
}

type ProbeInfo struct {
	Backend string
	Serial  string
	Detail  string
}

type DoctorCheck struct {
	Name   string
	Detail string
	Status int // 0=OK, 1=WARN, 2=FAIL
}

var (
	platformSetups = map[string]PlatformSetup{}
	platformHooks  []PlatformHooks
)

func RegisterPlatformSetup(backend string, setup PlatformSetup) {
	platformSetups[backend] = setup
}

func RegisterPlatformHooks(hooks PlatformHooks) {
	platformHooks = append(platformHooks, hooks)
}

func registeredBackends() []string {
	var out []string
	for k := range platformSetups {
		out = append(out, k)
	}
	return out
}

func resolvePlatformSetup(backend string) (PlatformSetup, error) {
	if backend == "" || backend == "auto" {
		if len(platformSetups) == 1 {
			for _, s := range platformSetups {
				return s, nil
			}
		}
		for _, h := range platformHooks {
			if h.DetectProbes != nil {
				if probes := h.DetectProbes(); len(probes) > 0 {
					if s, ok := platformSetups[probes[0].Backend]; ok {
						return s, nil
					}
				}
			}
		}
		return nil, fmt.Errorf("no platform setup registered (import a platform package, e.g. _ \"anf-station-sdk/nrf\")")
	}
	if s, ok := platformSetups[backend]; ok {
		return s, nil
	}
	return nil, fmt.Errorf("unknown programmer backend: %q (registered: %v)", backend, registeredBackends())
}
