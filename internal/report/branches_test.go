package report

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/saintedlama/goship/v2/internal/check"
	"github.com/saintedlama/goship/v2/internal/tester"
)

func bufferEnv() Env {
	return Env{Out: &bytes.Buffer{}, Getenv: func(string) string { return "" }}
}

func TestFormatterNames(t *testing.T) {
	env := bufferEnv()
	assert.Equal(t, "pkgname", newPkgNameFormatter(env).Name())
	assert.Equal(t, "testname", newTestNameFormatter(env).Name())
	assert.Equal(t, "dots", newDotsFormatter(env).Name())
	assert.Equal(t, "github", newGitHubFormatter(env).Name())
	assert.Equal(t, "quiet", quietFormatter{}.Name())
}

func TestPkgNameFormatter_TTYProgress(t *testing.T) {
	var buf bytes.Buffer
	env := Env{Out: &buf, IsTTY: true, Getenv: func(string) string { return "" }}
	f := newPkgNameFormatter(env)
	assert.False(t, f.Streamed())

	f.OnEvent(tester.Event{Package: "example.com/m/pkg", Action: "run"})
	assert.Contains(t, buf.String(), "pkg...")
	assert.True(t, f.Streamed())

	f.OnEvent(tester.Event{Package: "example.com/m/pkg", Action: "pass", Elapsed: 0.5})
	assert.Contains(t, buf.String(), "\r\x1b[K")
	f.Done()
	assert.True(t, strings.HasSuffix(buf.String(), "\n"))
}

func TestPkgNameFormatter_IgnoresEmptyAndUnknown(t *testing.T) {
	var buf bytes.Buffer
	f := newPkgNameFormatter(Env{Out: &buf, IsTTY: true, Getenv: func(string) string { return "" }})
	f.OnEvent(tester.Event{Package: "", Action: "run"})
	f.OnEvent(tester.Event{Package: "example.com/m/pkg", Action: "unknown"})
	f.OnEvent(tester.Event{Package: "example.com/m/pkg", Test: "TestA", Action: "pass"})
	f.Done()
	assert.Empty(t, buf.String())
	assert.False(t, f.Streamed())
}

func TestTestNameFormatter_PackageFailureWithoutCases(t *testing.T) {
	var buf bytes.Buffer
	env := Env{Out: &buf, Getenv: func(string) string { return "" }}
	f := newTestNameFormatter(env)

	f.OnEvent(tester.Event{Package: "example.com/m/pkg", Test: "TestA", Action: "pass", Elapsed: 0.01})
	f.OnEvent(tester.Event{Package: "example.com/m/pkg", Action: "fail", Elapsed: 0.02})
	f.OnEvent(tester.Event{Package: "example.com/m/other", Action: "fail", Elapsed: 0.03})
	f.OnEvent(tester.Event{Package: "example.com/m/other", Test: "TestB", Action: "run"})
	f.Done()

	out := buf.String()
	assert.Contains(t, out, "TestA")
	assert.Contains(t, out, "other")
	assert.True(t, strings.HasSuffix(out, "\n"))
}

func TestTestNameFormatter_NoEvents(t *testing.T) {
	var buf bytes.Buffer
	f := newTestNameFormatter(Env{Out: &buf, Getenv: func(string) string { return "" }})
	f.Done()
	assert.Empty(t, buf.String())
	assert.False(t, f.Streamed())
}

func TestDotsFormatter_WrapsAndHandlesActions(t *testing.T) {
	var buf bytes.Buffer
	f := newDotsFormatter(Env{Out: &buf, Getenv: func(string) string { return "" }})

	f.OnEvent(tester.Event{Package: "pkg", Action: "run"})
	f.OnEvent(tester.Event{Package: "pkg", Test: "TestRun", Action: "run"})
	for i := 0; i < 60; i++ {
		f.OnEvent(tester.Event{Package: "pkg", Test: "TestPass", Action: "pass"})
	}
	f.OnEvent(tester.Event{Package: "pkg", Test: "TestFail", Action: "fail"})
	f.OnEvent(tester.Event{Package: "pkg", Test: "TestSkip", Action: "skip"})
	f.Done()

	out := buf.String()
	assert.Contains(t, out, "F")
	assert.Contains(t, out, "S")
	assert.True(t, strings.HasSuffix(out, "\n\n") || strings.HasSuffix(out, "\n"))
	assert.GreaterOrEqual(t, strings.Count(out, "\n"), 2)
}

func TestDotsFormatter_NoEventsAndCompleteLine(t *testing.T) {
	var buf bytes.Buffer
	f := newDotsFormatter(Env{Out: &buf, Getenv: func(string) string { return "" }})
	f.Done()
	assert.Empty(t, buf.String())

	buf.Reset()
	f = newDotsFormatter(Env{Out: &buf, Getenv: func(string) string { return "" }})
	for i := 0; i < 60; i++ {
		f.OnEvent(tester.Event{Package: "pkg", Test: "TestPass", Action: "pass"})
	}
	f.Done()
	assert.Equal(t, 3, strings.Count(buf.String(), "\n"))
}

func TestGitHubFormatter_OutputsGroups(t *testing.T) {
	var buf bytes.Buffer
	env := Env{Out: &buf, ModulePath: "example.com/m", Getenv: func(string) string { return "" }}
	f := newGitHubFormatter(env)
	assert.True(t, f.Streamed())

	f.OnEvent(tester.Event{Package: "example.com/m/pkg", Action: "output", Output: "passing noise\n"})
	f.OnEvent(tester.Event{Package: "example.com/m/pkg", Test: "TestA", Action: "pass"})
	f.OnEvent(tester.Event{Package: "example.com/m/pkg", Action: "pass", Elapsed: 0.1})
	f.OnEvent(tester.Event{Package: "example.com/m/skip", Action: "skip", Elapsed: 0.1})
	f.OnEvent(tester.Event{Package: "example.com/m/fail", Test: "TestB", Action: "output", Output: "failure output\n"})
	f.OnEvent(tester.Event{Package: "example.com/m/fail", Test: "TestB", Action: "fail"})
	f.OnEvent(tester.Event{Package: "example.com/m/fail", Action: "fail", Elapsed: 0.1})
	f.OnEvent(tester.Event{Package: "example.com/m/fail", Action: "start"})
	f.Done()

	out := buf.String()
	assert.Contains(t, out, githubStatus("pass")+" pkg (1 passed, 0.100s)\n")
	assert.Contains(t, out, githubStatus("skip")+" skip ("+formatCounts(0, 0, 0)+", 0.100s)\n")
	assert.Contains(t, out, "::group::"+githubStatus("fail")+" fail (1 failed, 0.100s)\nfailure output\n::endgroup::\n")
	assert.NotContains(t, out, "passing noise")
}

func TestGitHubStatusAndIcons(t *testing.T) {
	assert.NotEmpty(t, githubStatus("pass"))
	assert.NotEmpty(t, githubStatus("fail"))
	assert.NotEmpty(t, githubStatus("skip"))
	assert.NotEmpty(t, githubStatus("other"))
	assert.NotEmpty(t, styledActionIcon(false, "pass"))
	assert.NotEmpty(t, styledActionIcon(false, "fail"))
	assert.NotEmpty(t, styledActionIcon(false, "skip"))
	assert.NotEmpty(t, styledActionIcon(false, "other"))
	assert.Contains(t, styledActionIcon(true, "pass"), "\x1b[32m")
}

func TestGitHubCoverageBar_Edges(t *testing.T) {
	assert.Empty(t, githubCoverageBar(50, 0))
	assert.Equal(t, githubCoverageBar(0, 4), githubCoverageBar(-10, 4))
	assert.Equal(t, githubCoverageBar(100, 4), githubCoverageBar(110, 4))
}

func TestFormatCounts_EmptyAndAligned(t *testing.T) {
	assert.NotContains(t, formatCounts(0, 0, 0), "passed")
	assert.Equal(t, "2 skipped", formatCounts(0, 0, 2))
	assert.NotContains(t, formatAlignedPackageCounts(0, 0, 0), "passed")
	assert.NotEmpty(t, formatAlignedPackageCounts(1, 1, 1))
}

func TestPackageCounts_Skip(t *testing.T) {
	p, f, s := packageCounts(&tester.PackageResult{Cases: []*tester.TestCase{{Action: "pass"}, {Action: "fail"}, {Action: "skip"}}})
	assert.Equal(t, 1, p)
	assert.Equal(t, 1, f)
	assert.Equal(t, 1, s)
}

func TestShortPackage(t *testing.T) {
	assert.Equal(t, "example.com/m/pkg", shortPackage("example.com/m/pkg", ""))
	assert.Equal(t, "pkg", shortPackage("example.com/m/pkg", "example.com/m"))
}

func TestEnvEnvNilGetenv(t *testing.T) {
	assert.Empty(t, Env{}.env("ANY"))
}

func TestDefaultEnv(t *testing.T) {
	env := DefaultEnv()
	assert.NotNil(t, env.Getenv)
	assert.NotNil(t, env.Out)
	assert.NotNil(t, env.Err)
}

func TestStripPrefix_Equality(t *testing.T) {
	assert.Equal(t, ".", stripPrefix("pkg", "pkg"))
}

func TestCoverageStatements_Nil(t *testing.T) {
	covered, total := coverageStatements(nil)
	assert.Equal(t, 0, covered)
	assert.Equal(t, 0, total)
}

func TestRegistrySelect_EmptyAndFallback(t *testing.T) {
	env := bufferEnv()
	rep, err := Select("", env)
	require.NoError(t, err)
	assert.Equal(t, "terminal", rep.Name())

	rep, err = Select("terminal", env)
	require.NoError(t, err)
	assert.Equal(t, "terminal", rep.Name())
}

func TestBuildTestMarkdown_EmptyAndBuildError(t *testing.T) {
	assert.Contains(t, buildTestMarkdown(&tester.Results{}, 0), "Test Summary")

	md := buildTestMarkdown(&tester.Results{
		Packages: []*tester.PackageResult{{
			Name: "example.com/m/pkg",
			Cases: []*tester.TestCase{
				{Name: "TestBad", Action: "fail", Output: []string{"boom\n"}},
				{Name: "TestNoOutput", Action: "fail"},
			},
		}},
		BuildError: "compile error",
	}, 1)
	assert.Contains(t, md, "Build Output")
	assert.Contains(t, md, "compile error")
	assert.Contains(t, md, "build failed")
	assert.Contains(t, md, "TestNoOutput")
}

func TestBuildGitHubMarkdown_Reports(t *testing.T) {
	md := buildGitHubMarkdown(Data{Exported: []string{"reports/junit.xml"}})
	assert.Contains(t, md, "Reports")
	assert.Contains(t, md, "reports/junit.xml")
}

func TestWriteGitHubAnnotations_EdgeCases(t *testing.T) {
	var buf bytes.Buffer
	writeGitHubAnnotations(&buf, Data{
		Checks: []check.Result{{Name: "vet"}},
		Tests: &tester.Results{
			BuildError: "boom",
			Packages: []*tester.PackageResult{{
				Name:  "example.com/m/pkg",
				Cases: []*tester.TestCase{{Name: "TestBad", Action: "fail"}},
			}},
		},
	})
	out := buf.String()
	assert.Contains(t, out, "vet check failed")
	assert.Contains(t, out, "go test build failed")
	assert.Contains(t, out, "TestBad failed")
}

func TestGitHubReporter_SummaryPathErrorsAndAnnotations(t *testing.T) {
	dir := t.TempDir()
	var out bytes.Buffer
	rep := &GitHubReporter{
		Out:          &out,
		SummaryPath:  dir,
		Capabilities: Capabilities{Annotations: true},
	}
	require.Error(t, rep.Report(Data{}))

	summary := filepath.Join(dir, "summary.md")
	rep = &GitHubReporter{
		Out:          &out,
		SummaryPath:  summary,
		Capabilities: Capabilities{Annotations: true},
	}
	require.NoError(t, rep.Report(Data{
		Tests: &tester.Results{Packages: []*tester.PackageResult{{
			Name:  "example.com/m/pkg",
			Cases: []*tester.TestCase{{Name: "TestBad", Action: "fail"}},
		}}},
	}))
	raw, err := os.ReadFile(summary)
	require.NoError(t, err)
	assert.Contains(t, string(raw), "Tests")
	assert.Contains(t, out.String(), "example.com/m/pkg TestBad")

	rep = &GitHubReporter{Out: failingWriter{}}
	require.Error(t, rep.Report(Data{}))
}

func TestWriteSection_NoTrailingNewline(t *testing.T) {
	var b strings.Builder
	writeSection(&b, time.Unix(1, 0), "id", "title", false, "body")
	assert.Contains(t, b.String(), "body\n\x1b[0Ksection_end")
}

func TestGitLabReporter_NilOutAndError(t *testing.T) {
	rep := &GitLabReporter{Out: failingWriter{}}
	require.Error(t, rep.Report(Data{}))
}

func TestCleanTestOutput_Fallback(t *testing.T) {
	out := cleanTestOutput([]string{"=== RUN   TestBad\n", "--- FAIL: TestBad (0.00s)\n"}, "TestBad")
	assert.Equal(t, []string{"=== RUN   TestBad", "--- FAIL: TestBad (0.00s)"}, out)
}

func TestResultsSkipped(t *testing.T) {
	r := &tester.Results{Packages: []*tester.PackageResult{{
		Cases: []*tester.TestCase{{Action: "skip"}, {Action: "pass"}},
	}}}
	assert.Equal(t, 1, r.Skipped())
}
