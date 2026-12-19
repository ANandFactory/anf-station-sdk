package nrf

import (
	"fmt"
	"os/exec"
	"strings"

	"anf-station-sdk/station"
)

func CheckNrfjprogInstalled() station.DoctorCheck {
	path, err := exec.LookPath("nrfjprog")
	if err != nil {
		return station.DoctorCheck{Name: "nrfjprog", Detail: "NOT FOUND -- install Nordic nRF Command Line Tools v10.24+", Status: 2}
	}
	out, err := exec.Command("nrfjprog", "--version").Output()
	if err != nil {
		return station.DoctorCheck{Name: "nrfjprog", Detail: fmt.Sprintf("found at %s but --version failed", path), Status: 1}
	}
	ver := strings.TrimSpace(strings.Split(string(out), "\n")[0])
	return station.DoctorCheck{Name: "nrfjprog", Detail: ver, Status: 0}
}

func CheckNrfutilInstalled() station.DoctorCheck {
	path, err := exec.LookPath("nrfutil")
	if err != nil {
		return station.DoctorCheck{Name: "nrfutil", Detail: "NOT FOUND -- see https://www.nordicsemi.com/Products/Development-tools/nRF-Util", Status: 2}
	}
	out, err := exec.Command("nrfutil", "--version").Output()
	if err != nil {
		return station.DoctorCheck{Name: "nrfutil", Detail: fmt.Sprintf("found at %s but --version failed", path), Status: 1}
	}
	ver := strings.TrimSpace(strings.Split(string(out), "\n")[0])
	return station.DoctorCheck{Name: "nrfutil", Detail: ver, Status: 0}
}

func CheckJLinkProbe() station.DoctorCheck {
	if _, err := exec.LookPath("nrfjprog"); err != nil {
		return station.DoctorCheck{Name: "J-Link probe", Detail: "skipped (nrfjprog not installed)", Status: 1}
	}
	out, err := exec.Command("nrfjprog", "--ids").Output()
	if err != nil {
		return station.DoctorCheck{Name: "J-Link probe", Detail: "nrfjprog --ids failed -- is J-Link driver installed?", Status: 2}
	}
	var probes []string
	for _, line := range strings.Split(strings.TrimSpace(string(out)), "\n") {
		line = strings.TrimSpace(line)
		if line != "" {
			probes = append(probes, line)
		}
	}
	if len(probes) == 0 {
		return station.DoctorCheck{Name: "J-Link probe", Detail: "no probes detected -- is the USB cable connected?", Status: 2}
	}
	if len(probes) == 1 {
		return station.DoctorCheck{Name: "J-Link probe", Detail: fmt.Sprintf("S/N %s", probes[0]), Status: 0}
	}
	return station.DoctorCheck{Name: "J-Link probe", Detail: fmt.Sprintf("%d probes: %s", len(probes), strings.Join(probes, ", ")), Status: 1}
}

func CheckUARTPort() station.DoctorCheck {
	probes, err := ListJLinksWithPorts()
	if err == nil && len(probes) == 1 {
		return station.DoctorCheck{Name: "UART port", Detail: fmt.Sprintf("%s (via J-Link %s)", probes[0].UARTPort, probes[0].Serial), Status: 0}
	}
	port, err := AutoDetectUART()
	if err != nil {
		return station.DoctorCheck{Name: "UART port", Detail: fmt.Sprintf("auto-detect failed: %v", err), Status: 2}
	}
	return station.DoctorCheck{Name: "UART port", Detail: fmt.Sprintf("%s (auto-detected)", port), Status: 0}
}

func RunDoctorChecks() []station.DoctorCheck {
	return []station.DoctorCheck{
		CheckNrfjprogInstalled(),
		CheckNrfutilInstalled(),
		CheckJLinkProbe(),
		CheckUARTPort(),
	}
}
