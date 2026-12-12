package report

import (
	"bytes"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/saintedlama/goship/v2/internal/tester"
)

func TestSelectFormatter_AutoDetection(t *testing.T) {
	local, err := SelectFormatter("auto", Env{Getenv: mapEnv(nil)})
	require.NoError(t, err)
	assert.Equal(t, "pkgname", local.Name())
	assert.False(t, local.Streamed())

	gha, err := SelectFormatter("auto", Env{Getenv: mapEnv(map[string]string{"GITHUB_ACTIONS": "true"})})
	require.NoError(t, err)
	assert.Equal(t, "github", gha.Name())
	assert.True(t, gha.Streamed())

	quiet, err := SelectFormatter("quiet", Env{Getenv: mapEnv(nil)})
	require.NoError(t, err)
	assert.Equal(t, "quiet", quiet.Name())
	assert.False(t, quiet.Streamed())

	_, err = SelectFormatter("unknown", Env{Getenv: mapEnv(nil)})
	require.Error(t, err)
}

func TestPkgNameFormatter_StreamsPackageResults(t *testing.T) {
	var out bytes.Buffer
	fmtr, err := SelectFormatter("pkgname", Env{
		Getenv:     mapEnv(nil),
		ModulePath: "example.com/mymod",
		Out:        &out,
	})
	require.NoError(t, err)

	fmtr.OnEvent(tester.Event{Action: "start", Package: "example.com/mymod/pkg"})
	fmtr.OnEvent(tester.Event{Action: "pass", Package: "example.com/mymod/pkg", Test: "TestOne", Elapsed: 0.001})
	fmtr.OnEvent(tester.Event{Action: "pass", Package: "example.com/mymod/pkg", Elapsed: 0.012})
	fmtr.OnEvent(tester.Event{Action: "pass", Package: "example.com/mymod", Elapsed: 0.500})
	fmtr.Done()

	assert.True(t, fmtr.Streamed())
	got := out.String()
	assert.Equal(t,
		"Tests\n"+
			"  ✓   0.012s    1 passed  pkg\n"+
			"  ✓   0.500s           —  .\n\n",
		got,
	)
}

func TestTestNameFormatter_StreamsTestCases(t *testing.T) {
	var out bytes.Buffer
	fmtr, err := SelectFormatter("testname", Env{
		Getenv:     mapEnv(nil),
		ModulePath: "example.com/mymod",
		Out:        &out,
	})
	require.NoError(t, err)

	fmtr.OnEvent(tester.Event{Action: "pass", Package: "example.com/mymod", Test: "TestRoot", Elapsed: 0.001})
	fmtr.OnEvent(tester.Event{Action: "fail", Package: "example.com/mymod/sub", Test: "TestBroken", Elapsed: 0.002})
	fmtr.Done()

	assert.True(t, fmtr.Streamed())
	got := out.String()
	assert.Equal(t,
		"Tests\n"+
			"  ✓   0.001s  .  TestRoot\n"+
			"  ✗   0.002s  sub  TestBroken\n\n",
		got,
	)
}

func TestDotsFormatter_StreamsSymbols(t *testing.T) {
	var out bytes.Buffer
	fmtr, err := SelectFormatter("dots", Env{
		Getenv: mapEnv(nil),
		Out:    &out,
	})
	require.NoError(t, err)

	fmtr.OnEvent(tester.Event{Action: "pass", Package: "p", Test: "TestA"})
	fmtr.OnEvent(tester.Event{Action: "fail", Package: "p", Test: "TestB"})
	fmtr.OnEvent(tester.Event{Action: "skip", Package: "p", Test: "TestC"})
	fmtr.Done()

	assert.True(t, fmtr.Streamed())
	assert.Equal(t, "Tests\n  .FS\n\n", out.String())
}

func TestGitHubFormatter_CompactPassAndFailureGroup(t *testing.T) {
	var out bytes.Buffer
	fmtr, err := SelectFormatter("github", Env{
		Getenv:     mapEnv(nil),
		ModulePath: "example.com/mymod",
		Out:        &out,
	})
	require.NoError(t, err)

	fmtr.OnEvent(tester.Event{Action: "output", Package: "example.com/mymod/ok", Test: "TestA", Output: "ok log\n"})
	fmtr.OnEvent(tester.Event{Action: "pass", Package: "example.com/mymod/ok", Test: "TestA", Elapsed: 0.001})
	fmtr.OnEvent(tester.Event{Action: "pass", Package: "example.com/mymod/ok", Elapsed: 0.002})

	fmtr.OnEvent(tester.Event{Action: "output", Package: "example.com/mymod/bad", Test: "TestPassing", Output: "passing noise\n"})
	fmtr.OnEvent(tester.Event{Action: "pass", Package: "example.com/mymod/bad", Test: "TestPassing", Elapsed: 0.001})
	fmtr.OnEvent(tester.Event{Action: "output", Package: "example.com/mymod/bad", Test: "TestB", Output: "fail log\n"})
	fmtr.OnEvent(tester.Event{Action: "fail", Package: "example.com/mymod/bad", Test: "TestB", Elapsed: 0.003})
	fmtr.OnEvent(tester.Event{Action: "fail", Package: "example.com/mymod/bad", Elapsed: 0.004})
	fmtr.Done()

	got := out.String()
	assert.Contains(t, got, githubStatus("pass")+" ok (1 passed, 0.002s)\n")
	assert.NotContains(t, got, "ok log")
	assert.Contains(t, got, "::group::"+githubStatus("fail")+" bad (1 failed, 1 passed, 0.004s)\nfail log\n::endgroup::\n")
	assert.NotContains(t, got, "passing noise")
	assert.NotContains(t, got, "::group::"+githubStatus("pass"))
}

func TestGitHubFormatter_FailureWithoutOutput(t *testing.T) {
	var out bytes.Buffer
	fmtr := newGitHubFormatter(Env{Out: &out, ModulePath: "example.com/m", Getenv: mapEnv(nil)})

	fmtr.OnEvent(tester.Event{Action: "fail", Package: "example.com/m/bad", Test: "TestB", Elapsed: 0.001})
	fmtr.OnEvent(tester.Event{Action: "fail", Package: "example.com/m/bad", Elapsed: 0.002})

	got := out.String()
	assert.Equal(t, githubStatus("fail")+" bad (1 failed, 0.002s)\n", got)
}

func TestGitHubFormatter_IncludesPackageLevelFailureOutput(t *testing.T) {
	var out bytes.Buffer
	fmtr := newGitHubFormatter(Env{Out: &out, ModulePath: "example.com/m", Getenv: mapEnv(nil)})

	fmtr.OnEvent(tester.Event{Action: "output", Package: "example.com/m/bad", Output: "compile error\n"})
	fmtr.OnEvent(tester.Event{Action: "fail", Package: "example.com/m/bad", Elapsed: 0.001})

	got := out.String()
	assert.Contains(t, got, "::group::"+githubStatus("fail")+" bad ("+formatCounts(0, 0, 0)+", 0.001s)\ncompile error\n::endgroup::\n")
}
