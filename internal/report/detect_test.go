package report

import (
	"bytes"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func mapEnv(vars map[string]string) func(string) string {
	return func(k string) string {
		return vars[k]
	}
}

func TestDetect_NonCI_SelectsTerminal(t *testing.T) {
	rep := Detect(Env{Getenv: mapEnv(nil), IsTTY: true})
	assert.Equal(t, "terminal", rep.Name())
	tr, ok := rep.(*TerminalReporter)
	require.True(t, ok)
	assert.True(t, tr.Capabilities.Color)
}

func TestDetect_GenericCIWithoutCapabilities_FallsBackToTerminal(t *testing.T) {
	rep := Detect(Env{
		Getenv: mapEnv(map[string]string{"CI": "true"}),
		IsTTY:  false,
	})
	assert.Equal(t, "terminal", rep.Name())
	tr, ok := rep.(*TerminalReporter)
	require.True(t, ok)
	assert.False(t, tr.Capabilities.Color)
}

func TestDetect_GitHubActionsCapabilities(t *testing.T) {
	rep := Detect(Env{
		Getenv: mapEnv(map[string]string{
			"GITHUB_ACTIONS":      "true",
			"GITHUB_STEP_SUMMARY": "/tmp/summary.md",
		}),
	})
	assert.Equal(t, "github", rep.Name())
	gh, ok := rep.(*GitHubReporter)
	require.True(t, ok)
	assert.True(t, gh.Capabilities.StepSummary)
	assert.True(t, gh.Capabilities.Annotations)
	assert.Equal(t, "/tmp/summary.md", gh.SummaryPath)
}

func TestDetect_StepSummaryOnly_DisablesAnnotations(t *testing.T) {
	rep := Detect(Env{
		Getenv: mapEnv(map[string]string{
			"GITHUB_STEP_SUMMARY": "/tmp/summary.md",
		}),
	})
	gh, ok := rep.(*GitHubReporter)
	require.True(t, ok)
	assert.True(t, gh.Capabilities.StepSummary)
	assert.False(t, gh.Capabilities.Annotations)
}

func TestDetect_ColorCapabilities(t *testing.T) {
	t.Run("NO_COLOR disables color on TTY", func(t *testing.T) {
		rep := Detect(Env{
			Getenv: mapEnv(map[string]string{"NO_COLOR": "1"}),
			IsTTY:  true,
		})
		assert.False(t, rep.(*TerminalReporter).Capabilities.Color)
	})

	t.Run("TERM=dumb disables color on TTY", func(t *testing.T) {
		rep := Detect(Env{
			Getenv: mapEnv(map[string]string{"TERM": "dumb"}),
			IsTTY:  true,
		})
		assert.False(t, rep.(*TerminalReporter).Capabilities.Color)
	})

	t.Run("FORCE_COLOR enables color on non-TTY", func(t *testing.T) {
		rep := Detect(Env{
			Getenv: mapEnv(map[string]string{"FORCE_COLOR": "1"}),
			IsTTY:  false,
		})
		assert.True(t, rep.(*TerminalReporter).Capabilities.Color)
	})
}

func TestRegistry_ExtensibleCustomProvider(t *testing.T) {
	reg := DefaultRegistry()
	reg.Register(Provider{
		Name: "custom",
		Detect: func(env Env) (Reporter, bool) {
			if env.env("CUSTOM_CI_SUMMARY") != "" {
				return &fakeReporter{name: "custom"}, true
			}
			return nil, false
		},
		New: func(env Env) Reporter { return &fakeReporter{name: "custom"} },
	})

	rep := reg.Detect(Env{Getenv: mapEnv(map[string]string{"CUSTOM_CI_SUMMARY": "1"})})
	assert.Equal(t, "custom", rep.Name())

	explicit, err := reg.Select("custom", Env{Getenv: mapEnv(nil)})
	require.NoError(t, err)
	assert.Equal(t, "custom", explicit.Name())
}

func TestSelect_ExplicitAndUnknown(t *testing.T) {
	var buf bytes.Buffer
	rep, err := Select("github", Env{Getenv: mapEnv(nil), Out: &buf})
	require.NoError(t, err)
	assert.Equal(t, "github", rep.Name())

	_, err = Select("nonexistent", Env{Getenv: mapEnv(nil)})
	require.Error(t, err)
	assert.Contains(t, err.Error(), "unknown reporter")
}

type fakeReporter struct{ name string }

func (f *fakeReporter) Name() string      { return f.name }
func (f *fakeReporter) Report(Data) error { return nil }
