package main

import (
	"bytes"
	"os"
	"path/filepath"
	"reflect"
	"strconv"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/saintedlama/goship/v2/internal/action"
)

func TestSplitArgs(t *testing.T) {
	tests := []struct {
		name       string
		args       []string
		wantGoShip []string
		wantTest   []string
		wantRaw    bool
		wantErr    string
	}{
		{
			name:       "gotest bool flag",
			args:       []string{"--gotest-race", "--min-coverage", "80"},
			wantGoShip: []string{"--min-coverage", "80"},
			wantTest:   []string{"-race"},
		},
		{
			name:       "gotest value flag",
			args:       []string{"--gotest-run=TestFoo", "--packages", "./..."},
			wantGoShip: []string{"--packages", "./..."},
			wantTest:   []string{"-run=TestFoo"},
		},
		{
			name:       "gotest raw arg",
			args:       []string{"--gotest-arg=-run=Test A", "--packages", "./..."},
			wantGoShip: []string{"--packages", "./..."},
			wantTest:   []string{"-run=Test A"},
		},
		{
			name:       "gotest flags interleaved with goship flags",
			args:       []string{"--gotest-race", "--min-coverage", "80", "--gotest-count=1"},
			wantGoShip: []string{"--min-coverage", "80"},
			wantTest:   []string{"-race", "-count=1"},
		},
		{
			name:       "legacy raw separator",
			args:       []string{"--packages", "./pkg", "--", "-race", "./..."},
			wantGoShip: []string{"--packages", "./pkg"},
			wantTest:   []string{"-race", "./..."},
			wantRaw:    true,
		},
		{
			name: "empty separator keeps defaults",
			args: []string{"--"},
		},
		{
			name:    "empty gotest prefix",
			args:    []string{"--gotest-"},
			wantErr: "--gotest- requires a flag name",
		},
		{
			name:    "json is reserved",
			args:    []string{"--gotest-json"},
			wantErr: "-json is managed by goship",
		},
		{
			name:    "coverprofile is reserved",
			args:    []string{"--gotest-coverprofile=user.out"},
			wantErr: "-coverprofile is managed by goship",
		},
		{
			name:     "reserved flags after args are test binary flags",
			args:     []string{"--gotest-args", "--gotest-arg=-json"},
			wantTest: []string{"-args", "-json"},
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			gotGoShip, gotTest, gotRaw, err := splitArgs(tc.args)
			if tc.wantErr != "" {
				if err == nil || !strings.Contains(err.Error(), tc.wantErr) {
					t.Fatalf("splitArgs() error = %v, want containing %q", err, tc.wantErr)
				}
				return
			}
			if err != nil {
				t.Fatalf("splitArgs() error = %v", err)
			}
			if !reflect.DeepEqual(gotGoShip, tc.wantGoShip) {
				t.Errorf("goship args = %v, want %v", gotGoShip, tc.wantGoShip)
			}
			if !reflect.DeepEqual(gotTest, tc.wantTest) {
				t.Errorf("go test args = %v, want %v", gotTest, tc.wantTest)
			}
			if gotRaw != tc.wantRaw {
				t.Errorf("raw = %v, want %v", gotRaw, tc.wantRaw)
			}
		})
	}
}

func TestCLI_Run_Success(t *testing.T) {
	var captured action.Config
	var stderr bytes.Buffer
	cli := CLI{
		Dir:            t.TempDir(),
		Coverage:       true,
		Format:         "quiet",
		Reporter:       "terminal",
		Export:         []string{"none"},
		Checks:         []string{"none"},
		Packages:       []string{"a,b"},
		TestArgs:       []string{"-race"},
		CoverageIgnore: []string{"*/mocks"},
		Stderr:         &stderr,
		Getenv:         func(string) string { return "" },
		Runner: func(cfg action.Config) (action.Result, error) {
			captured = cfg
			return action.Result{Test: action.StatusPassed, Coverage: action.StatusDisabled}, nil
		},
	}

	require.NoError(t, cli.Run())
	assert.Equal(t, []string{"a", "b"}, captured.Packages)
	assert.Equal(t, []string{"-race"}, captured.TestArgs)
	assert.Empty(t, captured.Checks)
	assert.Equal(t, []string{"*/mocks"}, captured.CoverageIgnore)
}

func TestCLI_Run_TestFailure(t *testing.T) {
	var stderr bytes.Buffer
	cli := CLI{
		Dir:      t.TempDir(),
		Format:   "quiet",
		Reporter: "terminal",
		Export:   []string{"none"},
		Checks:   []string{"none"},
		Stderr:   &stderr,
		Getenv:   func(string) string { return "" },
		Runner: func(action.Config) (action.Result, error) {
			return action.Result{Test: action.StatusFailed, Coverage: action.StatusDisabled}, nil
		},
	}

	err := cli.Run()
	assert.ErrorIs(t, err, errTestsFailed)
}

func TestCLI_Run_Validation(t *testing.T) {
	tests := []struct {
		name string
		cli  CLI
	}{
		{"min coverage negative", CLI{MinCoverage: -1}},
		{"min coverage too high", CLI{MinCoverage: 101}},
		{"min coverage without coverage", CLI{MinCoverage: 80, Coverage: false}},
		{"package threshold without coverage", CLI{PackageThreshold: map[string]float64{"example.com/m": 90}}},
		{"package threshold negative", CLI{Coverage: true, PackageThreshold: map[string]float64{"example.com/m": -1}}},
		{"package threshold too high", CLI{Coverage: true, PackageThreshold: map[string]float64{"example.com/m": 101}}},
		{"package threshold empty pattern", CLI{Coverage: true, PackageThreshold: map[string]float64{"": 90}}},
		{"negative reruns", CLI{RerunFails: -1}},
		{"negative slowest", CLI{Slowest: -1}},
		{"bad checks", CLI{Checks: []string{"staticcheck"}}},
		{"bad format", CLI{Format: "bad"}},
		{"bad reporter", CLI{Reporter: "bad"}},
		{"bad export", CLI{Export: []string{"bad"}}},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			cli := tc.cli
			cli.Dir = t.TempDir()
			if cli.Format == "" {
				cli.Format = "quiet"
			}
			if cli.Reporter == "" {
				cli.Reporter = "terminal"
			}
			if cli.Export == nil {
				cli.Export = []string{"none"}
			}
			cli.Stderr = &bytes.Buffer{}
			cli.Getenv = func(string) string { return "" }
			cli.Runner = func(action.Config) (action.Result, error) {
				t.Fatal("runner must not be called for invalid configuration")
				return action.Result{}, nil
			}
			assert.Error(t, cli.Run())
		})
	}
}

func TestCLI_Run_WritesGitHubOutput(t *testing.T) {
	outFile := filepath.Join(t.TempDir(), "github_output")
	cli := CLI{
		Dir:      t.TempDir(),
		Format:   "quiet",
		Reporter: "terminal",
		Export:   []string{"none"},
		Checks:   []string{"none"},
		Stderr:   &bytes.Buffer{},
		Getenv:   func(string) string { return outFile },
		Runner: func(action.Config) (action.Result, error) {
			return action.Result{
				Test:        action.StatusPassed,
				Coverage:    action.StatusPassed,
				HasCoverage: true,
				CoveragePct: 82.5,
				Flaky:       1,
				ExportDir:   "reports",
				Exported:    []string{"reports/junit.xml"},
				ExportedFiles: []action.ExportedFile{
					{Name: "junit", Path: "reports/junit.xml"},
				},
			}, nil
		},
	}

	require.NoError(t, cli.Run())
	raw, err := os.ReadFile(outFile)
	require.NoError(t, err)
	output := string(raw)
	assert.Contains(t, output, "passed=true\n")
	assert.Contains(t, output, "coverage=82.5\n")
	assert.Contains(t, output, "junit-report=reports/junit.xml\n")
}

func TestRun_ErrorBranches(t *testing.T) {
	tests := []struct {
		name     string
		args     []string
		want     string
		wantCode int
	}{
		{"unknown flag", []string{"--unknown"}, "unknown flag", 1},
		{"reserved json", []string{"--gotest-json"}, "-json is managed", 1},
		{"raw and packages", []string{"--packages", "./pkg", "--", "-race"}, "--packages cannot be combined", 1},
		{"bad format", []string{"--format", "bad"}, "unknown format", 1},
		{"bad checks", []string{"--checks", "bad"}, "unknown check", 1},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			var stdout, stderr bytes.Buffer
			code := run(tc.args, &stdout, &stderr)
			assert.Equal(t, tc.wantCode, code)
			assert.Contains(t, stderr.String(), tc.want)
		})
	}
}

func TestRun_Success(t *testing.T) {
	dir := t.TempDir()
	orig, err := os.Getwd()
	require.NoError(t, err)
	t.Cleanup(func() { _ = os.Chdir(orig) })
	require.NoError(t, os.WriteFile(filepath.Join(dir, "go.mod"), []byte("module example.com/m\n\ngo 1.27.1\n"), 0o600))
	require.NoError(t, os.WriteFile(filepath.Join(dir, "m_test.go"), []byte("package m\n\nimport \"testing\"\n\nfunc TestA(t *testing.T) {}\n"), 0o600))
	t.Setenv("GITHUB_OUTPUT", "")

	var stdout, stderr bytes.Buffer
	code := run([]string{
		"-C", dir,
		"--no-checks",
		"--no-coverage",
		"--min-coverage", "0",
		"--export", "none",
		"--reporter", "terminal",
		"--format", "quiet",
	}, &stdout, &stderr)
	assert.Equal(t, 0, code, "stderr: %s", stderr.String())
	assert.Contains(t, stdout.String(), "1 passed")
}

func TestCLI_Run_VerboseDefaultsAndNoChecks(t *testing.T) {
	cli := CLI{
		Dir:      t.TempDir(),
		Format:   "quiet",
		Reporter: "terminal",
		Export:   []string{"none"},
		Checks:   []string{"gofmt"},
		NoChecks: true,
		Verbose:  true,
		Runner: func(action.Config) (action.Result, error) {
			return action.Result{Test: action.StatusPassed, Coverage: action.StatusDisabled}, nil
		},
	}

	require.NoError(t, cli.Run())
}

func TestCLI_Run_RelativeGitHubOutput(t *testing.T) {
	t.Chdir(t.TempDir())
	cli := CLI{
		Dir:      ".",
		Format:   "quiet",
		Reporter: "terminal",
		Export:   []string{"none"},
		Checks:   []string{"none"},
		Getenv:   func(string) string { return "github_output" },
		Runner: func(action.Config) (action.Result, error) {
			return action.Result{Test: action.StatusPassed, Coverage: action.StatusDisabled}, nil
		},
	}

	require.NoError(t, cli.Run())
	raw, err := os.ReadFile("github_output")
	require.NoError(t, err)
	assert.Contains(t, string(raw), "passed=true")
}

func TestCLI_Run_GitHubOutputWriteError(t *testing.T) {
	cli := CLI{
		Dir:      t.TempDir(),
		Format:   "quiet",
		Reporter: "terminal",
		Export:   []string{"none"},
		Checks:   []string{"none"},
		Getenv: func(string) string {
			return filepath.Join(t.TempDir(), "missing", "github_output")
		},
		Runner: func(action.Config) (action.Result, error) {
			return action.Result{Test: action.StatusPassed, Coverage: action.StatusDisabled}, nil
		},
	}

	require.Error(t, cli.Run())
}

func TestRun_ConfigPackageThresholds(t *testing.T) {
	dir := t.TempDir()
	orig, err := os.Getwd()
	require.NoError(t, err)
	t.Cleanup(func() { _ = os.Chdir(orig) })
	require.NoError(t, os.WriteFile(filepath.Join(dir, "go.mod"), []byte("module example.com/m\n\ngo 1.27.1\n"), 0o600))
	require.NoError(t, os.WriteFile(filepath.Join(dir, "m.go"), []byte("package m\n\nfunc A() int { return 1 }\n\nfunc B() int { return 2 }\n"), 0o600))
	require.NoError(t, os.WriteFile(filepath.Join(dir, "m_test.go"), []byte("package m\n\nimport \"testing\"\n\nfunc TestA(t *testing.T) { if A() != 1 { t.Fatal() } }\n"), 0o600))
	t.Setenv("GITHUB_OUTPUT", "")

	configPath := filepath.Join(dir, "goship.yaml")
	writeConfig := func(threshold int) {
		body := "coverage:\n  min: 0\n  packages:\n    example.com/m: " + strconv.Itoa(threshold) + "\n"
		require.NoError(t, os.WriteFile(configPath, []byte(body), 0o600))
	}
	args := []string{"-C", dir, "--no-checks", "--min-coverage", "0", "--export", "none", "--reporter", "terminal", "--format", "quiet"}

	writeConfig(50)
	var stdout, stderr bytes.Buffer
	code := run(args, &stdout, &stderr)
	assert.Equal(t, 0, code, "stderr: %s", stderr.String())
	assert.Contains(t, stdout.String(), "package thresholds: passed")

	writeConfig(80)
	stdout.Reset()
	stderr.Reset()
	code = run(args, &stdout, &stderr)
	assert.Equal(t, 1, code)
	assert.Contains(t, stdout.String(), "example.com/m:")
	assert.Contains(t, stdout.String(), "< 80.0% minimum")
}

func TestNormalizePackages(t *testing.T) {
	got := normalizePackages([]string{"./a, ./b", " ./c ", ""})
	want := []string{"./a", "./b", "./c"}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("normalizePackages() = %v, want %v", got, want)
	}
}
