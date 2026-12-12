package export

import (
	"bytes"
	"encoding/json"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/saintedlama/goship/v2/internal/coverage"
	"github.com/saintedlama/goship/v2/internal/tester"
)

func TestExporterMetadata(t *testing.T) {
	exps, err := Resolve([]string{"all"})
	require.NoError(t, err)
	require.Len(t, exps, 9)

	names := map[string]bool{}
	full := Data{Tests: &tester.Results{}, Coverage: &coverage.Results{}}
	for _, exp := range exps {
		names[exp.Name()] = true
		assert.NotEmpty(t, exp.Filename(), exp.Name())
		assert.True(t, exp.Supports(full), exp.Name())
		assert.False(t, exp.Supports(Data{}), exp.Name())
	}
	for _, name := range []string{"junit", "opentest", "ctrf", "tap", "cobertura", "lcov", "coverprofile", "jacoco", "clover"} {
		assert.True(t, names[name], name)
	}
}

func TestBuildCTRF_NilResults(t *testing.T) {
	now := time.Date(2026, 12, 8, 10, 0, 0, 0, time.UTC)
	report := buildCTRF(nil, now)
	assert.Equal(t, now.UnixMilli(), report.Results.Summary.Start)
	assert.Equal(t, now.UnixMilli(), report.Results.Summary.Stop)
	assert.Empty(t, report.Results.Tests)
}

func TestBuildCTRF_BuildErrorAndFallbacks(t *testing.T) {
	now := time.Date(2026, 12, 8, 10, 0, 0, 0, time.UTC)
	report := buildCTRF(&tester.Results{
		Packages: []*tester.PackageResult{{
			Name:    "example.com/foo",
			Elapsed: 1.5,
			Cases: []*tester.TestCase{
				{Name: "TestFail", Action: "fail"},
				{Name: "TestOdd", Action: "weird"},
			},
		}},
		BuildError: "compile error",
	}, now)

	assert.Equal(t, 3, report.Results.Summary.Tests)
	assert.Equal(t, 1, report.Results.Summary.Failed)
	assert.Equal(t, 2, report.Results.Summary.Other)
	assert.Equal(t, 1, report.Results.Summary.Suites)
	assert.Equal(t, now.UnixMilli(), report.Results.Summary.Start)
	assert.Equal(t, now.Add(1500*time.Millisecond).UnixMilli(), report.Results.Summary.Stop)

	require.Len(t, report.Results.Tests, 3)
	assert.Equal(t, "TestFail failed", report.Results.Tests[0].Message)
	assert.Equal(t, "other", report.Results.Tests[1].Status)
	assert.Equal(t, "go test build", report.Results.Tests[2].Name)
	assert.Equal(t, "compile error", report.Results.Tests[2].Message)
}

func TestCTRFExporter_NilTests(t *testing.T) {
	var buf bytes.Buffer
	require.NoError(t, (CTRFExporter{}).Export(&buf, Data{}))

	var decoded ctrfReport
	require.NoError(t, json.Unmarshal(buf.Bytes(), &decoded))
	assert.Equal(t, "CTRF", decoded.ReportFormat)
	assert.Equal(t, 0, decoded.Results.Summary.Tests)
	assert.Empty(t, decoded.Results.Tests)
}
