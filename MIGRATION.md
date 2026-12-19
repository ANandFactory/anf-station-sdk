# Migrating to the current SDK

This guide covers upgrading from the pre-PlatformHooks SDK (before Dec 2026) to the current version. Three breaking changes affect every station.

## 1. Phase interface: embed PhaseCtx, return error

**Before:**

```go
type Phase struct{}

func (p *Phase) Run(ctx *station.RunContext) (*station.PhaseResult, error) {
    results := []station.TestResult{}
    // ... collect results ...
    return &station.PhaseResult{Results: results, Meta: meta}, nil
}
```

**After:**

```go
type Phase struct{ station.PhaseCtx }

func (p *Phase) Run(ctx *station.RunContext) error {
    // Results accumulate in the embedded PhaseCtx
    p.AddResult(station.TestResult{...})
    p.Meta["key"] = "value"
    return nil
}
```

### Migration checklist

- [ ] Embed `station.PhaseCtx` in your phase struct
- [ ] Change `Run` return type from `(*station.PhaseResult, error)` to `error`
- [ ] Replace `return &station.PhaseResult{Results: results}` with individual `p.AddResult(r)` calls
- [ ] Replace `result.Meta["key"] = "val"` with `p.Meta["key"] = "val"`
- [ ] Remove any local `results []station.TestResult` slices — use `p.AddResult()` directly
- [ ] For functions that returned results as a slice, have them call `p.AddResult()` instead

**Helper results:** `ctx.Flash()`, `ctx.Preflight()`, and `ctx.RunUARTTest()` add results to the PhaseCtx automatically. You no longer need to collect their return values into a results slice.

**PhaseCtx methods you get for free:**

| Method | What it does |
|--------|-------------|
| `p.AddResult(r)` | Append a test result (auto-fills Group from current TestNode) |
| `p.AddSkip(testID, detail)` | Add a SKIP result |
| `p.TestResults()` | Get all accumulated results |
| `p.TestMeta()` | Get all accumulated metadata |
| `p.Verdict()` | PASS if all results passed, FAIL otherwise |
| `p.Summary()` | Pass/fail/skip counts |
| `p.GroupOrder()` | Unique group names in order of appearance |

## 2. ProductConfig simplified

**Before:**

```go
station.SetProduct(station.ProductConfig{
    Name:         "My Product",
    PartNumber:   "MY-PROD-NRF5340",
    ShortName:    "MyProd",
    EnvPrefix:    "MY",
    ConfigEnvVar: "MY_CONFIG",
    ConfigDir:    "my-test-station",
})
```

**After:**

```go
station.SetProduct(station.ProductConfig{
    Name:       "My Product",
    PartNumber: "MY-PROD-NRF5340",
    ShortName:  "MyProd",
})
```

### What was removed and why

| Removed field | How it works now |
|---------------|-----------------|
| `EnvPrefix` | The SDK uses `ANF_` prefix for all env vars (e.g. `ANF_TOKEN`, `ANF_BASE_URL`). Station-specific config goes in `config.yaml`. |
| `ConfigEnvVar` | Config file path is set via `--config` flag or found automatically in the working directory. |
| `ConfigDir` | Config is loaded from the working directory or the path given by `--config`. |

### Migration checklist

- [ ] Remove `EnvPrefix`, `ConfigEnvVar`, `ConfigDir` from your `SetProduct` call
- [ ] If you relied on custom env var prefixes (e.g. `MY_STATION_ID`), switch to `config.yaml` or `ANF_*` env vars
- [ ] If you set config path via a custom env var, use the `--config` flag instead

## 3. RunMultiV2 → aggregate phase with RunSingle

**Before:**

```go
func main() {
    station.RunMultiV2("my-mfg", []station.Phase{
        provision.New(), fct.New(), system.New(), flashgolden.New(),
    })
}
```

**After:** Create an aggregate phase that wraps your sub-phases and runs them sequentially. Then use `RunSingle`:

```go
// phases/mfg/phase.go
type mfgPhase struct {
    station.PhaseCtx
    steps []station.Phase
}

func New() station.Phase {
    return &mfgPhase{
        steps: []station.Phase{
            provision.New(), fct.New(), system.New(), flashgolden.New(),
        },
    }
}

func (p *mfgPhase) Info() station.PhaseInfo {
    return station.PhaseInfo{
        ID:       "mfg",
        Name:     "Manufacturing",
        FullName: "Manufacturing Pipeline",
        // Union of all sub-phase capabilities
        Capabilities: station.Capabilities{
            Programmer:    station.Required,
            DUTIdentifier: station.Required,
            UART:          station.Required,
        },
    }
}

func (p *mfgPhase) Run(ctx *station.RunContext) error {
    p.PhaseCtx.Init(ctx)  // RunSingle calls this automatically; aggregate phases must call it manually

    for i, step := range p.steps {
        info := step.Info()
        fmt.Printf("[%d/%d] %s\n", i+1, len(p.steps), info.Name)

        if err := step.Run(ctx); err != nil {
            fmt.Printf("  %s FAILED: %v\n", info.Name, err)
            break  // stop pipeline on first failure
        }

        // Collect results from sub-phase
        for _, r := range step.TestResults() {
            station.PrefixGroup(&r, info.Name)
            p.AddResult(r)
        }
        for k, v := range step.TestMeta() {
            p.Meta[k] = v
        }
    }
    return nil
}

func (p *mfgPhase) Doctor() {
    for _, step := range p.steps {
        step.Doctor()
    }
}
```

```go
// cmd/mfg/main.go
func main() { station.RunSingle(mfg.New()) }
```

### Why this changed

The aggregate phase pattern is more flexible than `RunMultiV2`:
- You control the pipeline flow (stop on fail, skip phases, retry)
- Sub-phase results get proper group prefixes in the report
- Instrument teardown/setup between phases is explicit
- The aggregate phase is itself a Phase — it composes with everything else

### Migration checklist

- [ ] Create a `phases/mfg/phase.go` (or similar) aggregate phase
- [ ] Embed `station.PhaseCtx` in the aggregate struct
- [ ] For aggregate phases (wrapping sub-phases), call `p.PhaseCtx.Init(ctx)` at the start of `Run()`. For simple phases, `RunSingle` calls `Init` automatically. Meta map is also lazy-initialized as a safety net.
- [ ] Loop over sub-phases, call `Run()`, collect results with `PrefixGroup`
- [ ] Replace `RunMultiV2(...)` with `RunSingle(mfg.New())`
- [ ] See `omi-test-station/phases/mfg/phase.go` for a production example

## 4. Platform import required

**Before:** The SDK had nRF behavior hardcoded in `station/`.

**After:** Import your platform package to activate it:

```go
import _ "anf-station-sdk/nrf"    // for nRF5340
import _ "anf-station-sdk/esp32"  // for ESP32-S3
```

Without a platform import, `doctor` and `run` will fail with "no platform setup registered."

## 5. Doctor calls changed

**Before:**

```go
func (p *Phase) Doctor() {
    nrf.CheckNrfjprogDoctor()
    station.CheckPython()
    nrf.CheckJLink()
}
```

**After:**

```go
func (p *Phase) Doctor() {
    station.RunPlatformDoctorChecks()
    station.CheckPython()
}
```

`RunPlatformDoctorChecks()` calls all registered platform hooks — no need to call nrf-specific functions.

## Quick reference: common patterns

### Adding a test result (old → new)

```go
// OLD: collect into slice, return in PhaseResult
results = append(results, station.TestResult{TestID: "voltage", Verdict: "PASS"})
return &station.PhaseResult{Results: results}, nil

// NEW: add directly to PhaseCtx
p.AddResult(station.TestResult{TestID: "voltage", Verdict: "PASS"})
return nil
```

### Setting metadata (old → new)

```go
// OLD: set on PhaseResult
result := &station.PhaseResult{Meta: map[string]string{"fw_version": "1.2.3"}}

// NEW: set on PhaseCtx
p.Meta["fw_version"] = "1.2.3"
```

### TestNode tree (old → new)

```go
// OLD: NodeCtx
nc := station.NewNodeCtx(ctx)
station.Walk(tree, nc)

// NEW: PhaseCtx
pc := station.NewPhaseCtx(ctx)
station.Walk(tree, pc)
```
