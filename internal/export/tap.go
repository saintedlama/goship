package export

import (
	"fmt"
	"io"
	"strings"
)

// TAPExporter writes test results in Test Anything Protocol (TAP v14) format.
type TAPExporter struct{}

func (TAPExporter) Name() string         { return "tap" }
func (TAPExporter) Filename() string     { return "results.tap" }
func (TAPExporter) Supports(d Data) bool { return d.Tests != nil }

func (TAPExporter) Export(w io.Writer, data Data) error {
	if _, err := fmt.Fprintln(w, "TAP version 14"); err != nil {
		return err
	}

	if data.Tests == nil {
		_, err := fmt.Fprintln(w, "1..0")
		return err
	}

	total := 0
	for _, pkg := range data.Tests.Packages {
		total += len(pkg.Cases)
	}
	if _, err := fmt.Fprintf(w, "1..%d\n", total); err != nil {
		return err
	}

	num := 0
	for _, pkg := range data.Tests.Packages {
		pkgName := relativeFile(pkg.Name, data.ModulePath)
		for _, tc := range pkg.Cases {
			num++
			desc := fmt.Sprintf("%s %s", pkgName, tc.Name)
			switch tc.Action {
			case "skip":
				if _, err := fmt.Fprintf(w, "ok %d - %s # SKIP\n", num, desc); err != nil {
					return err
				}
			case "fail":
				if _, err := fmt.Fprintf(w, "not ok %d - %s\n", num, desc); err != nil {
					return err
				}
				if _, err := fmt.Fprintf(w, "  ---\n  duration_ms: %.3f\n", tc.Elapsed*1000); err != nil {
					return err
				}
				if out := strings.TrimSpace(strings.Join(tc.Output, "")); out != "" {
					if _, err := fmt.Fprintln(w, "  output: |"); err != nil {
						return err
					}
					for _, line := range strings.Split(out, "\n") {
						if _, err := fmt.Fprintf(w, "    %s\n", strings.TrimRight(line, "\r")); err != nil {
							return err
						}
					}
				}
				if _, err := fmt.Fprintln(w, "  ..."); err != nil {
					return err
				}
			default:
				if _, err := fmt.Fprintf(w, "ok %d - %s\n", num, desc); err != nil {
					return err
				}
			}
		}
	}

	if data.Tests.BuildError != "" {
		msg := strings.ReplaceAll(strings.TrimSpace(data.Tests.BuildError), "\n", "; ")
		if _, err := fmt.Fprintf(w, "Bail out! %s\n", msg); err != nil {
			return err
		}
	}
	return nil
}
