package report

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/saintedlama/goship/v2/internal/coverage"
	"github.com/saintedlama/goship/v2/internal/tester"
)

func singlePassResult() *tester.Results {
	return &tester.Results{
		Packages: []*tester.PackageResult{
			{
				Name:    "example.com/foo",
				Action:  "pass",
				Elapsed: 0.012,
				Cases: []*tester.TestCase{
					{Name: "TestAdd", Action: "pass", Elapsed: 0.001},
					{Name: "TestSub", Action: "pass", Elapsed: 0.001},
				},
			},
		},
	}
}

func singleFailResult() *tester.Results {
	return &tester.Results{
		Packages: []*tester.PackageResult{
			{
				Name:    "example.com/foo",
				Action:  "fail",
				Elapsed: 0.015,
				Cases: []*tester.TestCase{
					{Name: "TestAdd", Action: "pass", Elapsed: 0.001},
					{
						Name:    "TestBad",
						Action:  "fail",
						Elapsed: 0.002,
						Output:  []string{"    foo_test.go:10: expected 1 got 2\n"},
					},
				},
			},
		},
	}
}

func TestBuildMarkdown_PassHeading(t *testing.T) {
	md := buildTestMarkdown(singlePassResult(), 0)
	assert.Contains(t, md, "## 🧪 Tests")
	assert.Contains(t, md, "2 total, 2 passed, 0 failed, 0 skipped")
	assert.NotContains(t, md, "✅ 2 total")
}

func TestBuildMarkdown_FailHeading(t *testing.T) {
	md := buildTestMarkdown(singleFailResult(), 0)
	assert.Contains(t, md, "1 failed")
}

func TestBuildMarkdown_PackageTable(t *testing.T) {
	md := buildTestMarkdown(singlePassResult(), 0)
	assert.Contains(t, md, "example.com/foo")
}

func TestBuildMarkdown_FailedTestDetails(t *testing.T) {
	md := buildTestMarkdown(singleFailResult(), 0)
	assert.Contains(t, md, "TestBad")
	assert.Contains(t, md, "expected 1 got 2")
}

func TestBuildMarkdown_NoFailedSection_WhenAllPass(t *testing.T) {
	md := buildTestMarkdown(singlePassResult(), 0)
	assert.NotContains(t, md, "Failed Tests")
}

func multiPackagePassResult() *tester.Results {
	return &tester.Results{
		Packages: []*tester.PackageResult{
			{Name: "example.com/mymod/foo", Action: "pass", Elapsed: 0.01,
				Cases: []*tester.TestCase{{Name: "TestA", Action: "pass"}}},
			{Name: "example.com/mymod/bar", Action: "pass", Elapsed: 0.01,
				Cases: []*tester.TestCase{{Name: "TestB", Action: "pass"}}},
		},
	}
}

func multiPackageCoverageResults() *coverage.Results {
	return &coverage.Results{
		Total: 80.0,
		Packages: []*coverage.PackageCoverage{
			{Name: "example.com/mymod/foo", Percent: 90.0},
			{Name: "example.com/mymod/bar", Percent: 55.0},
		},
	}
}

func TestBuildMarkdown_StripsPrefix(t *testing.T) {
	md := buildTestMarkdown(multiPackagePassResult(), 0)
	assert.NotContains(t, md, "example.com/mymod")
	assert.Contains(t, md, "`foo`")
	assert.Contains(t, md, "`bar`")
}

func TestBuildCoverageMarkdown_StripsPrefix(t *testing.T) {
	md := buildCoverageMarkdown(multiPackageCoverageResults(), 0)
	assert.NotContains(t, md, "example.com/mymod")
	assert.Contains(t, md, "`foo`")
	assert.Contains(t, md, "`bar`")
}

func TestCommonRoot_TwoPackages(t *testing.T) {
	label, prefix := commonRoot([]string{"github.com/foo/bar", "github.com/foo/baz"})
	assert.Equal(t, "github.com/foo", label)
	assert.Equal(t, "github.com/foo/", prefix)
}

func TestCommonRoot_SinglePackage(t *testing.T) {
	label, prefix := commonRoot([]string{"github.com/foo/bar"})
	assert.Empty(t, label)
	assert.Empty(t, prefix)
}

func TestCommonRoot_NoCommonPrefix(t *testing.T) {
	label, prefix := commonRoot([]string{"github.com/foo", "gitlab.com/bar"})
	assert.Empty(t, label)
	assert.Empty(t, prefix)
}

func coverageResults(total float64) *coverage.Results {
	return &coverage.Results{
		Total: total,
		Packages: []*coverage.PackageCoverage{
			{Name: "example.com/foo", Percent: 90.0},
			{Name: "example.com/bar", Percent: 55.0},
		},
	}
}

func TestBuildCoverageMarkdown_Heading(t *testing.T) {
	md := buildCoverageMarkdown(coverageResults(82.5), 0)
	assert.Contains(t, md, "82.5%")
	assert.Contains(t, md, "Statement Coverage")
}

func TestReadModulePath(t *testing.T) {
	root := t.TempDir()
	require.NoError(t, os.WriteFile(filepath.Join(root, "go.mod"), []byte("module example.com/m\n\ngo 1.27.1\n"), 0o600))
	sub := filepath.Join(root, "a", "b")
	require.NoError(t, os.MkdirAll(sub, 0o755))

	assert.Equal(t, "example.com/m", ReadModulePath(sub))
}

func TestReadModulePath_Comment(t *testing.T) {
	dir := t.TempDir()
	require.NoError(t, os.WriteFile(filepath.Join(dir, "go.mod"), []byte("module example.com/m // comment\n"), 0o600))
	assert.Equal(t, "example.com/m", ReadModulePath(dir))
}

func TestReadModulePath_NoModuleLine(t *testing.T) {
	dir := t.TempDir()
	require.NoError(t, os.WriteFile(filepath.Join(dir, "go.mod"), []byte("go 1.27.1\n"), 0o600))
	assert.Empty(t, ReadModulePath(dir))
}

func TestReadModulePath_NoModuleFile(t *testing.T) {
	assert.Empty(t, ReadModulePath(t.TempDir()))
}

func TestIsTerminal(t *testing.T) {
	assert.False(t, isTerminal(nil))

	f, err := os.CreateTemp(t.TempDir(), "not-a-tty")
	require.NoError(t, err)
	defer f.Close()
	assert.False(t, isTerminal(f))
}

func TestBuildCoverageMarkdown_Statements(t *testing.T) {
	md := buildCoverageMarkdown(&coverage.Results{
		Total: 75,
		Packages: []*coverage.PackageCoverage{
			{Name: "example.com/m/a", Percent: 75, Covered: 30, Total: 40},
			{Name: "example.com/m/b", Percent: 75, Covered: 15, Total: 20},
		},
	}, 0)

	assert.Contains(t, md, "| Package | Coverage | % | Statements |")
	assert.Contains(t, md, "| 75.0% | 30/40 |")
	assert.Contains(t, md, "| 75.0% | 15/20 |")
	assert.Contains(t, md, "2 package(s), 45/60 statements,")
}

func TestBuildCoverageMarkdown_PackageTable(t *testing.T) {
	md := buildCoverageMarkdown(coverageResults(72.0), 0)
	assert.Contains(t, md, "| Package | Coverage | % |")
	assert.Contains(t, md, "`foo`")
	assert.Contains(t, md, "`bar`")
	assert.Contains(t, md, "90.0%")
	assert.Contains(t, md, "55.0%")
	assert.NotContains(t, md, "example.com/foo")
}
