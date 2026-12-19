package esp32

import (
	"context"
	"os/exec"
	"runtime"
	"strings"

	"anf-station-sdk/station"
)

func init() {
	station.RegisterPlatformSetup("esptool", esp32Setup)
	station.RegisterPlatformSetup("esp32", esp32Setup)

	station.RegisterPlatformHooks(station.PlatformHooks{
		DetectProbes: detectESP32Probes,
		DoctorChecks: func() []station.DoctorCheck {
			var out []station.DoctorCheck
			for _, c := range Doctor() {
				status := 0
				if !c.Found {
					status = 2
				}
				out = append(out, station.DoctorCheck{
					Name:   c.Tool,
					Detail: c.Version + " " + c.Detail,
					Status: status,
				})
			}
			return out
		},
		Cleanup: cleanupEsptoolProcesses,
		ToolVersions: func() map[string]string {
			tv := map[string]string{}
			if v := esptoolVersion("esptool.py", "version"); v != "" {
				tv["esptool"] = v
			} else if v := esptoolVersion("esptool", "version"); v != "" {
				tv["esptool"] = v
			}
			return tv
		},
		PythonDeps: func() []string {
			return []string{"esptool", "pyserial"}
		},
	})
}

func detectESP32Probes() []station.ProbeInfo {
	ports, err := station.ListSerialPorts()
	if err != nil {
		return nil
	}
	var probes []station.ProbeInfo
	for _, p := range ports {
		name := strings.ToLower(p)
		if strings.Contains(name, "usbmodem") || strings.Contains(name, "usbserial") ||
			strings.Contains(name, "ttyacm") || strings.Contains(name, "ttyusb") {
			probes = append(probes, station.ProbeInfo{Backend: "esptool", Serial: p})
		}
	}
	return probes
}

func cleanupEsptoolProcesses() {
	if runtime.GOOS == "windows" {
		exec.Command("taskkill", "/F", "/IM", "esptool.exe").Run()
	} else {
		exec.Command("pkill", "-f", "esptool").Run()
	}
}

func esptoolVersion(name, arg string) string {
	out, err := exec.Command(name, arg).CombinedOutput()
	if err != nil {
		return ""
	}
	s := strings.TrimSpace(string(out))
	if i := strings.Index(s, "\n"); i >= 0 {
		s = s[:i]
	}
	return strings.TrimSpace(s)
}

func esp32Setup(flags *station.InstrumentFlags, baud int, set *station.InstrumentSet) error {
	port := flags.Programmer.Address
	if port == "" {
		p, err := station.AutoDetectUART()
		if err != nil {
			return err
		}
		port = p
	}

	switch flags.Programmer.Backend {
	case "esptool":
		set.Programmer = NewEsptoolProgrammer(port)
		set.DUTIdentifier = NewEsptoolIdentifier(port)
	default:
		set.DUTIdentifier = &identityStub{}
	}

	// Use a lightweight stub so CheckCapabilities sees UART as present,
	// but phases open their own serial connection directly.
	set.UART = &uartStub{port: port}
	return nil
}

type identityStub struct{}

func (i *identityStub) Name() string                 { return "esp32-identity-stub" }
func (i *identityStub) Open(_ context.Context) error { return nil }
func (i *identityStub) Close() error                 { return nil }
func (i *identityStub) IsOpen() bool                 { return true }
func (i *identityStub) ReadSerial() string           { return "" }
func (i *identityStub) ReadChipUID() string          { return "" }
func (i *identityStub) ReadBoardRev() string         { return "" }
func (i *identityStub) HasCachedIdentity() bool      { return false }
func (i *identityStub) ReadHardwareIDs() station.HardwareIDs {
	return station.HardwareIDs{ChipFamily: "ESP32-S3"}
}

type uartStub struct{ port string }

func (u *uartStub) Name() string                 { return "esp32-uart-stub" }
func (u *uartStub) Open(_ context.Context) error { return nil }
func (u *uartStub) Close() error                 { return nil }
func (u *uartStub) IsOpen() bool                 { return true }
func (u *uartStub) Port() string                 { return u.port }
func (u *uartStub) Send(cmd string) error        { return nil }
func (u *uartStub) ReadLine() (string, error)    { return "", nil }
func (u *uartStub) Flush() error                 { return nil }
func (u *uartStub) SetTimeout(ms int)            {}
