package coverage

import (
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestMatchesAny(t *testing.T) {
	tests := []struct {
		name     string
		patterns []string
		pkg      string
		want     bool
	}{
		{"exact", []string{"example.com/m/mocks"}, "example.com/m/mocks", true},
		{"base", []string{"mocks"}, "example.com/m/internal/mocks", true},
		{"glob", []string{"example.com/*/mocks"}, "example.com/m/mocks", true},
		{"suffix glob", []string{"*/mocks"}, "example.com/m/internal/mocks", true},
		{"prefix", []string{"example.com/m/internal/..."}, "example.com/m/internal/mocks", true},
		{"prefix root", []string{"example.com/m/internal/..."}, "example.com/m/internal", true},
		{"no match", []string{"example.com/m/mocks"}, "example.com/m/pkg", false},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			assert.Equal(t, tc.want, matchesAny(tc.patterns, tc.pkg))
		})
	}
}

func TestFilter(t *testing.T) {
	results := &Results{
		Total: 50,
		Packages: []*PackageCoverage{
			{Name: "example.com/m/app", Covered: 80, Total: 100, Percent: 80},
			{Name: "example.com/m/mocks", Covered: 20, Total: 100, Percent: 20},
		},
		Files: []*FileCoverage{
			{Name: "example.com/m/app/app.go", Package: "example.com/m/app"},
			{Name: "example.com/m/mocks/mock.go", Package: "example.com/m/mocks"},
		},
		RawProfile: []byte("mode: set\nexample.com/m/app/app.go:1.1,2.1 80 1\nexample.com/m/mocks/mock.go:1.1,2.1 20 0\n"),
	}

	filtered := Filter(results, []string{"*/mocks"})
	require.NotNil(t, filtered)
	require.Len(t, filtered.Packages, 1)
	assert.Equal(t, "example.com/m/app", filtered.Packages[0].Name)
	require.Len(t, filtered.Files, 1)
	assert.Equal(t, "example.com/m/app/app.go", filtered.Files[0].Name)
	assert.Equal(t, 80.0, filtered.Total)
	assert.NotContains(t, string(filtered.RawProfile), "mocks")
	assert.Contains(t, string(filtered.RawProfile), "app.go")
}

func TestFilter_NoPatternsReturnsSameResults(t *testing.T) {
	results := &Results{Total: 50}
	assert.Same(t, results, Filter(results, nil))
}

func TestFilter_AllPackagesRemoved(t *testing.T) {
	results := &Results{
		Total: 50,
		Packages: []*PackageCoverage{
			{Name: "example.com/m/mocks", Covered: 20, Total: 100},
		},
		RawProfile: []byte("mode: set\nexample.com/m/mocks/mock.go:1.1,2.1 20 0\n"),
	}
	filtered := Filter(results, []string{"mocks"})
	assert.Empty(t, filtered.Packages)
	assert.Zero(t, filtered.Total)
	assert.False(t, strings.Contains(string(filtered.RawProfile), "mocks"))
}
