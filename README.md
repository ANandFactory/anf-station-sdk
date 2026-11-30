# anf-station-sdk

Go SDK for building hardware test stations on the AnandFactory platform. Provides reusable instrument interfaces, test runner, CLI orchestration, and platform integration — so product repos only need to define their test phases.

## Packages

| Package | Purpose |
|---------|---------|
| `station` | Core: instrument interfaces, InstrumentSet, RunContext, TestNode tree, test results, config, reports, platform upload |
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
    anf-station-sdk v0.0.0
    anandfactory/sdk v0.0.0
)

replace anf-station-sdk => ./sdk/anf-station-sdk
replace anandfactory/sdk => ./sdk/anandfactory-sdk
```

### 3. Write a phase

```go
package fct

import (
    "fmt"
    "anf-station-sdk/station"
    "anf-station-sdk/nrf"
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
    for _, c := range nrf.RunDoctorChecks() {
        label := "OK"
        if c.Status != 0 {
            label = "FAIL"
        }
        fmt.Printf("  [%s] %s — %s\n", label, c.Name, c.Detail)
    }
}
```

### 4. Entry point

`station.RunSingle()` gives your binary a full manufacturing CLI — config loading, instrument auto-detection, flash, test, encrypt, upload, doctor, describe, dump, and more.

```go
package main

import (
    "my-test-station/phases/fct"
    "anf-station-sdk/station"
    _ "anf-station-sdk/nrf" // registers J-Link/nrfutil instrument factories
)

func init() {
    station.SetProduct(station.ProductConfig{
        Name:         "My Product",
        PartNumber:   "MY-PROD-NRF5340",
        ShortName:    "MyProd",
        EnvPrefix:    "MY",        // MY_STATION_ID, MY_CONFIG, etc.
        ConfigEnvVar: "MY_CONFIG", // env var for config file path
        ConfigDir:    "my-test-station",
    })
}

func main() { station.RunSingle(fct.New()) }
```

The blank import `_ "anf-station-sdk/nrf"` registers J-Link and nrfutil instrument factories. The SDK auto-detects connected hardware and wires instruments from CLI flags and config.

For multi-phase binaries (manufacturing pipeline):

```go
func main() {
    station.RunMultiV2("my-mfg", []station.Phase{
        provision.New(), fct.New(), system.New(), flashgolden.New(),
    })
}
```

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
import "anf-station-sdk/nrf"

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
import "anf-station-sdk/esp32"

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

## TestNode Tree

Tests are organized as a tree using `TestNode`. The `Walk` engine traverses depth-first, checks capability requirements, runs Setup/Teardown lifecycle, and respects `--only`/`--skip` tag filters.

```go
import "anf-station-sdk/station"

func buildTree(ctx *station.RunContext) *station.TestNode {
    return &station.TestNode{
        ID: "system", Name: "System Test",
        Children: []*station.TestNode{
            {
                ID: "power", Name: "Power Tests", Tag: "power",
                Children: []*station.TestNode{
                    {
                        ID: "3v3", Name: "3V3 Rail",
                        Requires: []station.Capability{station.CapUART},
                        Run: func(nc *station.NodeCtx) {
                            // measure voltage, report result
                            nc.AddResult(station.TestResult{
                                TestID: "voltage_3v3", Group: "Power",
                                Verdict: "PASS", Detail: "3.28V",
                            })
                        },
                    },
                },
            },
            {
                ID: "ble", Name: "BLE Tests", Tag: "ble",
                Requires: []station.Capability{station.CapBLE},
                Children: []*station.TestNode{
                    {ID: "scan", Name: "BLE Scan", Run: testScan},
                    {ID: "connect", Name: "BLE Connect", Run: testConnect},
                },
            },
        },
    }
}

// In your Phase.Run():
func (p *Phase) Run(ctx *station.RunContext) (*station.PhaseResult, error) {
    nc := station.NewNodeCtx(ctx)
    tree := buildTree(ctx)
    nr := station.Walk(tree, nc)

    return &station.PhaseResult{
        Results: nc.Results,
        Meta:    nc.Meta,
    }, nil
}
```

Nodes with unmet capabilities are skipped (not failed). Use `--only ble` or `--skip power` to filter by tag.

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
- Product-specific CLI commands (register via `station.RegisterCommand`)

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

The SDK module path is `anf-station-sdk`. Product repos reference it via `replace` directives pointing to a git submodule:

```
replace anf-station-sdk => ./sdk/anf-station-sdk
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
│   ├── instrument_macos.go        # macOS: BLE (bleak bridge), audio (afplay), camera
│   ├── instrument_ppk2.go         # PPK2 power profiler
│   ├── instrument_factory.go      # PlatformSetup registry (nrf/esp32 register at init)
│   ├── instrument_flags.go        # InstrumentSpec, InstrumentFlags, BuildInstrumentSet
│   ├── instrument_registry.go     # VisionCalibration
│   ├── product.go                 # ProductConfig — product-level customization
│   ├── orchestrator.go            # RunSingle, RunMultiV2, CLI framework
│   ├── viper.go                   # Viper config: YAML + env + flags, ConfigToRunContext
│   ├── serial.go                  # serial port listing, auto-detection
│   ├── ble_ws_client.go           # WebSocket BLE client
│   ├── ble_ws_types.go            # WebSocket protocol types
│   ├── ble_bridge.go              # Python bleak BLE bridge (macOS)
│   ├── context.go                 # RunContext: preflight, flash, UART, scripts
│   ├── testnode.go                # TestNode tree, Walk engine, NodeCtx, Capability
│   ├── phase.go                   # PhaseConfig
│   ├── config.go                  # config helpers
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
│   ├── register.go                # init() — registers J-Link/nrfutil instrument factories
│   ├── flash.go                   # FlashDevice: sector/full erase, APP+NET
│   ├── instrument_jlink.go        # JLinkProgrammer, JLinkDUTIdentifier, JLinkUART
│   ├── instrument_nrfutil.go      # NrfutilProgrammer (nrfutil device program)
│   ├── smp.go                     # MCUboot OTA over BLE (SMP protocol)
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
