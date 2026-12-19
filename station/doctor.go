package station

import (
	"fmt"
	"os/exec"
	"runtime"
	"strings"
)

func RunPlatformDoctorChecks() {
	for _, h := range platformHooks {
		if h.DoctorChecks != nil {
			for _, c := range h.DoctorChecks() {
				icon := "[OK]  "
				if c.Status == 1 {
					icon = "[WARN]"
				} else if c.Status >= 2 {
					icon = "[FAIL]"
				}
				fmt.Printf("  %s %s: %s\n", icon, c.Name, c.Detail)
			}
		}
	}
}

func CheckPython() {
	path := FindPython()
	out, err := exec.Command(path, "--version").Output()
	if err != nil {
		fmt.Println("  [FAIL] python: NOT FOUND")
		fmt.Println("         Install Python 3.10+:")
		switch runtime.GOOS {
		case "windows":
			fmt.Println("         https://www.python.org/downloads/")
			fmt.Println("         IMPORTANT: Check 'Add Python to PATH' during install.")
		case "darwin":
			fmt.Println("         brew install python3")
		default:
			fmt.Println("         sudo apt install python3 python3-pip")
		}
		return
	}
	ver := strings.TrimSpace(string(out))
	resolved, _ := exec.LookPath(path)
	if resolved == "" {
		resolved = path
	}
	fmt.Printf("  [OK]   python: %s (%s)\n", ver, resolved)

	var pkgs []string
	for _, h := range platformHooks {
		if h.PythonDeps != nil {
			pkgs = append(pkgs, h.PythonDeps()...)
		}
	}
	if len(pkgs) == 0 {
		pkgs = []string{"pyserial"}
	}
	missing := checkPipPackages(path, pkgs)
	if len(missing) > 0 {
		fmt.Printf("  [WARN] Missing pip packages: %s\n", strings.Join(missing, ", "))
		fmt.Printf("         Install: %s -m pip install %s\n", path, strings.Join(missing, " "))
	}
}

func checkPipPackages(python string, pkgs []string) []string {
	script := "import importlib.metadata as m\nfor p in ['" +
		strings.Join(pkgs, "','") +
		"']:\n try:\n  m.version(p)\n except: print(p)"
	out, err := exec.Command(python, "-Ic", script).Output()
	if err != nil {
		return pkgs
	}
	var missing []string
	for _, line := range strings.Split(strings.TrimSpace(string(out)), "\n") {
		line = strings.TrimSpace(line)
		if line != "" {
			missing = append(missing, line)
		}
	}
	return missing
}
