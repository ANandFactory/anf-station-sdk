# anf-station-sdk

Go SDK for building hardware test stations on the AnandFactory platform. Provides reusable instrument interfaces, test runner, CLI orchestration, and platform integration — so product repos only need to define their test phases.

## Packages

| Package | Purpose |
|---------|---------|
| `station` | Core: instrument interfaces, InstrumentSet lifecycle, RunContext, test results, config, reports, platform upload |
| `nrf` | nRF5340/nRF53 family: J-Link programmer, nrfutil flash, FICR/UICR identity, UART |
| `esp32` | ESP32-S3 family: esptool programmer, USB CDC serial, eFuse identity |

## Quick Start

### 1. Create your product repo

```
my-test-station/
├── go.mod
├── sdk/anf-station-sdk/       # git submodule
├── sdk/anandfactory-sdk/      # git submodule
├── phases/
│   └── fct/
│       └── phase.go           # your test logic
├── cmd/
│   └── fct/
│       └── main.go            # entry point
└── config.yaml
```

### 2. Set up go.mod

```
module my-test-station

go 1.25.0

require (
    github.com/basedhardware/anf-station-sdk v0.0.0
    anandfactory/sdk v0.0.0
)

replace github.com/basedhardware/anf-station-sdk => ./sdk/anf-station-sdk
replace anandfactory/sdk => ./sdk/anandfactory-sdk
```

### 3. Write a phase

```go
package fct

import (
    "fmt"
    "github.com/basedhardware/anf-station-sdk/station"
    "github.com/basedhardware/anf-station-sdk/nrf"
)

//go:embed embed/app.hex
var appHex []byte

type Phase struct{}

func New() *Phase { return &Phase{} }

func (p *Phase) Info() station.PhaseInfo {
    return station.PhaseInfo{
        ID:       "fct",
        Name:     "FCT",
        FullName: "Functional Test",
        Capabilities: station.Capabilities{
            Programmer:    station.Required,
            DUTIdentifier: station.Required,
            UART:          station.Required,
        },
        FirmwareImages: map[string][]byte{
            "app": appHex,
        },
    }
}

func (p *Phase) Run(ctx *station.RunContext) (*station.PhaseResult, error) {
    // 1. Preflight — verify device identity
    preflight, err := ctx.Preflight()
    if err != nil {
        return &station.PhaseResult{Results: []station.TestResult{preflight}}, err
    }

    // 2. Flash firmware
    flash, err := ctx.Flash(p.Info().FirmwareImages)
    if err != nil {
        return &station.PhaseResult{Results: []station.TestResult{preflight, flash}}, err
    }

    // 3. Run UART autotest
    _, uartResults, meta, err := ctx.RunUARTTest(station.UARTConfig{
        Commands:   []string{"autotest"},
        StartMark:  "[AUTOTEST START]",
        EndPrefix:  "[AUTOTEST",
        MetaPrefix: "[META]",
    })

    result := &station.PhaseResult{
        Results: append([]station.TestResult{preflight, flash}, uartResults...),
        Meta:    meta,
    }
    return result, err
}

func (p *Phase) Doctor() {
    fmt.Println("Checking prerequisites...")
    nrf.Doctor()
}
```

### 4. Entry point

The SDK does not provide a `main()` wrapper — your binary creates a `RunContext`, wires instruments, and calls `phase.Run(ctx)`. See your product repo's orchestrator for the full pattern.

```go
package main

import (
    "context"
    "fmt"
    "my-test-station/phases/fct"
    "github.com/basedhardware/anf-station-sdk/station"
)

func main() {
    phase := fct.New()
    info := phase.Info()

    ctx := &station.RunContext{
        DutID:   "bench",
        Board:   "5.0",
        Timeout: 60,
        Baud:    115200,
        Instruments: &station.InstrumentSet{
            // Wire your instruments here
        },
    }

    result, err := phase.Run(ctx)
    if err != nil {
        fmt.Printf("FAIL: %v\n", err)
        return
    }
    fmt.Printf("%s: %s (%d tests)\n", info.Name, result.Verdict(), len(result.Results))
}
```

Product repos typically have their own orchestrator that handles CLI flags, config loading, instrument setup, report generation, and platform upload. The SDK provides the building blocks; orchestration is product-specific.

### 5. Build and run

```bash
go build -o my-fct ./cmd/fct/
./my-fct run                     # flash + test + report
./my-fct run --no-flash          # test only
./my-fct run --no-upload         # skip platform upload
./my-fct doctor                  # check prerequisites
./my-fct describe                # show build info
```

## Instruments

The SDK defines instrument interfaces in `station/instrument.go`. Products wire implementations via CLI flags or config.

| Interface | What it does | Implementations |
|-----------|-------------|-----------------|
| `Programmer` | Debug probe: flash, recover, reset, verify, memory read/write | `nrf.JLinkProgrammer`, `nrf.NrfutilProgrammer`, `esp32.EsptoolProgrammer` |
| `DUTIdentifier` | Read device identity: chip UID, serial, board rev, hardware IDs | `nrf.JLinkDUTIdentifier`, `esp32.EsptoolIdentifier` |
| `UARTTransport` | Serial command/response with DUT | `nrf.JLinkUART`, `esp32.USBCDCTransport` |
| `BLEHost` | BLE central: scan, connect, GATT | `station.AndroidBLEHost`, `station.BleakBridgeBLEHost` |
| `AudioOutput` | Play WAV files, tones | `station.AndroidAudioOutput` |
| `Camera` | Capture images for visual verification | `station.AndroidCamera` |
| `PowerProfiler` | Current measurement via external analyzer | `station.PPK2Profiler` |

All instruments implement the base `Instrument` interface:

```go
type Instrument interface {
    Name() string
    Open(ctx context.Context) error
    Close() error
    IsOpen() bool
}
```

`InstrumentSet` holds all instruments for a station and manages their lifecycle:

```go
set := &station.InstrumentSet{
    Programmer:    nrf.NewJLinkProgrammer("69730329"),
    DUTIdentifier: nrf.NewJLinkDUTIdentifier("69730329"),
    UART:          nrf.NewJLinkUART("/dev/tty.usbmodem0069730329011"),
}

// Open all, use, then close all
set.OpenAll(ctx)
defer set.CloseAll()

// Check a phase's requirements are met
err := set.CheckCapabilities(phase.Info().Capabilities)
```

### Adding a custom instrument

Custom instruments live in your product repo, not the SDK:

```go
type MyLaserSensor struct {
    port   string
    isOpen bool
}

func (s *MyLaserSensor) Name() string                    { return "laser:" + s.port }
func (s *MyLaserSensor) Open(ctx context.Context) error  { /* connect */ return nil }
func (s *MyLaserSensor) Close() error                    { /* disconnect */ return nil }
func (s *MyLaserSensor) IsOpen() bool                    { return s.isOpen }
func (s *MyLaserSensor) Measure() (float64, error)       { /* read */ return 0, nil }
```

### nRF Quick Start

```go
import "github.com/basedhardware/anf-station-sdk/nrf"

// Flash firmware (file paths, not []byte)
err := nrf.FlashDevice("69730329", "/tmp/app.hex", "/tmp/net.hex", station.FlashOpts{
    PreserveState: true,  // sector erase to keep UICR serial
})

// Read device identity via J-Link memory reads
id := nrf.NewJLinkDUTIdentifier("69730329")
id.Open(ctx)
serial := id.ReadSerial()
chipUID := id.ReadChipUID()
```

### ESP32 Quick Start

```go
import "github.com/basedhardware/anf-station-sdk/esp32"

// Flash firmware via esptool
prog := esp32.NewEsptoolProgrammer("/dev/tty.usbmodem1101")
prog.Open(ctx)
prog.Flash([]string{"/tmp/firmware.bin"}, station.FlashOpts{})

// Read identity via eFuse MAC
ident := esp32.NewEsptoolIdentifier("/dev/tty.usbmodem1101")
ident.Open(ctx)
mac := ident.ReadChipUID()

// Serial communication via USB CDC
uart := esp32.NewUSBCDCTransport("/dev/tty.usbmodem1101", 115200)
uart.Open(ctx)
uart.Send("AT\r\n")
line, _ := uart.ReadLine()
```

## Platform Integration

The SDK integrates with the AnandFactory platform via the `anandfactory/sdk` package:

- **Result upload** — test results encrypted and uploaded after each run
- **Transcription** — speech-to-text via platform STT providers
- **Vision** — board detection via platform vision API
- **Releases** — manage firmware versions and deployments

Configure via build-time ldflags (see your product's Makefile) or `config.yaml`:

```yaml
platform:
  base_url: "https://platform.anandfactory.com"
  token: "..."
  programs:
    fct: "uuid-here"
```

## Companion App

The SDK includes an Android companion app (`anf-instrument.apk`) that provides BLE, audio, and camera instruments over a single WebSocket connection on port 8585. The SDK manages app lifecycle automatically:

- Install/upgrade on first run
- ADB port forward setup
- WebSocket connection management
- Graceful teardown

## Contributing to the SDK

### What belongs in the SDK

- Instrument interfaces and drivers usable by multiple products
- New chip family support (new top-level package, e.g. `stm32/`)
- Station infrastructure: config, reports, results, identity, upload
- Bug fixes and performance improvements

### What stays in product repos

- Test phases (sequences, firmware embeds, thresholds)
- Product-specific BOM tests and UART autotest firmware
- Custom instruments only used by one product
- Orchestrator / CLI entry point (flags, config loading, report generation)

### Workflow

```bash
# 1. Clone
git clone ssh://vps/home/claude/git/anf-station-sdk.git
cd anf-station-sdk

# 2. Set up anandfactory/sdk dependency
git clone ssh://vps/home/claude/git/anandfactory-sdk.git /tmp/anandfactory-sdk
# go.mod already has: replace anandfactory/sdk => /tmp/anandfactory-sdk

# 3. Develop
git checkout -b feat/my-change
# make changes
go build ./...
go vet ./...

# 4. Test in a product repo
cd ~/my-test-station
cd sdk/anf-station-sdk && git checkout feat/my-change && cd ../..
go build ./...
make dev PHASE=fct   # run on hardware

# 5. Push and get reviewed
git push origin feat/my-change
# PR reviewed by SDK maintainer
```

### Module path

The SDK module path is `github.com/basedhardware/anf-station-sdk`. Product repos reference it via `replace` directives pointing to a git submodule:

```
replace github.com/basedhardware/anf-station-sdk => ./sdk/anf-station-sdk
```

The `anandfactory/sdk` platform client uses a local module path with a replace directive:

```
replace anandfactory/sdk => ./sdk/anandfactory-sdk
```

## Directory Structure

```
anf-station-sdk/
├── station/                    # core library
│   ├── iface.go                   # Phase, PhaseInfo, PhaseResult, Capabilities
│   ├── instrument.go              # instrument interfaces, InstrumentSet, lifecycle
│   ├── instrument_adb.go          # Android: BLE, audio, camera via companion app
│   ├── instrument_ppk2.go         # PPK2 power profiler
│   ├── instrument_registry.go     # instrument spec parsing
│   ├── ble_ws_client.go           # WebSocket BLE client
│   ├── ble_ws_types.go            # WebSocket protocol types
│   ├── ble_bridge.go              # Python bleak BLE bridge (macOS)
│   ├── context.go                 # RunContext: preflight, flash, UART, scripts
│   ├── phase.go                   # PhaseConfig
│   ├── config.go                  # Viper config loading
│   ├── report.go                  # HTML report generation
│   ├── results.go                 # TestResult types
│   ├── setup_results.go           # helper constructors for setup/measured results
│   ├── upload.go                  # platform upload + age encryption
│   ├── platform.go                # platform client singleton
│   ├── transcribe.go              # STT integration
│   ├── companion.go               # companion app lifecycle (install, forward, health)
│   ├── audio.go                   # audio playback helpers
│   ├── audio_embed.go             # embedded reference audio (speech, wake tone)
│   ├── describe.go                # describe command (build info, firmware hashes)
│   ├── firmware.go                # firmware hash utilities
│   ├── identity.go                # device identity resolution
│   ├── vars.go                    # build-time variables (ldflags)
│   ├── buildinfo.go               # version info
│   └── embed/                     # embedded assets
│       ├── ble_bridge.py              # bleak BLE bridge script
│       ├── ppk2_server.py             # PPK2 WebSocket bridge
│       ├── companion/anf-instrument.apk
│       └── audio/                     # reference audio files
├── nrf/                        # nRF5340/nRF53 family
│   ├── flash.go                   # FlashDevice: sector/full erase, APP+NET
│   ├── instrument_jlink.go        # JLinkProgrammer, JLinkDUTIdentifier, JLinkUART
│   ├── instrument_nrfutil.go      # NrfutilProgrammer (nrfutil device program)
│   ├── jlink_uart.go              # J-Link VCOM info
│   ├── serial.go                  # serial number generation
│   ├── reprovision.go             # UICR re-provisioning
│   └── doctor.go                  # prerequisite checks (nrfjprog, nrfutil)
├── esp32/                      # ESP32-S3 family
│   ├── esptool.go                 # EsptoolProgrammer, EsptoolIdentifier
│   ├── usbcdc.go                  # USBCDCTransport (USB CDC serial)
│   └── doctor.go                  # prerequisite checks (esptool)
├── go.mod
└── go.sum
```
