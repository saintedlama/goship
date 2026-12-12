package export

import (
	"encoding/json"
	"fmt"
	"io"
	"math"
	"strings"
	"time"

	"github.com/saintedlama/goship/v2/internal/tester"
)

// CTRFExporter writes test results in Common Test Report Format (CTRF) JSON.
type CTRFExporter struct{}

func (CTRFExporter) Name() string         { return "ctrf" }
func (CTRFExporter) Filename() string     { return "ctrf-report.json" }
func (CTRFExporter) Supports(d Data) bool { return d.Tests != nil }

func (CTRFExporter) Export(w io.Writer, data Data) error {
	report := buildCTRF(data.Tests, time.Now().UTC())
	enc := json.NewEncoder(w)
	enc.SetIndent("", "  ")
	return enc.Encode(report)
}

type ctrfReport struct {
	ReportFormat string      `json:"reportFormat"`
	SpecVersion  string      `json:"specVersion"`
	Results      ctrfResults `json:"results"`
}

type ctrfResults struct {
	Tool    ctrfTool    `json:"tool"`
	Summary ctrfSummary `json:"summary"`
	Tests   []ctrfTest  `json:"tests"`
}

type ctrfTool struct {
	Name string `json:"name"`
}

type ctrfSummary struct {
	Tests   int   `json:"tests"`
	Passed  int   `json:"passed"`
	Failed  int   `json:"failed"`
	Skipped int   `json:"skipped"`
	Pending int   `json:"pending"`
	Other   int   `json:"other"`
	Start   int64 `json:"start"`
	Stop    int64 `json:"stop"`
	Suites  int   `json:"suites,omitempty"`
}

type ctrfTest struct {
	Name      string   `json:"name"`
	Status    string   `json:"status"`
	Duration  int64    `json:"duration"`
	Suite     []string `json:"suite,omitempty"`
	Message   string   `json:"message,omitempty"`
	RawStatus string   `json:"rawStatus,omitempty"`
}

func buildCTRF(results *tester.Results, fallbackNow time.Time) ctrfReport {
	out := ctrfReport{
		ReportFormat: "CTRF",
		SpecVersion:  "0.3.0",
		Results: ctrfResults{
			Tool:  ctrfTool{Name: "goship"},
			Tests: []ctrfTest{},
		},
	}

	if results == nil {
		ms := fallbackNow.UnixMilli()
		out.Results.Summary.Start = ms
		out.Results.Summary.Stop = ms
		return out
	}

	var totalElapsedSec float64
	for _, pkg := range results.Packages {
		totalElapsedSec += pkg.Elapsed
		for _, tc := range pkg.Cases {
			status := mapCTRFStatus(tc.Action)
			switch status {
			case "passed":
				out.Results.Summary.Passed++
			case "failed":
				out.Results.Summary.Failed++
			case "skipped":
				out.Results.Summary.Skipped++
			default:
				out.Results.Summary.Other++
			}
			out.Results.Summary.Tests++

			item := ctrfTest{
				Name:      tc.Name,
				Status:    status,
				Duration:  int64(math.Round(tc.Elapsed * 1000)),
				Suite:     []string{pkg.Name},
				RawStatus: tc.Action,
			}
			if tc.Action == "fail" {
				if msg := strings.TrimSpace(strings.Join(tc.Output, "")); msg != "" {
					item.Message = msg
				} else {
					item.Message = fmt.Sprintf("%s failed", tc.Name)
				}
			}
			out.Results.Tests = append(out.Results.Tests, item)
		}
	}

	if results.BuildError != "" {
		out.Results.Summary.Tests++
		out.Results.Summary.Other++
		out.Results.Tests = append(out.Results.Tests, ctrfTest{
			Name:      "go test build",
			Status:    "other",
			Duration:  0,
			Message:   results.BuildError,
			RawStatus: "build_error",
		})
	}

	start := firstNonZeroTime(results.Start, fallbackNow)
	stop := stopTime(results.Stop, start, totalElapsedSec)

	out.Results.Summary.Suites = len(results.Packages)
	out.Results.Summary.Start = start.UnixMilli()
	out.Results.Summary.Stop = stop.UnixMilli()
	return out
}

func mapCTRFStatus(action string) string {
	switch action {
	case "pass":
		return "passed"
	case "fail":
		return "failed"
	case "skip":
		return "skipped"
	default:
		return "other"
	}
}
