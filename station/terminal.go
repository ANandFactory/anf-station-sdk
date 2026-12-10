package station

import (
	"fmt"
	"regexp"
	"strings"
)

const (
	ansiReset  = "\033[0m"
	ansiBold   = "\033[1m"
	ansiRed    = "\033[91m"
	ansiGreen  = "\033[92m"
	ansiYellow = "\033[93m"
	ansiBgOK   = "\033[42;97;1m"
	ansiBgNG   = "\033[41;97;1m"
)

var ansiRE = regexp.MustCompile(`\x1b\[[0-9;]*[a-zA-Z]`)

func stripANSI(s string) string {
	return ansiRE.ReplaceAllString(s, "")
}

func color(code string) string {
	if !colorsSupported() {
		return ""
	}
	return code
}

const bannerWidth = 60

var asciiPASS = []string{
	` ######   #####  ####### ####### `,
	` ##   ## ##   ## ##      ##      `,
	` ######  ####### ####### ####### `,
	` ##      ##   ##      ##      ## `,
	` ##      ##   ## ####### ####### `,
}

var asciiFAIL = []string{
	` ####### #####  ## ##      `,
	` ##     ##   ## ## ##      `,
	` #####  ####### ## ##      `,
	` ##     ##   ## ## ##      `,
	` ##     ##   ## ## ####### `,
}

func PrintVerdictBanner(label string, verdict string, passed, failed, skipped int, elapsed string) {
	bg := color(ansiBgOK)
	reset := color(ansiReset)
	art := asciiPASS
	if verdict != "PASS" {
		bg = color(ansiBgNG)
		art = asciiFAIL
	}

	pad := func(s string) string {
		w := 0
		for range s {
			w++
		}
		if w < bannerWidth {
			return s + strings.Repeat(" ", bannerWidth-w)
		}
		return s
	}

	blank := strings.Repeat(" ", bannerWidth)
	info := pad(fmt.Sprintf("  %s  %dP / %dF / %dS  %s", label, passed, failed, skipped, elapsed))

	fmt.Printf("\n%s%s%s\n", bg, blank, reset)
	for _, line := range art {
		fmt.Printf("%s%s%s\n", bg, pad(line), reset)
	}
	fmt.Printf("%s%s%s\n", bg, blank, reset)
	fmt.Printf("%s%s%s\n", bg, info, reset)
	fmt.Printf("%s%s%s\n\n", bg, blank, reset)
}

// PrintTestLine prints a single test result with colored symbol and duration.
func PrintTestLine(r TestResult, verbose bool) {
	var sym, col string
	switch r.Verdict {
	case "PASS":
		sym, col = "✓", ansiGreen
	case "FAIL":
		sym, col = "✗", ansiRed
	case "SKIP":
		sym, col = "—", ansiYellow
	default:
		sym, col = "?", ""
	}

	prefix := sym
	if colorsSupported() && col != "" {
		prefix = col + sym + ansiReset
	}

	dur := ""
	if r.DurationMs > 0 {
		if r.DurationMs >= 60000 {
			dur = fmt.Sprintf("%dm%ds", r.DurationMs/60000, (r.DurationMs%60000)/1000)
		} else if r.DurationMs >= 1000 {
			dur = fmt.Sprintf("%.1fs", float64(r.DurationMs)/1000.0)
		} else {
			dur = fmt.Sprintf("%dms", r.DurationMs)
		}
	}

	if verbose {
		detail := ""
		if r.Measured != nil && r.Measured != "" {
			detail = fmt.Sprintf("%v", r.Measured)
			if r.Units != "" {
				detail += " " + r.Units
			}
		} else if r.Detail != "" {
			detail = r.Detail
		}
		if dur != "" && detail != "" {
			fmt.Printf("  %s %-28s %6s  %s\n", prefix, r.TestID, dur, detail)
		} else if dur != "" {
			fmt.Printf("  %s %-28s %6s\n", prefix, r.TestID, dur)
		} else if detail != "" {
			fmt.Printf("  %s %-28s         %s\n", prefix, r.TestID, detail)
		} else {
			fmt.Printf("  %s %s\n", prefix, r.TestID)
		}
	} else {
		if dur != "" {
			fmt.Printf("  %s %-28s %6s\n", prefix, r.TestID, dur)
		} else {
			fmt.Printf("  %s %s\n", prefix, r.TestID)
		}
	}
}

// PrintPhaseSummaryTable prints a compact summary table of phase results.
func PrintPhaseSummaryTable(phases []PhaseRunResult) {
	if len(phases) == 0 {
		return
	}
	fmt.Println()
	hdr := fmt.Sprintf("  %-16s %5s  %7s  %8s", "Phase", "Tests", "Passed", "Duration")
	fmt.Println(hdr)
	fmt.Printf("  %s\n", strings.Repeat("─", 44))
	totalTests, totalPass := 0, 0
	for _, pr := range phases {
		info := pr.Phase.Info()
		results := pr.Phase.TestResults()
		pass := 0
		var durMs int
		for _, r := range results {
			if r.Verdict == "PASS" {
				pass++
			}
			durMs += r.DurationMs
		}
		n := len(results)
		totalTests += n
		totalPass += pass
		dur := formatDuration(durMs)
		passStr := fmt.Sprintf("%d/%d", pass, n)
		verdict := ""
		if pr.Phase.Verdict() == "FAIL" {
			verdict = color(ansiRed) + " ✗" + color(ansiReset)
		}
		fmt.Printf("  %-16s %5d  %7s  %8s%s\n", info.Name, n, passStr, dur, verdict)
	}
	fmt.Printf("  %s\n", strings.Repeat("─", 44))
}

func formatDuration(ms int) string {
	if ms >= 60000 {
		return fmt.Sprintf("%dm%ds", ms/60000, (ms%60000)/1000)
	}
	if ms >= 1000 {
		return fmt.Sprintf("%.1fs", float64(ms)/1000.0)
	}
	return fmt.Sprintf("%dms", ms)
}

func PrintNextSteps(verdict string, runDir string, reportPath string, serial string) {
	if verdict == "PASS" {
		fmt.Printf("%s%s  [PASS] UNIT PASSED -- ready for next station%s\n", color(ansiGreen), color(ansiBold), color(ansiReset))
	} else {
		fmt.Printf("%s%s  [FAIL] UNIT FAILED -- set aside for review%s\n", color(ansiRed), color(ansiBold), color(ansiReset))
	}

	if serial != "" {
		fmt.Printf("     Serial:  %s\n", serial)
	}
	if reportPath != "" {
		fmt.Printf("     Report:  %s\n", reportPath)
	} else if runDir != "" {
		fmt.Printf("     Run dir: %s\n", runDir)
	}
	fmt.Println()
}
