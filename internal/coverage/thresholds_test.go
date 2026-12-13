package coverage

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestCheckThresholds(t *testing.T) {
	results := &Results{Packages: []*PackageCoverage{
		{Name: "example.com/m/report", Percent: 94},
		{Name: "example.com/m/action", Percent: 80},
		{Name: "example.com/m/mocks", Percent: 10},
	}}

	failures := CheckThresholds(results, map[string]float64{
		"example.com/m/report": 95,
		"example.com/m/action": 80,
		"*/mocks":              50,
	})

	assert.Equal(t, []ThresholdFailure{
		{Pattern: "*/mocks", Package: "example.com/m/mocks", Percent: 10, Minimum: 50},
		{Pattern: "example.com/m/report", Package: "example.com/m/report", Percent: 94, Minimum: 95},
	}, failures)
}

func TestCheckThresholds_MissingPattern(t *testing.T) {
	results := &Results{Packages: []*PackageCoverage{{Name: "example.com/m/app", Percent: 100}}}

	failures := CheckThresholds(results, map[string]float64{"missing": 80})
	assert.Equal(t, []ThresholdFailure{{Pattern: "missing", Minimum: 80, Missing: true}}, failures)
	assert.Contains(t, failures[0].Message(), `no coverage data matched package pattern "missing"`)
}

func TestCheckThresholds_Noop(t *testing.T) {
	assert.Nil(t, CheckThresholds(nil, map[string]float64{"pkg": 90}))
	assert.Nil(t, CheckThresholds(&Results{}, nil))
}

func TestApplyThresholds(t *testing.T) {
	results := &Results{Packages: []*PackageCoverage{{Name: "pkg", Percent: 70}}}
	thresholds := map[string]float64{"pkg": 90}
	results.ApplyThresholds(thresholds)

	assert.Equal(t, thresholds, results.PackageThresholds)
	assert.Len(t, results.ThresholdFailures, 1)
	assert.Equal(t, "pkg: 70.0% < 90.0% minimum", results.ThresholdFailures[0].Message())
}
