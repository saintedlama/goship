package tester

import (
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

const passingJSON = `
{"Action":"run","Package":"example.com/foo","Test":"TestAdd"}
{"Action":"output","Package":"example.com/foo","Test":"TestAdd","Output":"--- PASS: TestAdd (0.00s)\n"}
{"Action":"pass","Package":"example.com/foo","Test":"TestAdd","Elapsed":0.001}
{"Action":"pass","Package":"example.com/foo","Elapsed":0.001}
`

const failingJSON = `
{"Action":"run","Package":"example.com/foo","Test":"TestBad"}
{"Action":"output","Package":"example.com/foo","Test":"TestBad","Output":"    foo_test.go:10: expected 1 got 2\n"}
{"Action":"output","Package":"example.com/foo","Test":"TestBad","Output":"--- FAIL: TestBad (0.00s)\n"}
{"Action":"fail","Package":"example.com/foo","Test":"TestBad","Elapsed":0.002}
{"Action":"fail","Package":"example.com/foo","Elapsed":0.002}
`

const mixedJSON = `
{"Action":"run","Package":"example.com/foo","Test":"TestOK"}
{"Action":"pass","Package":"example.com/foo","Test":"TestOK","Elapsed":0.001}
{"Action":"run","Package":"example.com/foo","Test":"TestBad"}
{"Action":"output","Package":"example.com/foo","Test":"TestBad","Output":"--- FAIL\n"}
{"Action":"fail","Package":"example.com/foo","Test":"TestBad","Elapsed":0.002}
{"Action":"fail","Package":"example.com/foo","Elapsed":0.003}
`

func TestParse_Passing(t *testing.T) {
	r, err := Parse(strings.NewReader(passingJSON))
	require.NoError(t, err)
	assert.Equal(t, 1, r.Passed())
	assert.Equal(t, 0, r.Failed())
	assert.False(t, r.HasFailures())
}

func TestParse_Failing(t *testing.T) {
	r, err := Parse(strings.NewReader(failingJSON))
	require.NoError(t, err)
	assert.Equal(t, 1, r.Failed())
	assert.True(t, r.HasFailures())
	assert.NotEmpty(t, r.Packages[0].Cases[0].Output)
}

func TestParse_Mixed(t *testing.T) {
	r, err := Parse(strings.NewReader(mixedJSON))
	require.NoError(t, err)
	assert.Equal(t, 1, r.Passed())
	assert.Equal(t, 1, r.Failed())
	assert.Len(t, r.Packages, 1)
}

func TestParse_PackageAction(t *testing.T) {
	r, err := Parse(strings.NewReader(passingJSON))
	require.NoError(t, err)
	assert.Equal(t, "pass", r.Packages[0].Action)
}

func TestParseWithHandler_StreamsEventsInOrder(t *testing.T) {
	var actions []string
	r, err := ParseWithHandler(strings.NewReader(mixedJSON), func(ev Event) {
		actions = append(actions, ev.Action+":"+ev.Test)
	})
	require.NoError(t, err)
	assert.Equal(t, 1, r.Passed())
	assert.Equal(t, 1, r.Failed())
	assert.Equal(t, []string{
		"run:TestOK",
		"pass:TestOK",
		"run:TestBad",
		"output:TestBad",
		"fail:TestBad",
		"fail:",
	}, actions)
}

func TestParse_Timestamps(t *testing.T) {
	input := `
{"Time":"2026-01-01T10:00:00Z","Action":"start","Package":"example.com/foo"}
{"Time":"2026-01-01T10:00:01Z","Action":"run","Package":"example.com/foo","Test":"TestOne"}
{"Time":"2026-01-01T10:00:03Z","Action":"pass","Package":"example.com/foo","Test":"TestOne","Elapsed":2.0}
{"Time":"2026-01-01T10:00:04Z","Action":"pass","Package":"example.com/foo","Elapsed":4.0}
`
	r, err := Parse(strings.NewReader(input))
	require.NoError(t, err)

	assert.Equal(t, time.Date(2026, 1, 1, 10, 0, 0, 0, time.UTC), r.Start)
	assert.Equal(t, time.Date(2026, 1, 1, 10, 0, 4, 0, time.UTC), r.Stop)

	pkg := r.Packages[0]
	assert.Equal(t, time.Date(2026, 1, 1, 10, 0, 0, 0, time.UTC), pkg.Start)
	assert.Equal(t, time.Date(2026, 1, 1, 10, 0, 4, 0, time.UTC), pkg.Stop)

	tc := pkg.Cases[0]
	assert.Equal(t, time.Date(2026, 1, 1, 10, 0, 1, 0, time.UTC), tc.Start)
	assert.Equal(t, time.Date(2026, 1, 1, 10, 0, 3, 0, time.UTC), tc.Stop)
}
