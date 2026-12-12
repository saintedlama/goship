package export

import (
	"bytes"
	"encoding/json"
	"encoding/xml"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/saintedlama/goship/v2/internal/coverage"
	"github.com/saintedlama/goship/v2/internal/tester"
)

func TestResolve(t *testing.T) {
	exps, err := Resolve(DefaultNames)
	require.NoError(t, err)
	require.Len(t, exps, 3)
	assert.Equal(t, "junit", exps[0].Name())
	assert.Equal(t, "cobertura", exps[1].Name())
	assert.Equal(t, "lcov", exps[2].Name())

	all, err := Resolve([]string{"all"})
	require.NoError(t, err)
	assert.Len(t, all, 9)

	none, err := Resolve([]string{"none"})
	require.NoError(t, err)
	assert.Empty(t, none)

	dedup, err := Resolve([]string{"junit,lcov", "junit"})
	require.NoError(t, err)
	assert.Len(t, dedup, 2)

	_, err = Resolve([]string{"unknown"})
	require.Error(t, err)
	assert.Contains(t, err.Error(), "unknown exporter")
}

func TestJUnitExporter(t *testing.T) {
	var buf bytes.Buffer
	err := (JUnitExporter{}).Export(&buf, Data{
		Tests: &tester.Results{
			Packages: []*tester.PackageResult{
				{
					Name:    "example.com/foo",
					Action:  "fail",
					Elapsed: 0.25,
					Cases: []*tester.TestCase{
						{Name: "TestOK", Action: "pass", Elapsed: 0.05},
						{Name: "TestFail", Action: "fail", Elapsed: 0.10, Output: []string{"boom\n"}},
						{Name: "TestSkip", Action: "skip", Elapsed: 0.00},
					},
				},
			},
			BuildError: "compile error",
		},
	})
	require.NoError(t, err)

	var decoded junitTestSuites
	require.NoError(t, xml.Unmarshal(buf.Bytes(), &decoded))
	assert.Equal(t, 4, decoded.Tests)
	assert.Equal(t, 1, decoded.Failures)
	assert.Equal(t, 1, decoded.Errors)
	assert.Equal(t, 1, decoded.Skipped)
	require.Len(t, decoded.Suites, 2)
	assert.Equal(t, "boom", decoded.Suites[0].TestCases[1].Failure.Body)
	assert.NotNil(t, decoded.Suites[0].TestCases[2].Skipped)
	assert.Equal(t, "compile error", decoded.Suites[1].TestCases[0].Error.Body)
}

func TestOpenTestExporter(t *testing.T) {
	t0 := time.Date(2026, 12, 8, 10, 0, 0, 0, time.UTC)
	var buf bytes.Buffer
	err := (OpenTestExporter{}).Export(&buf, Data{
		Tests: &tester.Results{
			Start: t0,
			Stop:  t0.Add(20 * time.Millisecond),
			Packages: []*tester.PackageResult{
				{
					Name:    "example.com/foo",
					Action:  "fail",
					Elapsed: 0.02,
					Start:   t0,
					Stop:    t0.Add(20 * time.Millisecond),
					Cases: []*tester.TestCase{
						{Name: "TestOK", Action: "pass", Elapsed: 0.01, Start: t0, Stop: t0.Add(10 * time.Millisecond)},
						{Name: "TestFail", Action: "fail", Elapsed: 0.01, Start: t0.Add(10 * time.Millisecond), Stop: t0.Add(20 * time.Millisecond), Output: []string{"assertion failed\n"}},
					},
				},
			},
		},
	})
	require.NoError(t, err)

	got := buf.String()
	assert.Contains(t, got, openTestCoreNS)
	assert.Contains(t, got, openTestEventsNS)
	assert.Contains(t, got, `<e:started id="1" name="example.com/foo"`)
	assert.Contains(t, got, `<e:started id="2" name="TestOK" parentId="1"`)
	assert.Contains(t, got, `<result status="SUCCESSFUL"></result>`)
	assert.Contains(t, got, `<result status="FAILED"></result>`)
	assert.Contains(t, got, `<output>assertion failed</output>`)
}

func TestCTRFExporter(t *testing.T) {
	t0 := time.Date(2026, 12, 8, 10, 0, 0, 0, time.UTC)
	var buf bytes.Buffer
	err := (CTRFExporter{}).Export(&buf, Data{
		Tests: &tester.Results{
			Start: t0,
			Stop:  t0.Add(150 * time.Millisecond),
			Packages: []*tester.PackageResult{
				{
					Name:    "example.com/foo",
					Action:  "fail",
					Elapsed: 0.15,
					Cases: []*tester.TestCase{
						{Name: "TestOK", Action: "pass", Elapsed: 0.05},
						{Name: "TestBad", Action: "fail", Elapsed: 0.10, Output: []string{"expected 1\n"}},
						{Name: "TestSkip", Action: "skip", Elapsed: 0.00},
					},
				},
			},
		},
	})
	require.NoError(t, err)

	var decoded ctrfReport
	require.NoError(t, json.Unmarshal(buf.Bytes(), &decoded))
	assert.Equal(t, "CTRF", decoded.ReportFormat)
	assert.Equal(t, "0.3.0", decoded.SpecVersion)
	assert.Equal(t, "goship", decoded.Results.Tool.Name)
	assert.Equal(t, 3, decoded.Results.Summary.Tests)
	assert.Equal(t, 1, decoded.Results.Summary.Passed)
	assert.Equal(t, 1, decoded.Results.Summary.Failed)
	assert.Equal(t, 1, decoded.Results.Summary.Skipped)
	assert.Equal(t, t0.UnixMilli(), decoded.Results.Summary.Start)
	assert.Equal(t, t0.Add(150*time.Millisecond).UnixMilli(), decoded.Results.Summary.Stop)
	require.Len(t, decoded.Results.Tests, 3)
	assert.Equal(t, "passed", decoded.Results.Tests[0].Status)
	assert.Equal(t, int64(50), decoded.Results.Tests[0].Duration)
	assert.Equal(t, "failed", decoded.Results.Tests[1].Status)
	assert.Equal(t, "expected 1", decoded.Results.Tests[1].Message)
	assert.Equal(t, "skipped", decoded.Results.Tests[2].Status)
}

func TestTAPExporter(t *testing.T) {
	var buf bytes.Buffer
	err := (TAPExporter{}).Export(&buf, Data{
		ModulePath: "example.com/mymod",
		Tests: &tester.Results{
			Packages: []*tester.PackageResult{
				{
					Name:   "example.com/mymod/pkg",
					Action: "fail",
					Cases: []*tester.TestCase{
						{Name: "TestOK", Action: "pass", Elapsed: 0.001},
						{Name: "TestFail", Action: "fail", Elapsed: 0.002, Output: []string{"bad value\n"}},
						{Name: "TestSkip", Action: "skip", Elapsed: 0.000},
					},
				},
			},
			BuildError: "syntax error",
		},
	})
	require.NoError(t, err)

	got := buf.String()
	assert.Contains(t, got, "TAP version 14\n1..3\n")
	assert.Contains(t, got, "ok 1 - pkg TestOK\n")
	assert.Contains(t, got, "not ok 2 - pkg TestFail\n")
	assert.Contains(t, got, "bad value\n")
	assert.Contains(t, got, "ok 3 - pkg TestSkip # SKIP\n")
	assert.Contains(t, got, "Bail out! syntax error\n")
}

func TestCoberturaExporter(t *testing.T) {
	var buf bytes.Buffer
	err := (CoberturaExporter{}).Export(&buf, Data{
		ModulePath: "example.com/mymod",
		Coverage: &coverage.Results{
			Files: []*coverage.FileCoverage{
				{
					Name:    "example.com/mymod/pkg/a.go",
					Package: "example.com/mymod/pkg",
					Lines:   map[int]int{10: 1, 11: 0, 12: 2},
				},
			},
		},
	})
	require.NoError(t, err)

	var decoded coberturaCoverage
	require.NoError(t, xml.Unmarshal(buf.Bytes(), &decoded))
	assert.Equal(t, 3, decoded.LinesValid)
	assert.Equal(t, 2, decoded.LinesCovered)
	assert.Equal(t, "0.6667", decoded.LineRate)
	require.Len(t, decoded.Packages, 1)
	require.Len(t, decoded.Packages[0].Classes, 1)
	assert.Equal(t, "a.go", decoded.Packages[0].Classes[0].Name)
	assert.Equal(t, "pkg/a.go", decoded.Packages[0].Classes[0].Filename)
	assert.Len(t, decoded.Packages[0].Classes[0].Lines, 3)
}

func TestLCOVExporter(t *testing.T) {
	var buf bytes.Buffer
	err := (LCOVExporter{}).Export(&buf, Data{
		ModulePath: "example.com/mymod",
		Coverage: &coverage.Results{
			Files: []*coverage.FileCoverage{
				{
					Name:    "example.com/mymod/pkg/a.go",
					Package: "example.com/mymod/pkg",
					Lines:   map[int]int{10: 1, 11: 0},
				},
			},
		},
	})
	require.NoError(t, err)

	want := "TN:\nSF:pkg/a.go\nDA:10,1\nDA:11,0\nLF:2\nLH:1\nend_of_record\n"
	assert.Equal(t, want, buf.String())
}

func TestCoverProfileExporter(t *testing.T) {
	raw := []byte("mode: set\nexample.com/mymod/a.go:1.1,2.2 1 1\n")
	var buf bytes.Buffer
	err := (CoverProfileExporter{}).Export(&buf, Data{
		Coverage: &coverage.Results{RawProfile: raw},
	})
	require.NoError(t, err)
	assert.Equal(t, string(raw), buf.String())
}

func TestJaCoCoExporter(t *testing.T) {
	var buf bytes.Buffer
	err := (JaCoCoExporter{}).Export(&buf, Data{
		ModulePath: "example.com/mymod",
		Coverage: &coverage.Results{
			Files: []*coverage.FileCoverage{
				{
					Name:              "example.com/mymod/pkg/a.go",
					Package:           "example.com/mymod/pkg",
					Lines:             map[int]int{10: 1, 11: 0},
					Statements:        4,
					CoveredStatements: 3,
				},
			},
		},
	})
	require.NoError(t, err)

	got := buf.String()
	assert.Contains(t, got, `<!DOCTYPE report PUBLIC "-//JACOCO//DTD Report 1.1//EN" "report.dtd">`)

	var decoded jacocoReport
	require.NoError(t, xml.Unmarshal(buf.Bytes(), &decoded))
	assert.Equal(t, "example.com/mymod", decoded.Name)
	require.Len(t, decoded.Packages, 1)
	assert.Equal(t, "pkg", decoded.Packages[0].Name)
	require.Len(t, decoded.Packages[0].SourceFiles, 1)
	assert.Equal(t, "a.go", decoded.Packages[0].SourceFiles[0].Name)
	assert.Equal(t, []jacocoLine{
		{Nr: 10, Mi: 0, Ci: 1},
		{Nr: 11, Mi: 1, Ci: 0},
	}, decoded.Packages[0].SourceFiles[0].Lines)
	assert.Equal(t, []jacocoCounter{
		{Type: "INSTRUCTION", Missed: 1, Covered: 3},
		{Type: "LINE", Missed: 1, Covered: 1},
	}, decoded.Counters)
}

func TestCloverExporter(t *testing.T) {
	var buf bytes.Buffer
	err := (CloverExporter{}).Export(&buf, Data{
		ModulePath: "example.com/mymod",
		Coverage: &coverage.Results{
			Files: []*coverage.FileCoverage{
				{
					Name:              "example.com/mymod/pkg/a.go",
					Package:           "example.com/mymod/pkg",
					Lines:             map[int]int{10: 2, 11: 0},
					Statements:        4,
					CoveredStatements: 3,
				},
			},
		},
	})
	require.NoError(t, err)

	var decoded cloverCoverage
	require.NoError(t, xml.Unmarshal(buf.Bytes(), &decoded))
	assert.Equal(t, "4.4.1", decoded.Clover)
	assert.Equal(t, "example.com/mymod", decoded.Project.Name)
	assert.Equal(t, 4, decoded.Project.Metrics.Statements)
	assert.Equal(t, 3, decoded.Project.Metrics.CoveredStatements)
	require.Len(t, decoded.Project.Packages, 1)
	assert.Equal(t, "pkg", decoded.Project.Packages[0].Name)
	require.Len(t, decoded.Project.Packages[0].Files, 1)
	assert.Equal(t, "a.go", decoded.Project.Packages[0].Files[0].Name)
	assert.Equal(t, "pkg/a.go", decoded.Project.Packages[0].Files[0].Path)
	assert.Equal(t, []cloverLine{
		{Num: 10, Type: "stmt", Count: 2},
		{Num: 11, Type: "stmt", Count: 0},
	}, decoded.Project.Packages[0].Files[0].Lines)
}

func TestRun_WritesAllExporters(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "reports")
	exps, err := Resolve([]string{"all"})
	require.NoError(t, err)

	written, err := Run(dir, exps, Data{
		ModulePath: "example.com/mymod",
		Tests: &tester.Results{
			Packages: []*tester.PackageResult{
				{Name: "example.com/mymod", Action: "pass", Cases: []*tester.TestCase{{Name: "TestA", Action: "pass"}}},
			},
		},
		Coverage: &coverage.Results{
			RawProfile: []byte("mode: set\nexample.com/mymod/main.go:1.1,2.2 1 1\n"),
			Files: []*coverage.FileCoverage{
				{Name: "example.com/mymod/main.go", Package: "example.com/mymod", Lines: map[int]int{1: 1}},
			},
		},
	})
	require.NoError(t, err)
	assert.Len(t, written, 9)

	for _, name := range []string{
		"junit.xml",
		"open-test-report.xml",
		"ctrf-report.json",
		"results.tap",
		"cobertura.xml",
		"lcov.info",
		"coverage.out",
		"jacoco.xml",
		"clover.xml",
	} {
		info, err := os.Stat(filepath.Join(dir, name))
		require.NoError(t, err)
		assert.Positive(t, info.Size())
	}
}

func TestRun_SkipsCoverageExportersWhenCoverageNil(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "reports")
	exps, err := Resolve(DefaultNames)
	require.NoError(t, err)

	written, err := Run(dir, exps, Data{
		Tests: &tester.Results{},
	})
	require.NoError(t, err)
	assert.Equal(t, []string{filepath.Join(dir, "junit.xml")}, written)
}
