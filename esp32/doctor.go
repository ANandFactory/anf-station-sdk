package esp32

import (
	"fmt"
	"os/exec"
	"strings"

	"anf-station-sdk/station"
)

func RunDoctorChecks() []station.DoctorCheck {
	return []station.DoctorCheck{
		checkTool("esptool.py", "esptool.py version"),
		checkTool("esptool", "esptool version"),
		checkTool("espefuse.py", "espefuse.py version"),
	}
}

func checkTool(name, versionCmd string) station.DoctorCheck {
	path, err := exec.LookPath(name)
	if err != nil {
		return station.DoctorCheck{Name: name, Detail: "not in PATH", Status: 2}
	}

	parts := strings.Fields(versionCmd)
	cmd := exec.Command(parts[0], parts[1:]...)
	out, err := cmd.CombinedOutput()
	if err != nil {
		return station.DoctorCheck{Name: name, Detail: fmt.Sprintf("found at %s but version check failed", path), Status: 1}
	}

	version := strings.TrimSpace(strings.Split(string(out), "\n")[0])
	return station.DoctorCheck{Name: name, Detail: version, Status: 0}
}
