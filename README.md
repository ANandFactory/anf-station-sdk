# anf-station-sdk

Go SDK for building hardware test stations on the AnandFactory platform. Provides reusable instrument interfaces, test runner, CLI orchestration, and platform integration — so product repos only need to define their test phases.

**Code-in-repo model:** Every product repo gets its own copy of the SDK source. Modify it to support your hardware, test on real boards, then upstream reusable changes back. The SDK doesn't need to support your chip/tool before you start — you add what you need. See [Contributing](#contributing-to-the-sdk) for the upstream workflow.

**Upgrading?** See [MIGRATION.md](MIGRATION.md) for breaking changes and migration checklists.

## What You Get

Write a `Phase` interface (Info + Run + Doctor) and a 3-line `main.go`. The SDK gives you everything else:

| Feature | What it does |
|---------|-------------|
| `run` | Flash firmware, run tests, generate HTML report, encrypt + upload results |
| `run --no-flash` | Skip flash, re-run tests on already-flashed device |
| `run --only <tag>` | Run only tests matching a tag (e.g. `--only ble`) |
| `run --skip <tag>` | Skip tests matching a tag |
| `doctor` | Check all prerequisites (tools, probes, serial ports, Python deps) |
| `describe` | Show build info, embedded firmware hashes, platform config |
| `config` | Print resolved config (YAML + env + flags merged) |
| `dump` | Dump raw instrument data for debugging |
| `ports` | List available serial ports |
| `transcribe <wav>` | Speech-to-text via platform STT |
| `play-audio <wav>` | Play audio through connected speaker instrument |
| `upload <run-dir>` | Re-upload a previous run to the platform |

Instruments are auto-detected from connected hardware and `config.yaml`. No manual wiring needed for standard setups.

## Developer Workflow

Checklist for bringing up a new product test station from scratch. Use the omi-test-station repo as a working reference.

### Step 1: Document your hardware

Write a hardware spec before any code. It maps components → test methods and prevents "what should we test?" guessing later.

- [ ] List every testable component (SoC, flash, IMU, mic, LED, motor, button, charger, wireless)
- [ ] Document the debug interface (SWD pins, UART pins, USB port)
- [ ] Draw the power tree (USB → charger → battery → DCDC → rails → consumers)
- [ ] Map the memory layout for identity storage (UICR, eFuse, OTP)
- [ ] Cross-reference schematic sheet numbers for each component

**Reference:** `omi-test-station/docs/` for a working example.

### Step 2: Document your firmware protocol

Write a firmware spec for every interface your test station talks to. UART autotest protocol for FCT, BLE GATT for System tests, OTA mechanism for update tests.

- [ ] UART autotest: command, output format, test IDs with expected ranges
- [ ] BLE services: UUID table, characteristic properties, data formats
- [ ] Connection parameters: advertising interval/duration, MTU, PHY
- [ ] OTA: protocol, image format, slot layout, verification method
- [ ] Audio pipeline (if applicable): capture → codec → transport → storage

**Reference:** `omi-test-station/docs/ble-protocol.md` for a working example.

### Step 3: Create your repo

- [ ] Create repo with submodules ([Quick Start](#quick-start) below)
- [ ] Copy [`config.yaml.example`](config.yaml.example) to `config.yaml` and fill in your station details
- [ ] Copy `Makefile` from omi-test-station (adapt program names and ldflags)
- [ ] Set `ProductConfig` in your entry point (name, env prefix, config dir)
- [ ] Run `make doctor` — verify tools and instruments are detected

### Step 4: Write your first phase

Start with FCT — it's the most common first phase and exercises flash + UART.

- [ ] See the phase example in [Quick Start § Write a phase](#3-write-a-phase) below
- [ ] Embed your test firmware hex files via `//go:embed`
- [ ] Set capabilities (Programmer, UART, BLE, etc.)

For phases that don't flash firmware (provisioning, identity-only), omit `FirmwareImages` and skip the `ctx.Flash()` call.
- [ ] Map firmware autotest IDs to `TestResult` fields
- [ ] Run `make dev PHASE=fct` on real hardware

### Step 5: Iterate

```bash
make dev PHASE=fct                # build + flash + test + report
make dev PHASE=fct NO_FLASH=1     # re-run without reflashing
```

Check the HTML report in `runs/` after each run. Tune pass/fail thresholds against your hardware spec.

### Step 6: Deploy to platform

When tests pass locally, deploy to the AnandFactory platform for factory use.

```bash
make deploy PHASE=fct VERSION=v1.0.0   # push → build → test → report (draft)
make promote PHASE=fct                  # publish to manufacturers
```

### Reference repo

The omi-test-station repo is the working reference implementation:

```
omi-test-station/
├── config.yaml.example    # station config with all options
├── Makefile               # dev/deploy/promote workflow
├── phases/                # 9 Omi test phases (provision, fct, rf, acoustic, slt, system, flashgolden, powerprofile, mfg)
├── cmd/                   # entry points (one per phase + mfg pipeline)
├── docs/                  # hardware spec, BLE protocol spec
└── sdk/anf-station-sdk/   # this SDK (submodule)
```

## Manufacturing Phases — Best Practices

A test station typically has 4–6 phases, run in order. Each phase validates one layer of the product — from bare silicon to production-ready device.

### Standard phases

| Phase | Purpose | Runs on | Typical tests |
|-------|---------|---------|---------------|
| **Provision** | Assign identity to bare hardware | Bare board (no firmware) | Read chip UID (FICR/eFuse), mint serial number, write to permanent storage (UICR/OTP), register on platform |
| **FCT** | Validate every hardware component works | Test firmware | Flash test FW, run on-chip self-test via UART: each IC, sensor, LED, button, flash, IMU, mic, wireless radio |
| **RF** | Validate wireless performance | Test firmware | TX power, RX sensitivity, frequency accuracy, BLE advertising/connection from host |
| **Acoustic** | Validate audio path | Test firmware | Mic sensitivity, frequency response, THD, speaker playback |
| **System** | Validate production firmware behavior | Golden (production) firmware | BLE GATT services, audio streaming, OTA update, LED/button behavior, DIS version check |
| **Flash Golden** | Ship production-ready firmware | Golden firmware | Flash pre-built binaries (nrfjprog/esptool — never compile on the station), verify identity preserved, verify firmware boots |

### Why this order matters

```
Provision → FCT → RF/Acoustic → System → Flash Golden
   │          │        │            │          │
   │          │        │            │          └── ship-ready firmware
   │          │        │            └── software integration on production FW
   │          │        └── wireless/audio performance (specialized)
   │          └── all hardware components work
   └── device has an identity (required by all later phases)
```

**Provision first** — every later phase needs a serial number to tag results. Without identity, test results can't be traced to a device.

**FCT before System** — validate hardware before software. If the BLE radio is dead (FCT failure), there's no point testing BLE GATT services (System). FCT catches solder defects, missing components, and dead ICs.

**System on golden firmware** — tests run on the same firmware that ships to customers. This catches integration bugs that test firmware can't: BLE service discovery, audio codec pipeline, OTA update path.

**Flash Golden last** — the final step writes production firmware and verifies identity is preserved. The device leaves the line ready to ship.

### What to test where

| Test in... | When... | Examples |
|------------|---------|---------|
| **FCT** | The test validates a single hardware component | SPI flash read/write, IMU WHO_AM_I, LED on/off, mic RMS level, button press detect |
| **System** | The test validates firmware behavior or component integration | BLE connect + discover services, audio streaming over BLE, OTA firmware update, LED pattern triggered by firmware |
| **Neither** | The test requires specialized equipment not on every station | RF chamber measurements, acoustic chamber calibration, power profiling (PPK2) |

**Don't duplicate.** If FCT already validates the BLE radio responds to AT commands, System doesn't need to re-test radio presence — it tests BLE *services* that only exist in production firmware.

### FCT firmware design

FCT firmware is purpose-built for testing — it's not production firmware. Best practices:

- **One command, all tests.** A single UART command (`autotest`) runs every hardware test sequentially and prints structured results. No interactive menu.
- **Structured output.** Each test prints: `test_id | PASS/FAIL | measured_value | units | detail`. The station parses this directly into test results.
- **Start/end markers.** Define clear start/end markers so the station knows when testing is complete. Common patterns: `[AUTOTEST START]` / `[AUTOTEST PASS|FAIL]`, or `AUTOTEST:DONE <total> <pass> <fail>` with counts.
- **Self-contained.** FCT firmware initializes all peripherals itself — no dependency on prior state, bootloader, or external setup.
- **Fail fast, test everything.** Don't stop on first failure. Run all tests so the report shows every defect at once — a technician can fix all solder issues in one rework pass.

### MFG pipeline — combining phases

For high-volume manufacturing, combine phases into a single binary using an aggregate phase:

```go
// phases/mfg/phase.go — wraps sub-phases into a single Phase
type mfgPhase struct {
    station.PhaseCtx
    steps []station.Phase
}

func New() station.Phase {
    return &mfgPhase{steps: []station.Phase{
        provision.New(), fct.New(), system.New(), flashgolden.New(),
    }}
}

func (p *mfgPhase) Run(ctx *station.RunContext) error {
    for _, step := range p.steps {
        step.Init(ctx)
        if err := step.Run(ctx); err != nil {
            break // stop pipeline on first failure
        }
        for _, r := range step.TestResults() {
            station.PrefixGroup(&r, step.Info().Name)
            p.AddResult(r)
        }
    }
    return nil
}

// cmd/mfg/main.go
func main() { station.RunSingle(mfg.New()) }
```

**When to combine:** Factory floor, single operator, one device at a time. The MFG binary runs Provision → FCT → System → Flash Golden in sequence. If any phase fails, the pipeline stops and the device is rejected.

**When to keep separate:** Development, debugging, re-test after rework. Separate binaries let you re-run one phase without repeating the entire pipeline (`omi-fct run --no-flash`).

### Adding a new phase

1. Decide what layer it validates (hardware component, integration, performance)
2. Decide what firmware it needs (test FW, golden FW, or none)
3. Write the hardware-spec and firmware-spec sections for it
4. Implement the `Phase` interface: `Info()` declares capabilities, `Run()` does the work
5. Test standalone first (`RunSingle`), then add to the MFG aggregate phase
6. Set pass/fail thresholds from real hardware data — never guess limits

## Platform Support

The SDK's core (`station/`) is platform-agnostic. All chip-specific behavior lives in platform packages (`nrf/`, `esp32/`) that register themselves at `init()` time via two mechanisms:

| Mechanism | What it does |
|-----------|-------------|
| `RegisterPlatformSetup(backend, fn)` | Registers an instrument factory — creates Programmer, DUTIdentifier, UART for a given backend name |
| `RegisterPlatformHooks(hooks)` | Registers platform behavior — probe detection, doctor checks, process cleanup, tool versions, Python deps |

A blank import activates a platform:

```go
_ "anf-station-sdk/nrf"    // registers jlink, nrfjprog, nrfutil backends + nRF hooks
_ "anf-station-sdk/esp32"  // registers esptool, esp32 backends
```

The SDK auto-detects which platform to use: if only one is imported, it's used automatically. If multiple are imported, the SDK calls each platform's `DetectProbes` hook and uses whichever finds connected hardware.

### PlatformHooks

Each platform package registers a `PlatformHooks` struct that the SDK core calls at the right moments:

```go
type PlatformHooks struct {
    DetectProbes func() []ProbeInfo        // auto-detect connected debug probes
    DoctorChecks func() []DoctorCheck      // prerequisite checks (tools installed, probes found)
    Cleanup      func()                    // kill stale processes between runs
    ToolVersions func() map[string]string  // tool name → version for reports
    PythonDeps   func() []string           // pip packages needed by this platform
    HelpExamples func(bin string) string   // CLI help text examples
}
```

The SDK calls these hooks from generic code paths:
- `RunPlatformDoctorChecks()` → iterates all registered `DoctorChecks`
- `DetectAllInstruments()` → calls all `DetectProbes` hooks
- `GetMachineInfo()` → collects all `ToolVersions` for the HTML report
- `CheckPython()` → checks all registered `PythonDeps`
- `CleanupJLinkProcesses()` → runs all `Cleanup` hooks

### Supported platforms

| Platform | Package | Debug Probe | Flash Tool | Identity | Backends |
|----------|---------|------------|------------|----------|----------|
| nRF5340/nRF53 | `nrf/` | J-Link | nrfutil, nrfjprog | FICR/UICR via SWD | `jlink`, `nrfutil`, `nrfjprog` |
| ESP32-S3 | `esp32/` | USB-CDC | esptool | eFuse MAC | `esptool`, `esp32` |
| *Your chip* | `yourchip/` | *Your probe* | *Your tool* | *Your method* | *Your backends* |

### Pick your platform — entry point comparison

**nRF5340** (J-Link + nrfutil):

```go
import (
    "anf-station-sdk/station"
    _ "anf-station-sdk/nrf"
)

func init() {
    station.SetProduct(station.ProductConfig{
        Name: "Omi CV1 Wearable", PartNumber: "OMI-CV1-NRF5340", ShortName: "Omi CV1",
    })
}
```

**ESP32-S3** (esptool via USB):

```go
import (
    "anf-station-sdk/station"
    _ "anf-station-sdk/esp32"
)

func init() {
    station.SetProduct(station.ProductConfig{
        Name: "My IoT Sensor", PartNumber: "SENSOR-ESP32S3", ShortName: "Sensor",
    })
}
```

**New chip** (your own platform package):

```go
import (
    "anf-station-sdk/station"
    _ "my-test-station/platforms/stm32"  // your package, registers your backends
)

func init() {
    station.SetProduct(station.ProductConfig{
        Name: "My STM32 Device", PartNumber: "DEV-STM32H7", ShortName: "STM32Dev",
    })
}
```

The rest of the code (phases, config, reports, upload) is identical regardless of platform.

## Adding a New Chip Family

If the SDK doesn't support your chip yet, create a platform package. Use `nrf/register.go` or `esp32/register.go` as a template.

### Step 1: Create the package

```
sdk/anf-station-sdk/
└── stm32/                  # new package for STM32 family
    ├── register.go         # init() — register backends + hooks
    ├── flash.go            # flash implementation (e.g. via openocd, st-flash)
    ├── instrument.go       # Programmer, DUTIdentifier, UART implementations
    └── doctor.go           # prerequisite checks (openocd, st-flash installed)
```

### Step 2: Register backends and hooks in `init()`

```go
package stm32

import "anf-station-sdk/station"

func init() {
    // Register instrument factories — the backend name is what users
    // pass to --programmer (e.g. --programmer stlink:0671FF535155878167012939)
    station.RegisterPlatformSetup("stlink", stm32Setup)
    station.RegisterPlatformSetup("openocd", stm32Setup)

    // Register platform hooks — the SDK core calls these generically
    station.RegisterPlatformHooks(station.PlatformHooks{
        DetectProbes: detectSTLinkProbes,
        DoctorChecks: func() []station.DoctorCheck {
            return runDoctorChecks()
        },
        Cleanup: func() {
            // kill stale openocd/st-flash processes
        },
        ToolVersions: func() map[string]string {
            return map[string]string{
                "openocd": getVersion("openocd", "--version"),
                "st-flash": getVersion("st-flash", "--version"),
            }
        },
        PythonDeps: func() []string {
            return nil // no Python deps for STM32
        },
    })
}

func stm32Setup(flags *station.InstrumentFlags, baud int, set *station.InstrumentSet) error {
    serial := flags.Programmer.Address
    set.Programmer = NewSTLinkProgrammer(serial)
    set.DUTIdentifier = NewSTLinkIdentifier(serial)
    // set.UART = ... (if your probe provides UART)
    return nil
}

func detectSTLinkProbes() []station.ProbeInfo {
    // Run st-info --probe or openocd to list connected probes
    // Return one ProbeInfo per detected probe
    return nil
}
```

### Step 3: Implement the instrument interfaces

Your Programmer must implement `station.Programmer`:

```go
type Programmer interface {
    Instrument                        // Name, Open, Close, IsOpen
    Flash(images []string, opts FlashOpts) error
    Recover() error
    Reset() error
    Verify(images []string) error
}
```

Your DUTIdentifier must implement `station.DUTIdentifier`:

```go
type DUTIdentifier interface {
    Instrument
    ReadSerial() string
    ReadChipUID() string
    ReadBoardRev() string
    HasCachedIdentity() bool
    ReadHardwareIDs() HardwareIDs
}
```

### Step 4: Use it

```go
// In your cmd/fct/main.go
import _ "anf-station-sdk/stm32"  // or _ "my-test-station/platforms/stm32"
```

That's it. The SDK's `doctor`, `run`, `describe`, and report commands all work automatically through the registered hooks — no changes needed to `station/` core.

### What you get for free

By registering hooks, your new chip family immediately gets:
- `doctor` checks your tools and probes
- `run` auto-detects your probe and wires instruments
- HTML report shows your tool versions
- `describe` lists your registered backends
- Process cleanup runs between test phases
- Python dependency checking includes your deps

## Packages

| Package | Purpose |
|---------|---------|
| `station` | Core (platform-agnostic): instrument interfaces, InstrumentSet, RunContext, TestNode tree, test results, config, reports, platform upload, PlatformHooks registry |
| `nrf` | nRF5340/nRF53 family: J-Link programmer, nrfutil flash, FICR/UICR identity, UART, configurable UICR magic |
| `esp32` | ESP32-S3 family: esptool programmer, USB CDC serial, eFuse identity |

## Quick Start

**Working examples:** The [`examples/`](examples/) directory has a complete, buildable starter kit — phase, entry point, Makefile, config.yaml, hardware-spec and firmware-spec templates. Copy it to your product repo and modify.

### Setup model: code-in-repo

Every product repo gets its own copy of the SDK source. This means:

1. **You can modify the SDK** to support your hardware, instruments, or workflow without waiting for upstream
2. **You test changes on real hardware** in your own repo before proposing them upstream
3. **Good changes get upstreamed** back to the main SDK via PR (see [Contributing](#contributing-to-the-sdk))

This avoids the chicken-and-egg problem: the SDK doesn't need to support your hardware before you start. You add what you need, and the SDK grows from real usage.

### 1. Create your product repo

```bash
mkdir my-test-station && cd my-test-station
go mod init my-test-station
git init

# Add SDK as submodules — your code, your copy
git submodule add https://github.com/ANandFactory/anf-station-sdk.git sdk/anf-station-sdk
git submodule add https://github.com/ANandFactory/anandfactory-sdk.git sdk/anandfactory-sdk

# Create phase and entry point dirs
mkdir -p phases/fct cmd/fct

# Ignore build outputs and test run results
cat > .gitignore << 'EOF'
build/
runs/
*.age
EOF
```

Final structure:

```
my-test-station/
├── .gitignore                 # build/, runs/, *.age
├── go.mod
├── sdk/anf-station-sdk/       # your copy — modify freely
├── sdk/anandfactory-sdk/      # platform client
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

require anf-station-sdk v0.0.0

replace anf-station-sdk => ./sdk/anf-station-sdk
replace anandfactory/sdk => ./sdk/anandfactory-sdk
```

Only `anf-station-sdk` needs an explicit require — `anandfactory/sdk` is pulled in as an indirect dependency by `go mod tidy`. Both need `replace` directives to point to local submodules.

### 3. Write a phase

```go
package fct

import (
    _ "embed"
    "fmt"

    sdk "anf-station-sdk/station"
)

//go:embed embed/app.hex
var appHex []byte

type Phase struct{ sdk.PhaseCtx }

func New() *Phase { return &Phase{} }

func (p *Phase) Info() sdk.PhaseInfo {
    return sdk.PhaseInfo{
        ID:       "fct",
        Name:     "FCT",
        FullName: "Functional Test",
        Capabilities: sdk.Capabilities{
            Programmer:    sdk.Required,
            DUTIdentifier: sdk.Required,
            UART:          sdk.Required,
        },
        FirmwareImages: map[string][]byte{
            "app": appHex,
        },
    }
}

func (p *Phase) Run(ctx *sdk.RunContext) error {
    // 1. Flash firmware
    if err := ctx.Flash(p.Info().FirmwareImages); err != nil {
        return err
    }

    // 2. Run UART autotest — results added to PhaseCtx automatically
    _, _, _, err := ctx.RunUARTTest(sdk.UARTConfig{
        Commands:   []string{"autotest"},
        StartMark:  "[AUTOTEST START]",
        EndPrefix:  "[AUTOTEST",
        MetaPrefix: "[META]",
    })
    return err
}

func (p *Phase) Doctor() {
    fmt.Println("Checking prerequisites...")
    sdk.RunPlatformDoctorChecks()
    sdk.CheckPython()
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
        Name:       "My Product",
        PartNumber: "MY-PROD-NRF5340",
        ShortName:  "MyProd",
    })
}

func main() { station.RunSingle(fct.New()) }
```

### 5. Build and run

```bash
go build -o my-fct ./cmd/fct/
./my-fct run                     # flash + test + report + upload
./my-fct run --no-flash          # test only (skip flash)
./my-fct doctor                  # check prerequisites + platform credentials
./my-fct describe                # show build info
```

**Config priority:** values from multiple sources merge at runtime. Higher priority wins:

```
CLI flags  >  env vars  >  config.yaml  >  ldflags  >  SDK defaults
```

Example: your Makefile sets `StationID=DEV` via ldflags, but `config.yaml` has `station.id: GLASS-HAL`. At runtime, `config.yaml` wins — the binary uses `GLASS-HAL`. To override again, use `MY_STATION_ID=TEST ./my-fct run` (env var beats YAML).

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
    UART:          nrf.NewJLinkUART("69730329", 230400),  // resolves VCOM port from J-Link serial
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

Import `_ "anf-station-sdk/esp32"` to register esptool backends. The SDK auto-detects the USB-CDC port:

```go
// Entry point — same pattern as nRF, just swap the import
import (
    "anf-station-sdk/station"
    _ "anf-station-sdk/esp32"  // registers esptool/esp32 backends
)

func init() {
    station.SetProduct(station.ProductConfig{
        Name: "My ESP32 Product", PartNumber: "MY-ESP32S3", ShortName: "ESP32",
    })
}
```

Direct instrument usage (outside the SDK framework):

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

## Configuration

The SDK loads config from three sources, in priority order: **CLI flags > env vars > config.yaml**. This means you can set defaults in YAML and override per-run via flags or environment.

### config.yaml

Place `config.yaml` in your working directory, or point to it with the `{PREFIX}_CONFIG` env var (e.g. `MY_CONFIG=/path/to/config.yaml`).

```yaml
station:
  id: "STATION-01"
  location: "factory-floor-2"
  operator: "line-a"

instruments:
  programmer: "nrfutil:69730329"      # backend:address
  ble: "android:http"                 # android companion app
  speaker: "android:adb"
  uart:
    baud: 230400
  power: "ppk2:FAC414B4A86C2"
  # Phone shorthand — set this instead of ble/speaker/camera individually.
  # Uses the Android companion app on the device with this ADB serial number.
  # Equivalent to: ble: "android:http", speaker: "android:adb", camera: "android:http"
  phone: "33041JEHN18287"

calibration:
  board_center_x: 1708
  board_center_y: 522
  board_radius_px: 275
  camera_crop: 70

run:
  timeout: 120                        # seconds per phase
  dut_id: "DUT001"
  board: "My Product"
  verbose: true
  output: "runs"                      # run result directory

platform:
  base_url: "https://platform.anandfactory.com"
  token: "..."                        # or set ANF_TOKEN env var
  programs:
    fct: "uuid-here"
    system: "uuid-here"
```

### Environment variables

| Env var | Overrides |
|---------|-----------|
| `ANF_TOKEN` | `station.token` |
| `ANF_BASE_URL` | `platform.base_url` |

Station-specific config goes in `config.yaml` or via CLI flags.

### CLI flags

```bash
./my-fct run --programmer nrfutil:69730329 --ble android:http --timeout 60
./my-fct run --phone 33041JEHN18287    # shorthand: sets ble + speaker + camera
./my-fct run --power ppk2:FAC414B4A86C2
```

### Build-time variables (ldflags)

For platform deployments, variables are baked at compile time via ldflags targeting the SDK's package-level vars directly:

```bash
go build -ldflags "-X 'anf-station-sdk/station.StationID=STATION-01' \
                   -X 'anf-station-sdk/station.ANFToken=tok_...'" \
         -o my-fct ./cmd/fct/
```

No shim layer needed — ldflags target `anf-station-sdk/station.*` vars directly.

Priority: **CLI flag > env var > config.yaml > ldflags > SDK default**.

## Platform Integration

The SDK integrates with the AnandFactory platform via the `anandfactory/sdk` package:

- **Result upload** — test results encrypted (age X25519) and uploaded after each run
- **Transcription** — speech-to-text via platform STT providers
- **Vision** — board detection and alignment via platform vision API
- **Releases** — manage firmware versions, drafts, and deployments
- **Identity** — device provisioning (serial minting, product/revision registration)

Platform mode activates when `BuildMode=platform` is set via ldflags. In local mode (default), upload and encryption are skipped — results stay as plaintext JSON in the `runs/` directory.

## TestNode Tree

Tests are organized as a tree using `TestNode`. The `Walk` engine traverses depth-first, checks capability requirements, runs Setup/Teardown lifecycle, and respects `--only`/`--skip` tag filters.

```go
import sdk "anf-station-sdk/station"

func buildTree(ctx *sdk.RunContext) *sdk.TestNode {
    return &sdk.TestNode{
        ID: "system", Name: "System Test",
        Children: []*sdk.TestNode{
            {
                ID: "power", Name: "Power Tests", Tag: "power",
                Children: []*sdk.TestNode{
                    {
                        ID: "3v3", Name: "3V3 Rail",
                        Requires: []sdk.Capability{sdk.CapUART},
                        Run: func(pc *sdk.PhaseCtx) {
                            pc.AddResult(sdk.TestResult{
                                Verdict: "PASS", Detail: "3.28V",
                            })
                        },
                    },
                },
            },
            {
                ID: "ble", Name: "BLE Tests", Tag: "ble",
                Requires: []sdk.Capability{sdk.CapBLE},
                Children: []*sdk.TestNode{
                    {ID: "scan", Name: "BLE Scan", Run: testScan},
                    {ID: "connect", Name: "BLE Connect", Run: testConnect},
                },
            },
        },
    }
}

// In your Phase.Run():
func (p *Phase) Run(ctx *sdk.RunContext) error {
    pc := sdk.NewPhaseCtx(ctx)
    tree := buildTree(ctx)
    sdk.Walk(tree, pc)
    return nil
}
```

Nodes with unmet capabilities are skipped (not failed). Use `--only ble` or `--skip power` to filter by tag. Tags are set via the `Tag` field on `TestNode` — the `--only`/`--skip` flags match against these values.

## Companion App

The SDK includes an Android companion app (`anf-instrument.apk`) that provides BLE, audio, and camera instruments over a single WebSocket connection on port 8585. The SDK manages app lifecycle automatically:

- Install/upgrade on first run
- ADB port forward setup
- WebSocket connection management
- Graceful teardown

## Troubleshooting

### Flash fails on NET core with "NotAvailableBecauseProtection"

The nRF5340 has separate AP-Protect per core. The SDK auto-recovers the correct core (CP_APPLICATION or CP_NETWORK) and retries. If it still fails, manually recover both cores:

```bash
nrfutil device recover --serial-number <probe> --core Application
nrfutil device recover --serial-number <probe> --core Network
```

Note: `nrfjprog --recover` erases ALL flash including UICR. Re-provision after a full recovery.

### UART unresponsive after multiple runs

The nRF5340 UART can lock up after repeated flash cycles. Reset the device between sessions:

```bash
nrfjprog --reset
```

Or use `--no-flash` to skip flash and re-run tests on the same firmware.

### BLE scan can't find device / stale device name

macOS CoreBluetooth caches GATT data aggressively. The SDK toggles Bluetooth after each flash to clear the cache. If you still see stale data:

1. The device advertises for ~20 seconds after boot — reset via nrfjprog before scanning
2. Use `advertisement_data.local_name` (live) instead of `peripheral.name` (cached)
3. On Android, the companion app handles cache clearing automatically

### J-Link VCOM resets the nRF53

The DTR/RTS lines on J-Link's virtual COM port trigger a reset on the nRF53. The SDK handles this per-platform:

- **macOS**: `DTR=false, RTS=false` (asserting DTR resets the nRF53 via the J-Link VCOM)
- **Linux/Windows**: `DTR=true, RTS=true` (some USB-serial drivers need DTR asserted to enable the port)

If you're using the UART directly outside the SDK, match the platform behavior:

```go
if runtime.GOOS == "darwin" {
    port.SetDTR(false)
    port.SetRTS(false)
} else {
    port.SetDTR(true)
    port.SetRTS(true)
}
```

### ESP32-S3 enters download mode when opening serial port

ESP32-S3's USB-CDC is software-emulated. Opening the port with DTR asserted pulls GPIO0 low (strapping pin), which puts the chip into ROM download mode. The firmware stops running and you need a physical USB cable unplug to recover.

The SDK handles this (`esp32/usbcdc.go` sets `DTR=false` before opening). But if you open the port directly for debugging (e.g. with `screen`, `minicom`, or a custom script), disable DTR first:

```bash
# minicom: disable DTR in settings (Ctrl-A O → Serial port setup → Hardware flow control: No)
# screen: doesn't assert DTR by default — safe to use
# Python: ser = serial.Serial(port, baud, dsrdtr=False); ser.dtr = False
```

If you're already stuck in download mode, unplug and replug the USB cable.

### "no Programmer instrument" error

The SDK couldn't find or auto-detect a debug probe. Check:

1. `./my-fct doctor` — shows detected instruments
2. J-Link connected? `nrfjprog --ids` should return a serial number
3. Config correct? `instruments.programmer: "nrfutil:69730329"` in config.yaml or `--programmer nrfutil:69730329` flag

### Results upload fails with HTTP 422

Verify `program_release_id` is set in the manifest. The platform resolves `release_version` against the station's program config, which can match the wrong program. Use the UUID from the `releases create` response.

## Contributing to the SDK

### Fork-first, upstream-later

The SDK grows from real hardware usage. The workflow:

1. **Build your station** — your repo has a copy of the SDK. Modify it freely to support your hardware: add a new programmer driver, serial transport, instrument, or chip family.
2. **Test on real hardware** — your changes are battle-tested on your boards before anyone else sees them.
3. **Upstream the reusable parts** — once your changes work, extract the generic parts and PR them back to the main SDK. Product-specific code stays in your repo.

This means the SDK doesn't need to support esptool, STM32 SWD, or any new tool upfront. Each team adds what they need, and the SDK grows organically.

### What belongs upstream (in the SDK)

- Instrument interfaces and drivers usable by multiple products (e.g. `esp32/` package, PPK2 profiler)
- New chip family support (new top-level package)
- Station infrastructure: config, reports, results, identity, upload
- Bug fixes and performance improvements to existing code

### What stays in your product repo

- Test phases (sequences, firmware embeds, thresholds)
- Product-specific BOM tests and UART autotest firmware
- Custom instruments only used by one product
- Product-specific CLI commands (register via `station.RegisterCommand`)

### Upstream workflow

When you have changes worth sharing:

```bash
# 1. In your product repo, your SDK changes are already working
cd ~/my-test-station/sdk/anf-station-sdk
git diff   # review what you changed

# 2. Clone the upstream SDK separately
git clone https://github.com/ANandFactory/anf-station-sdk.git /tmp/anf-station-sdk
cd /tmp/anf-station-sdk

# 3. Set up dependency
git clone https://github.com/ANandFactory/anandfactory-sdk.git /tmp/anandfactory-sdk

# 4. Create a branch and cherry-pick or rewrite your changes
git checkout -b feat/esp32-esptool
# Copy the reusable files from your product repo's SDK copy.
# Strip product-specific code, keep only the generic parts.
#
# Example: you added esp32/uart_identifier.go in your product repo's
# SDK copy. Copy that file to the upstream clone, verify it has no
# product-specific imports, then commit.
go build ./...
go vet ./...

# 5. Push for review
git push origin feat/esp32-esptool
```

### Keeping your copy in sync

When the upstream SDK gets new features (from your PRs or others'):

```bash
cd ~/my-test-station/sdk/anf-station-sdk
git fetch origin
git merge origin/main   # or rebase
cd ../..
go build ./...          # verify no breakage
make dev PHASE=fct      # test on hardware
```

### Module path

The SDK module path is `anf-station-sdk`. Product repos reference it via `replace` directives pointing to a local submodule:

```
replace anf-station-sdk => ./sdk/anf-station-sdk
```

The `anandfactory/sdk` platform client uses the same pattern:

```
replace anandfactory/sdk => ./sdk/anandfactory-sdk
```

## Directory Structure

```
anf-station-sdk/
├── Makefile                    # make test, make build, make mirror
├── examples/                   # starter kit — copy to your product repo
│   ├── Makefile                   # dev/deploy/promote workflow
│   ├── config.yaml                # station config template
│   ├── hardware-spec.md           # fill in before writing phases
│   ├── firmware-spec.md           # UART/BLE/OTA protocol template
│   └── phase/                     # example phase + entry point
│       ├── phase.go                   # Phase with PhaseCtx, flash, UART autotest
│       └── main.go                    # RunSingle entry point
├── station/                    # core library (platform-agnostic)
│   ├── iface.go                   # Phase interface, PhaseInfo, Capabilities
│   ├── instrument.go              # instrument interfaces, InstrumentSet, lifecycle
│   ├── instrument_factory.go      # PlatformSetup + PlatformHooks registry
│   ├── instrument_flags.go        # InstrumentSpec, InstrumentFlags, auto-detection
│   ├── instrument_adb.go          # Android: BLE, audio, camera via companion app
│   ├── instrument_barcode.go      # barcode scanner instrument
│   ├── instrument_macos.go        # macOS: BLE (bleak bridge), audio (afplay), camera
│   ├── instrument_ppk2.go         # PPK2 power profiler
│   ├── instrument_qrcode.go       # QR code display (terminal)
│   ├── instrument_registry.go     # VisionCalibration
│   ├── product.go                 # ProductConfig — product-level customization
│   ├── runner.go                  # RunSingle, RunMultiV2, CLI framework
│   ├── viper.go                   # Viper config: YAML + env + flags
│   ├── context.go                 # RunContext: preflight, flash, UART, scripts
│   ├── testnode.go                # TestNode tree, Walk engine, PhaseCtx, Capability
│   ├── config.go                  # config helpers
│   ├── doctor.go                  # RunPlatformDoctorChecks, CheckPython
│   ├── hardware.go                # MachineInfo, tool version discovery
│   ├── report.go                  # HTML report generation
│   ├── results.go                 # TestResult types
│   ├── setup_results.go           # helper constructors for setup/measured results
│   ├── upload.go                  # platform upload + age encryption
│   ├── platform.go                # platform client singleton
│   ├── identity.go                # device identity resolution
│   ├── serial.go                  # serial port listing, auto-detection
│   ├── vars.go                    # build-time variables (ldflags)
│   ├── ble_ws_client.go           # WebSocket BLE client
│   ├── ble_bridge.go              # Python bleak BLE bridge (macOS)
│   ├── companion.go               # companion app lifecycle
│   ├── audio.go                   # audio playback helpers
│   ├── opus_decode.go             # Opus audio decoding
│   ├── transcribe.go              # STT integration
│   ├── firmware.go                # firmware hash utilities
│   ├── describe.go                # describe command
│   ├── logger.go                  # structured logging
│   └── embed/                     # embedded assets
│       ├── ble_bridge.py              # bleak BLE bridge script
│       ├── ppk2_server.py             # PPK2 WebSocket bridge
│       ├── companion/anf-instrument.apk
│       └── audio/                     # reference audio files
├── nrf/                        # nRF5340/nRF53 family
│   ├── register.go                # init() — registers instrument factories + PlatformHooks
│   ├── flash.go                   # FlashDevice, UICR read/write, configurable magic
│   ├── instrument_jlink.go        # JLinkProgrammer, JLinkDUTIdentifier
│   ├── instrument_nrfutil.go      # NrfutilProgrammer (nrfutil device program)
│   ├── jlink_uart.go              # J-Link VCOM auto-detection
│   ├── smp.go                     # MCUboot OTA over BLE (SMP protocol)
│   ├── serial.go                  # serial number generation
│   ├── reprovision.go             # UICR re-provisioning
│   ├── preflight.go               # pre-flash checks
│   └── doctor.go                  # prerequisite checks (nrfjprog, nrfutil, J-Link)
├── esp32/                      # ESP32-S3 family
│   ├── register.go                # init() — registers esptool instrument factory
│   ├── esptool.go                 # EsptoolProgrammer, EsptoolIdentifier
│   ├── usbcdc.go                  # USBCDCTransport (USB CDC serial)
│   └── doctor.go                  # prerequisite checks (esptool)
├── go.mod
└── go.sum
```
