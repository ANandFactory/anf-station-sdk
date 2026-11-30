# anf-station-sdk

Go SDK for building hardware test stations on the AnandFactory platform. Provides reusable instrument interfaces, test runner, CLI orchestration, and platform integration — so product repos only need to define their test phases.

## Packages

| Package | Purpose |
|---------|---------|
| `station` | Core: instrument interfaces, test runner, TestNode tree, CLI orchestrator, config, reports, platform upload |
| `nrf` | nRF5340/nRF53 family: J-Link probe, nrfutil flash, FICR/UICR, UART |
| `esp32` | ESP32-S3 family: esptool flash, USB CDC serial |

## Quick Start

### 1. Create your product repo

```
my-test-station/
├── go.mod
├── sdk/anf-station-sdk/    # git submodule
├── sdk/anandfactory-platform/  # git submodule
├── phases/
│   └── fct/
│       └── phase.go        # your test logic
├── cmd/
│   └── fct/
│       └── main.go         # entry point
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
replace anandfactory/sdk => ./sdk/anandfactory-platform/sdk/go
```

### 3. Write a phase

```go
package fct

import (
    "anf-station-sdk/station"
    "anf-station-sdk/nrf"
)

//go:embed embed/app.hex
var appHex []byte

type Phase struct{}

func New() *Phase { return &Phase{} }

func (p *Phase) Name() string    { return "fct" }
func (p *Phase) Version() string { return "1.0.0" }

func (p *Phase) Capabilities() station.Capabilities {
    return station.Capabilities{
        Probe: station.Required,
        UART:  station.Required,
    }
}

func (p *Phase) BuildTree(ctx *station.RunContext) *station.TestNode {
    return &station.TestNode{
        ID: "fct", Name: "Functional Test",
        Children: []*station.TestNode{
            {
                ID: "flash", Name: "Flash Firmware",
                Run: func(nc *station.NodeCtx) {
                    nrf.FlashDevice(ctx.ProbeSerial, appHex, nil)
                },
            },
            {
                ID: "voltage", Name: "3V3 Rail",
                Requires: []station.Capability{station.CapUART},
                Run: func(nc *station.NodeCtx) {
                    // read UART, check voltage, report result
                    nc.Report(station.TestResult{
                        TestID: "voltage_3v3", Group: "Power",
                        Measured: 3.28, LowerLimit: 3.1, UpperLimit: 3.5,
                        Units: "V", Verdict: "PASS",
                    })
                },
            },
        },
    }
}
```

### 4. Entry point

```go
package main

import (
    "my-test-station/phases/fct"
    "anf-station-sdk/station"
)

func main() { station.RunSingle(fct.New()) }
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

The SDK defines instrument interfaces. Products wire them via CLI flags or config.yaml.

| Interface | What it does | Implementations |
|-----------|-------------|-----------------|
| `Probe` | Debug probe (flash, reset) | `nrf.JLinkProbe`, `esp32.ESPTool` |
| `UART` | Serial communication | `nrf.JLinkUART`, `esp32.USBCDC` |
| `BLEHost` | BLE scan, connect, GATT | `station.AndroidBLEHost`, `station.BleakBridgeHost` |
| `AudioOutput` | Play WAV, tones | `station.AndroidAudioOutput` |
| `Camera` | Capture images | `station.AndroidCamera` |
| `PowerProfiler` | Current measurement | `station.PPK2Profiler` |

### Adding a custom instrument

Custom instruments live in your product repo, not the SDK:

```go
type MyLaserSensor struct { port string }

func (s *MyLaserSensor) Name() string              { return "laser:" + s.port }
func (s *MyLaserSensor) Open(ctx context.Context) error  { /* connect */ }
func (s *MyLaserSensor) Close() error                     { /* disconnect */ }
func (s *MyLaserSensor) IsOpen() bool                     { return true }
func (s *MyLaserSensor) Measure() (float64, error)        { /* read */ }
```

Register in your InstrumentSet, use in your test tree.

## CLI

Every binary built with the SDK gets these commands for free:

```
my-fct run [flags]          # run the test pipeline
my-fct run --no-flash       # skip firmware flash
my-fct run --no-upload      # skip platform upload
my-fct run --no-encrypt     # skip result encryption
my-fct doctor               # check all prerequisites
my-fct describe             # show version, embedded firmware hashes
my-fct play-audio <wav>     # play audio on companion device
my-fct stop-audio           # stop audio playback
my-fct calibrate            # camera/board calibration
```

### Instrument flags

```
--probe jlink:69730329      # J-Link with serial
--uart /dev/tty.usbmodem    # explicit UART port
--ble android               # BLE via companion app
--audio android             # audio via companion app
--camera android            # camera via companion app
--power ppk2:FAC414B4A86C2  # PPK2 power profiler
```

Or set in `config.yaml`:

```yaml
instruments:
  probe: "jlink:69730329"
  uart: "auto"
  ble: "android"
  audio: "android"
  camera: "android"
  power: "ppk2"
```

## Platform Integration

The SDK integrates with the AnandFactory platform for:

- **Result upload** — test results encrypted and uploaded after each run
- **Transcription** — speech-to-text via platform STT providers
- **Vision** — board detection via platform vision providers
- **Releases** — manage firmware versions and deployments

Configure via build-time ldflags (see your product's Makefile) or `config.yaml`:

```yaml
platform:
  base_url: "https://api.anandfactory.com"
  token: "..."
  programs:
    fct: "uuid-here"
```

## TestNode Tree

Tests are organized as a tree. The runner traverses depth-first, respects capability requirements, and collects results:

```go
&station.TestNode{
    ID: "system", Name: "System Test",
    Children: []*station.TestNode{
        {
            ID: "power", Name: "Power Tests",
            Children: []*station.TestNode{
                {ID: "3v3", Run: testVoltage, Requires: []station.Capability{station.CapUART}},
                {ID: "current", Run: testCurrent, Requires: []station.Capability{station.CapPower}},
            },
        },
        {
            ID: "ble", Name: "BLE Tests",
            Requires: []station.Capability{station.CapBLE},
            Children: []*station.TestNode{
                {ID: "scan", Run: testScan},
                {ID: "connect", Run: testConnect},
            },
        },
    },
}
```

Nodes with unmet capabilities are skipped (not failed). Results include pass/fail/skip counts, timing, and optional attachments.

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
- Station infrastructure: runner, CLI, config, reports
- Bug fixes and performance improvements

### What stays in product repos

- Test phases (sequences, firmware embeds, thresholds)
- Product-specific BOM tests
- Custom instruments only used by one product

### Workflow

```bash
# 1. Clone
git clone ssh://vps/home/claude/git/anf-station-sdk.git
cd anf-station-sdk

# 2. Set up anandfactory/sdk dependency
git clone ssh://vps/home/claude/git/anandfactory-platform.git /tmp/anandfactory-platform
# go.mod already has: replace anandfactory/sdk => /tmp/anandfactory-platform/sdk/go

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
# PR reviewed by SDK maintainer (hal)
```

### Module path

The SDK uses a VPS-local module path (`anf-station-sdk`). Product repos reference it via `replace` directives pointing to a git submodule:

```
replace anf-station-sdk => ./sdk/anf-station-sdk
```

This will migrate to a proper Go module path with semver tags when the API stabilizes.

## Directory Structure

```
anf-station-sdk/
├── station/                    # core library
│   ├── iface.go                   # instrument interfaces
│   ├── instrument.go              # InstrumentSet, lifecycle
│   ├── instrument_adb.go          # Android: BLE, audio, camera
│   ├── instrument_ppk2.go         # PPK2 power profiler
│   ├── ble_ws_client.go           # WebSocket BLE client
│   ├── ble_ws_types.go            # WebSocket protocol types
│   ├── ble_bridge.go              # Python bleak BLE bridge
│   ├── context.go                 # RunContext
│   ├── phase.go                   # Phase interface
│   ├── config.go                  # Viper config
│   ├── report.go                  # HTML report generation
│   ├── results.go                 # test result types
│   ├── upload.go                  # platform upload + encryption
│   ├── platform.go                # platform client singleton
│   ├── transcribe.go              # STT integration
│   ├── companion.go               # companion app lifecycle
│   ├── audio.go                   # audio playback helpers
│   ├── describe.go                # describe command
│   ├── firmware.go                # firmware hash utilities
│   ├── identity.go                # device identity (serial, UUID)
│   ├── vars.go                    # build-time variables
│   ├── buildinfo.go               # version info
│   └── embed/                     # embedded assets
│       ├── ble_bridge.py              # bleak BLE bridge script
│       ├── ppk2_server.py             # PPK2 bridge script
│       ├── companion/anf-instrument.apk
│       └── audio/                     # reference audio files
├── nrf/                        # nRF5340/nRF53 family
│   ├── flash.go                   # nrfutil flash (APP+NET, sector/full erase)
│   ├── preflight.go               # FICR/UICR read, serial verification
│   ├── instrument_jlink.go        # J-Link probe instrument
│   ├── instrument_nrfutil.go      # nrfutil instrument
│   ├── jlink_uart.go              # J-Link VCOM UART
│   ├── serial.go                  # serial number generation
│   ├── reprovision.go             # UICR re-provisioning
│   └── doctor.go                  # prerequisite checks
├── esp32/                      # ESP32-S3 family
│   ├── esptool.go                 # esptool flash
│   ├── usbcdc.go                  # USB CDC serial
│   └── doctor.go                  # prerequisite checks
├── go.mod
└── go.sum
```
