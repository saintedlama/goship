package export

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
)

func TestFormatRate_NoLines(t *testing.T) {
	assert.Equal(t, "0.0000", formatRate(0, 0))
}

func TestRelativePkg(t *testing.T) {
	assert.Equal(t, "example.com/m/pkg", relativePkg("example.com/m/pkg", ""))
	assert.Equal(t, ".", relativePkg("example.com/m", "example.com/m"))
	assert.Equal(t, "pkg", relativePkg("example.com/m/pkg", "example.com/m"))
}

func TestMapOpenTestStatus_Default(t *testing.T) {
	assert.Equal(t, "SUCCESSFUL", mapOpenTestStatus("unknown"))
}

func TestFirstNonZeroTime_AllZero(t *testing.T) {
	got := firstNonZeroTime(time.Time{}, time.Time{})
	assert.False(t, got.IsZero())
}

func TestStopTime(t *testing.T) {
	start := time.Date(2026, 12, 8, 10, 0, 0, 0, time.UTC)
	assert.Equal(t, start.Add(2*time.Second), stopTime(time.Time{}, start, 2))
	assert.Equal(t, start, stopTime(start, time.Time{}, 2))
}
