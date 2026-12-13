package config

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/alecthomas/kong"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/saintedlama/goship/v2/internal/check"
)

type testCLI struct {
	Packages         []string           `name:"packages"`
	Checks           []string           `name:"checks"`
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

func TestLoader_ChecksMap(t *testing.T) {
	path := filepath.Join(t.TempDir(), "goship.yaml")
	require.NoError(t, os.WriteFile(path, []byte(`
checks:
  gofmt: true
  vet: true
  tidy: true
  staticcheck:
    version: v0.8.2
    packages:
      - ./...
  deadcode:
    version: v0.50.0
    args:
      - -test
`), 0o600))

	var cli testCLI
	parser, err := kong.New(&cli, kong.Configuration(Loader, path))
	require.NoError(t, err)
	_, err = parser.Parse(nil)
	require.NoError(t, err)

	assert.Equal(t, []string{"gofmt", "vet", "tidy", "staticcheck", "deadcode"}, cli.Checks)

	tools, err := LoadChecks([]string{path})
	require.NoError(t, err)
	assert.Equal(t, map[string]check.Tool{
		"staticcheck": {Version: "v0.8.2", Packages: []string{"./..."}},
		"deadcode":    {Version: "v0.50.0", Args: []string{"-test"}},
	}, tools)
}

func TestLoader_ChecksListShorthand(t *testing.T) {
	cli := loadConfig(t, "checks: [gofmt, staticcheck, deadcode]\n")
	assert.Equal(t, []string{"gofmt", "staticcheck", "deadcode"}, cli.Checks)
}

func TestLoader_ChecksFalseDisables(t *testing.T) {
	cli := loadConfig(t, "checks:\n  gofmt: true\n  vet: false\n  staticcheck: false\n")
	assert.Equal(t, []string{"gofmt"}, cli.Checks)
}

func TestLoader_ChecksInvalid(t *testing.T) {
	_, err := Loader(strings.NewReader("checks:\n  revive: true\n"))
	require.Error(t, err)
	assert.Contains(t, err.Error(), `unknown check "revive"`)

	_, err = Loader(strings.NewReader("checks:\n  gofmt:\n    version: v1\n"))
	require.Error(t, err)
	assert.Contains(t, err.Error(), `check "gofmt" does not accept options`)
}

func TestLoadChecks_LaterFileOverrides(t *testing.T) {
	dir := t.TempDir()
	first := filepath.Join(dir, "goship.yaml")
	second := filepath.Join(dir, "override.yaml")
	require.NoError(t, os.WriteFile(first, []byte(`
checks:
  staticcheck:
    version: v0.8.2
  deadcode:
    version: v0.50.0
`), 0o600))
	require.NoError(t, os.WriteFile(second, []byte(`
checks:
  staticcheck:
    version: v0.9.0
  deadcode: false
`), 0o600))

	tools, err := LoadChecks([]string{first, second})
	require.NoError(t, err)
	assert.Equal(t, map[string]check.Tool{
		"staticcheck": {Version: "v0.9.0"},
	}, tools)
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

func TestLoader_ChecksString(t *testing.T) {
	cli := loadConfig(t, "checks: gofmt, staticcheck\n")
	assert.Equal(t, []string{"gofmt", "staticcheck"}, cli.Checks)
}

func TestLoader_ChecksNil(t *testing.T) {
	cli := loadConfig(t, "checks:\n")
	assert.Empty(t, cli.Checks)
}

func TestLoader_ChecksInvalidType(t *testing.T) {
	_, err := Loader(strings.NewReader("checks: 3\n"))
	require.Error(t, err)
	assert.Contains(t, err.Error(), "checks must be a list or mapping")
}

func TestLoader_CheckArgsAndPackages(t *testing.T) {
	path := filepath.Join(t.TempDir(), "goship.yaml")
	require.NoError(t, os.WriteFile(path, []byte(`
checks:
  staticcheck:
    args: [-checks=all]
    packages: ./internal/...
  deadcode: v0.51.0
`), 0o600))

	tools, err := LoadChecks([]string{path})
	require.NoError(t, err)
	assert.Equal(t, check.Tool{
		Args:     []string{"-checks=all"},
		Packages: []string{"./internal/..."},
	}, tools["staticcheck"])
	assert.Equal(t, "v0.51.0", tools["deadcode"].Version)
}

func TestLoadChecks_Errors(t *testing.T) {
	_, err := LoadChecks([]string{filepath.Join(t.TempDir(), "missing.yaml")})
	require.Error(t, err)

	dir := t.TempDir()
	bad := filepath.Join(dir, "bad.yaml")
	require.NoError(t, os.WriteFile(bad, []byte("checks: [\n"), 0o600))
	_, err = LoadChecks([]string{bad})
	require.Error(t, err)
}

func TestLoadChecks_NoChecks(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "goship.yaml")
	require.NoError(t, os.WriteFile(path, []byte("packages: ./...\n"), 0o600))
	tools, err := LoadChecks([]string{path})
	require.NoError(t, err)
	assert.Nil(t, tools)
}

func TestParseChecks_Values(t *testing.T) {
	names, tools, disabled, err := parseChecks([]any{"gofmt", "staticcheck"})
	require.NoError(t, err)
	assert.Equal(t, []string{"gofmt", "staticcheck"}, names)
	assert.Nil(t, tools)
	assert.Nil(t, disabled)

	_, _, _, err = parseChecks([]any{"gofmt", 3})
	require.Error(t, err)

	_, _, _, err = parseChecks(3)
	require.Error(t, err)

	_, _, _, err = parseChecks(map[any]any{1: "gofmt"})
	require.Error(t, err)
}

func TestParseTool_Errors(t *testing.T) {
	_, err := parseTool("staticcheck", map[string]any{"version": 3})
	require.Error(t, err)

	_, err = parseTool("staticcheck", map[string]any{"args": 3})
	require.Error(t, err)

	_, err = parseTool("staticcheck", map[string]any{"packages": []any{3}})
	require.Error(t, err)

	_, err = parseTool("staticcheck", map[string]any{"nope": true})
	require.Error(t, err)
}

func TestParseCheckMap_Values(t *testing.T) {
	names, _, _, err := parseCheckMap(map[string]any{"gofmt": map[string]any{}})
	require.NoError(t, err)
	assert.Equal(t, []string{"gofmt"}, names)

	_, _, _, err = parseCheckMap(map[string]any{"gofmt": map[any]any{"version": "v1"}})
	require.Error(t, err)

	_, _, _, err = parseCheckMap(map[string]any{"gofmt": 3})
	require.Error(t, err)
}

func TestToStrings(t *testing.T) {
	got, err := toStrings("a")
	require.NoError(t, err)
	assert.Equal(t, []string{"a"}, got)

	got, err = toStrings([]string{"a", "b"})
	require.NoError(t, err)
	assert.Equal(t, []string{"a", "b"}, got)

	_, err = toStrings(3)
	require.Error(t, err)
}

func TestLoader_ChecksAliases(t *testing.T) {
	cli := loadConfig(t, "checks: [default]\n")
	assert.Equal(t, []string{"default"}, cli.Checks)
	names, err := check.Normalize(cli.Checks, nil)
	require.NoError(t, err)
	assert.Equal(t, []string{"gofmt", "vet", "tidy"}, names)

	cli = loadConfig(t, "checks: [all]\n")
	assert.Equal(t, []string{"all"}, cli.Checks)
	names, err = check.Normalize(cli.Checks, nil)
	require.NoError(t, err)
	assert.Equal(t, []string{"gofmt", "vet", "tidy", "staticcheck", "deadcode"}, names)

	cli = loadConfig(t, "checks:\n  all: true\n")
	assert.Equal(t, []string{"all"}, cli.Checks)
	names, err = check.Normalize(cli.Checks, nil)
	require.NoError(t, err)
	assert.Equal(t, []string{"gofmt", "vet", "tidy", "staticcheck", "deadcode"}, names)
}
