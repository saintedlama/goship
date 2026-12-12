package action

import (
	"fmt"
	"os"
	"strings"
)

// WriteGitHubOutputs appends GoShip step outputs to the file at outputPath
// (typically $GITHUB_OUTPUT in GitHub Actions).
func WriteGitHubOutputs(outputPath string, res Result) error {
	if outputPath == "" {
		return nil
	}

	var b strings.Builder
	writeOutputLine(&b, "passed", fmt.Sprintf("%t", res.Passed()))
	if res.Test != StatusDisabled {
		writeOutputLine(&b, "tests-passed", fmt.Sprintf("%d", res.TestsPassed))
		writeOutputLine(&b, "tests-failed", fmt.Sprintf("%d", res.TestsFailed))
		writeOutputLine(&b, "tests-skipped", fmt.Sprintf("%d", res.TestsSkipped))
	}
	if res.HasCoverage {
		writeOutputLine(&b, "coverage", fmt.Sprintf("%.1f", res.CoveragePct))
		writeOutputLine(&b, "coverage-covered", fmt.Sprintf("%d", res.CoverageCovered))
		writeOutputLine(&b, "coverage-total", fmt.Sprintf("%d", res.CoverageTotal))
	}
	writeOutputLine(&b, "flaky", fmt.Sprintf("%d", res.Flaky))
	writeOutputLine(&b, "export-dir", res.ExportDir)
	writeOutputLine(&b, "reports", strings.Join(res.Exported, ","))
	for _, ef := range res.ExportedFiles {
		writeOutputLine(&b, ef.Name+"-report", ef.Path)
	}

	f, err := os.OpenFile(outputPath, os.O_APPEND|os.O_WRONLY|os.O_CREATE, 0o600)
	if err != nil {
		return fmt.Errorf("open GITHUB_OUTPUT: %w", err)
	}
	defer f.Close()

	if _, err := f.WriteString(b.String()); err != nil {
		return fmt.Errorf("write GITHUB_OUTPUT: %w", err)
	}
	return nil
}

func writeOutputLine(b *strings.Builder, key, val string) {
	clean := strings.NewReplacer("\r", "", "\n", " ").Replace(val)
	fmt.Fprintf(b, "%s=%s\n", key, clean)
}
