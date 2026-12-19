package station

import (
	"context"
	"fmt"
	"os/exec"
	"runtime"
	"strings"
	"time"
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

func CheckPlatformCredentials() {
	fmt.Println("\nPlatform:")
	fmt.Println(strings.Repeat("─", 50))

	client := Platform()
	if client == nil {
		fmt.Println("  [FAIL] ANF token: not configured")
		fmt.Println("         Set ANF_TOKEN env var, or add to config.yaml:")
		fmt.Println("           platform:")
		fmt.Println("             token: \"st_...\"")
		fmt.Println("         Or set via ldflags: -X 'anf-station-sdk/station.ANFToken=st_...'")
		return
	}
	fmt.Println("  [OK]   ANF token: configured")

	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	_, err := client.ListStations(ctx, nil)
	if err != nil {
		fmt.Printf("  [FAIL] ANF connection: %v\n", err)
		fmt.Println("         Check token is valid and network is reachable")
	} else {
		fmt.Println("  [OK]   ANF connection: authenticated")
	}

	if ANFPublicKey != "" {
		fmt.Println("  [OK]   Encryption key: configured")
	} else {
		fmt.Println("  [WARN] Encryption key: not set (results will upload unencrypted)")
		fmt.Println("         Set via ldflags: -X 'anf-station-sdk/station.ANFPublicKey=age1...'")
	}

	if ANFProgramID != "" {
		fmt.Printf("  [OK]   Program ID: %s\n", ANFProgramID)
	} else {
		fmt.Println("  [WARN] Program ID: not set (upload will not tag a program)")
		fmt.Println("         Set via ldflags or config.yaml platform.program_id")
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
