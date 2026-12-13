package check

import (
	"errors"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestNormalize_MoreEdges(t *testing.T) {
	names, err := Normalize([]string{"gofmt", "none"}, nil)
	require.Error(t, err)
	assert.Contains(t, err.Error(), "none cannot be combined")
	assert.Nil(t, names)

	names, err = Normalize([]string{"", " "}, nil)
	require.NoError(t, err)
	assert.Empty(t, names)
}

func TestCommandResult_ErrorFallback(t *testing.T) {
	result := commandResult(Vet, "  ", errors.New("boom"))
	assert.False(t, result.Passed)
	assert.Equal(t, "boom", result.Output)

	result = commandResult(Vet, "diagnostic\n", errors.New("boom"))
	assert.Equal(t, "diagnostic", result.Output)
}

func TestRunGofmt_MissingDirectory(t *testing.T) {
	result := runGofmt(filepath.Join(t.TempDir(), "missing"))
	assert.False(t, result.Passed)
	assert.Equal(t, Gofmt, result.Name)
	assert.NotEmpty(t, result.Output)
}

func TestRun_SkipsUnknownNames(t *testing.T) {
	assert.Empty(t, Run(t.TempDir(), []string{"unknown"}, nil))
}

func TestStaticcheckArgs(t *testing.T) {
	assert.Equal(t, []string{
		"run",
		"honnef.co/go/tools/cmd/staticcheck@" + DefaultStaticcheckVersion,
		"./...",
	}, staticcheckArgs([]string{"./..."}, Tool{}))

	assert.Equal(t, []string{
		"run",
		"honnef.co/go/tools/cmd/staticcheck@v0.9.0",
		"-checks=all",
		"./internal/...",
	}, staticcheckArgs([]string{"./..."}, Tool{
		Version:  "v0.9.0",
		Args:     []string{"-checks=all"},
		Packages: []string{"./internal/..."},
	}))
}

func TestDeadcodeArgs(t *testing.T) {
	assert.Equal(t, []string{
		"run",
		"golang.org/x/tools/cmd/deadcode@" + DefaultDeadcodeVersion,
		"-test",
		"./...",
	}, deadcodeArgs([]string{"./..."}, Tool{}))

	assert.Equal(t, []string{
		"run",
		"golang.org/x/tools/cmd/deadcode@v0.51.0",
		"-test",
		"./cmd/...",
	}, deadcodeArgs([]string{"./..."}, Tool{
		Version:  "v0.51.0",
		Args:     []string{"-test"},
		Packages: []string{"./cmd/..."},
	}))
}

func TestNormalize_CustomTool(t *testing.T) {
	names, err := Normalize([]string{"revive"}, map[string]Tool{"revive": {}})
	require.NoError(t, err)
	assert.Equal(t, []string{"revive"}, names)
}

func TestRunCommand(t *testing.T) {
	result := runCommand("version", t.TempDir(), "go", "version")
	assert.True(t, result.Passed)
	assert.Equal(t, "version", result.Name)
}

func TestToolPackages(t *testing.T) {
	assert.Equal(t, []string{"./..."}, toolPackages([]string{"./..."}, Tool{}))
	assert.Equal(t, []string{"./cmd/..."}, toolPackages([]string{"./..."}, Tool{Packages: []string{"./cmd/..."}}))
}

func TestCleanCommandOutput(t *testing.T) {
	input := strings.Join([]string{
		"go: downloading honnef.co/go/tools v0.8.2",
		"main.go:7:6: func unused is unused (U1000)",
		"",
		"exit status 1",
	}, "\n")
	assert.Equal(t, "main.go:7:6: func unused is unused (U1000)", cleanCommandOutput(input))
}

func TestParseDiagnostics(t *testing.T) {
	diagnostics := parseDiagnostics(strings.Join([]string{
		"main.go:7:6: func unused is unused (U1000)",
		"internal/check/check.go:42:9: unreachable func: oldCheck",
		"go: build failed",
	}, "\n"))
	assert.Equal(t, []Diagnostic{
		{Path: "main.go", Line: 7, Column: 6, Message: "func unused is unused (U1000)"},
		{Path: "internal/check/check.go", Line: 42, Column: 9, Message: "unreachable func: oldCheck"},
	}, diagnostics)
}

func TestCommandResult_Diagnostics(t *testing.T) {
	result := commandResult(Staticcheck, "go: downloading x\nmain.go:7:6: unused (U1000)\nexit status 1\n", errors.New("exit status 1"))
	assert.False(t, result.Passed)
	assert.Equal(t, "main.go:7:6: unused (U1000)", result.Output)
	assert.Equal(t, []Diagnostic{{Path: "main.go", Line: 7, Column: 6, Message: "unused (U1000)"}}, result.Diagnostics)
}

func TestGofmtDiagnostics(t *testing.T) {
	diagnostics := gofmtDiagnostics("main.go\ninternal/check/check.go\n")
	assert.Equal(t, []Diagnostic{
		{Path: "main.go", Line: 1, Column: 1, Message: "file is not formatted with gofmt"},
		{Path: "internal/check/check.go", Line: 1, Column: 1, Message: "file is not formatted with gofmt"},
	}, diagnostics)
}

func TestTidyDiagnostics(t *testing.T) {
	diff := strings.Join([]string{
		"diff current/go.mod tidy/go.mod",
		"--- current/go.mod",
		"+++ tidy/go.mod",
		"@@ -1,5 +1,3 @@",
		" module example.com/m",
		"",
		" go 1.27.1",
		"-",
		"-require example.com/dep v1.0.0",
		"diff current/go.sum tidy/go.sum",
		"--- current/go.sum",
		"+++ tidy/go.sum",
		"@@ -10,2 +9,0 @@",
		"-example.com/dep v1.0.0 h1:abc",
		"-example.com/dep v1.0.0/go.mod h1:def",
	}, "\n")

	diagnostics := tidyDiagnostics(diff)
	assert.Equal(t, []Diagnostic{
		{Path: "go.mod", Line: 1, Message: "go.mod is not tidy; run go mod tidy"},
		{Path: "go.sum", Line: 10, Message: "go.sum is not tidy; run go mod tidy"},
	}, diagnostics)
}
