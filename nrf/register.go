package nrf

import (
	"fmt"
	"os/exec"
	"strings"
	"time"

	"anf-station-sdk/station"
)

func init() {
	for _, backend := range []string{"jlink", "nrfjprog", "nrfutil"} {
		station.RegisterPlatformSetup(backend, nrfSetup)
	}

	station.RegisterPlatformHooks(station.PlatformHooks{
		DetectProbes: detectJLinkProbes,
		DoctorChecks: func() []station.DoctorCheck {
			var out []station.DoctorCheck
			for _, c := range RunDoctorChecks() {
				out = append(out, station.DoctorCheck{Name: c.Name, Detail: c.Detail, Status: c.Status})
			}
			return out
		},
		Cleanup: cleanupNrfProcesses,
		ToolVersions: func() map[string]string {
			tv := map[string]string{}
			if v := nrfToolVersion("nrfjprog", "--version"); v != "" {
				tv["nrfjprog"] = v
			}
			if v := nrfToolVersion("nrfutil", "--version"); v != "" {
				tv["nrfutil"] = v
			}
			return tv
		},
		PythonDeps: func() []string {
			return []string{"bleak", "pyserial", "ppk2_api"}
		},
	})
}

func nrfSetup(flags *station.InstrumentFlags, baud int, set *station.InstrumentSet) error {
	jlinkSerial := flags.Programmer.Address
	if jlinkSerial == "" {
		jlinkSerial = flags.Programmer.Transport
	}

	switch flags.Programmer.Backend {
	case "nrfjprog":
		set.Programmer = NewJLinkProgrammer(jlinkSerial)
	case "jlink", "nrfutil":
		set.Programmer = NewNrfutilProgrammer(jlinkSerial)
	default:
		return fmt.Errorf("unknown programmer backend %q — use nrfutil:<serial> or nrfjprog:<serial>", flags.Programmer.Backend)
	}
	set.DUTIdentifier = NewJLinkDUTIdentifier(jlinkSerial)

	uart := NewJLinkUART(jlinkSerial, baud)
	if flags.UART.Backend != "" && flags.UART.Backend != "auto" {
		port := flags.UART.Backend
		if flags.UART.Transport != "" {
			port = flags.UART.Backend + ":" + flags.UART.Transport
		}
		uart.SetPort(port)
	}
	set.UART = uart

	return nil
}

func detectJLinkProbes() []station.ProbeInfo {
	out, err := exec.Command("nrfjprog", "--ids").Output()
	if err != nil {
		return nil
	}
	var probes []station.ProbeInfo
	for _, line := range strings.Split(strings.TrimSpace(string(out)), "\n") {
		line = strings.TrimSpace(line)
		if line != "" {
			probes = append(probes, station.ProbeInfo{Backend: "jlink", Serial: line})
		}
	}
	return probes
}

func cleanupNrfProcesses() {
	exec.Command("pkill", "-9", "-f", "nrfjprog").Run()
	exec.Command("pkill", "-9", "-f", "jlinkarm").Run()
	exec.Command("pkill", "-9", "-f", "JLinkGUIServer").Run()
	time.Sleep(3 * time.Second)
	exec.Command("pkill", "-9", "-f", "jlinkarm").Run()
	time.Sleep(2 * time.Second)
}

func nrfToolVersion(name, arg string) string {
	out, err := exec.Command(name, arg).CombinedOutput()
	if err != nil {
		return ""
	}
	s := strings.TrimSpace(string(out))
	if i := strings.Index(s, "\n"); i >= 0 {
		s = s[:i]
	}
	for _, prefix := range []string{"nrfjprog version: ", "nrfutil "} {
		s = strings.TrimPrefix(s, prefix)
	}
	return strings.TrimSpace(s)
}
