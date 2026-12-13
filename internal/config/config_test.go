package config

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/alecthomas/kong"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

type testCLI struct {
	Packages         []string           `name:"packages"`
	MinCoverage      float64            `name:"min-coverage" default:"0" env:"GOSHIP_MIN_COVERAGE"`
	PackageThreshold map[string]float64 `name:"package-threshold"`
	CoverageIgnore   []string           `name:"coverage-ignore"`
	Coverage         bool               `name:"coverage" default:"true" negatable:""`
	RerunFails       int                `name:"rerun-fails" default:"0"`
}

func loadConfig(t *testing.T, contents string, args ...string) testCLI {
	t.Helper()
	path := filepath.Join(t.TempDir(), "goship.yaml")
	require.NoError(t, os.WriteFile(path, []byte(contents), 0o600))

	var cli testCLI
	parser, err := kong.New(&cli, kong.Configuration(Loader, path))
	require.NoError(t, err)
	_, err = parser.Parse(args)
	require.NoError(t, err)
	return cli
}

func TestLoader_NestedCoverage(t *testing.T) {
	cli := loadConfig(t, `
coverage:
  enabled: false
  min: 90
  packages:
    example.com/m/report: 95
    example.com/m/action: 90.5
  ignore:
    - "*/mocks"
`)

	assert.False(t, cli.Coverage)
	assert.Equal(t, 90.0, cli.MinCoverage)
	assert.Equal(t, map[string]float64{
		"example.com/m/report": 95,
		"example.com/m/action": 90.5,
	}, cli.PackageThreshold)
	assert.Equal(t, []string{"*/mocks"}, cli.CoverageIgnore)
}

func TestLoader_FlatFlagNames(t *testing.T) {
	cli := loadConfig(t, `
packages:
  - ./...
min-coverage: 80
package-threshold:
  example.com/m/report: 92
rerun-fails: 2
`)

	assert.Equal(t, []string{"./..."}, cli.Packages)
	assert.Equal(t, 80.0, cli.MinCoverage)
	assert.Equal(t, map[string]float64{"example.com/m/report": 92}, cli.PackageThreshold)
	assert.Equal(t, 2, cli.RerunFails)
}

func TestLoader_Precedence(t *testing.T) {
	t.Setenv("GOSHIP_MIN_COVERAGE", "80")

	path := filepath.Join(t.TempDir(), "goship.yaml")
	require.NoError(t, os.WriteFile(path, []byte("min-coverage: 90\n"), 0o600))

	var cli testCLI
	parser, err := kong.New(&cli, kong.Configuration(Loader, path))
	require.NoError(t, err)
	_, err = parser.Parse([]string{"--min-coverage", "70"})
	require.NoError(t, err)
	assert.Equal(t, 70.0, cli.MinCoverage, "CLI should override env and config")

	cli = testCLI{}
	parser, err = kong.New(&cli, kong.Configuration(Loader, path))
	require.NoError(t, err)
	_, err = parser.Parse(nil)
	require.NoError(t, err)
	assert.Equal(t, 80.0, cli.MinCoverage, "env should override config")
}

func TestLoader_ConfigDefault(t *testing.T) {
	old, had := os.LookupEnv("GOSHIP_MIN_COVERAGE")
	require.NoError(t, os.Unsetenv("GOSHIP_MIN_COVERAGE"))
	t.Cleanup(func() {
		if had {
			_ = os.Setenv("GOSHIP_MIN_COVERAGE", old)
		} else {
			_ = os.Unsetenv("GOSHIP_MIN_COVERAGE")
		}
	})

	cli := loadConfig(t, "min-coverage: 90\n")
	assert.Equal(t, 90.0, cli.MinCoverage)
}

func TestLoader_UnknownCoverageKey(t *testing.T) {
	_, err := Loader(strings.NewReader("coverage:\n  nope: 1\n"))
	require.Error(t, err)
	assert.Contains(t, err.Error(), `unknown coverage config key "nope"`)
}

func TestLoader_InvalidYAML(t *testing.T) {
	_, err := Loader(strings.NewReader("coverage: [\n"))
	require.Error(t, err)
}

func TestLoader_CoverageScalar(t *testing.T) {
	cli := loadConfig(t, "coverage: false\n")
	assert.False(t, cli.Coverage)
}

func TestFind_Missing(t *testing.T) {
	assert.Empty(t, Find(t.TempDir()))
}

func TestPaths_NoConfig(t *testing.T) {
	t.Chdir(t.TempDir())
	assert.Empty(t, Paths(nil, func(string) string { return "" }))
}

func TestFind_PrefersGoshipYaml(t *testing.T) {
	dir := t.TempDir()
	require.NoError(t, os.WriteFile(filepath.Join(dir, ".goship.yaml"), []byte(""), 0o600))
	require.NoError(t, os.WriteFile(filepath.Join(dir, "goship.yaml"), []byte(""), 0o600))

	assert.Equal(t, filepath.Join(dir, "goship.yaml"), Find(dir))
}

func TestPaths_CwdThenWorkingDirectory(t *testing.T) {
	cwd := t.TempDir()
	work := filepath.Join(cwd, "sub")
	require.NoError(t, os.MkdirAll(work, 0o755))
	require.NoError(t, os.WriteFile(filepath.Join(cwd, "goship.yaml"), []byte(""), 0o600))
	require.NoError(t, os.WriteFile(filepath.Join(work, ".goship.yaml"), []byte(""), 0o600))

	t.Chdir(cwd)
	paths := Paths([]string{"-C", "sub"}, func(string) string { return "" })
	assert.Equal(t, []string{
		filepath.Join(cwd, "goship.yaml"),
		filepath.Join(work, ".goship.yaml"),
	}, paths)
}

func TestWorkingDirectory(t *testing.T) {
	tests := []struct {
		name string
		args []string
		env  string
		want string
	}{
		{"default", nil, "", "."},
		{"short", []string{"-C", "sub"}, "", "sub"},
		{"short equals", []string{"-C=sub"}, "", "sub"},
		{"long", []string{"--dir", "sub"}, "", "sub"},
		{"long equals", []string{"--dir=sub"}, "", "sub"},
		{"working directory", []string{"--working-directory=sub"}, "", "sub"},
		{"env", nil, "sub", "sub"},
		{"args win over env", []string{"-C", "args"}, "env", "args"},
		{"stop at raw args", []string{"--", "-C", "sub"}, "env", "env"},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got := workingDirectory(tc.args, func(key string) string {
				if key == "WORKING_DIRECTORY" {
					return tc.env
				}
				return ""
			})
			assert.Equal(t, tc.want, got)
		})
	}
}
