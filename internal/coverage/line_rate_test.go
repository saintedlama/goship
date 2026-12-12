package coverage

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestFileCoverage_LineRate(t *testing.T) {
	assert.Zero(t, (&FileCoverage{}).LineRate())

	fc := &FileCoverage{Lines: map[int]int{1: 1, 2: 0, 3: 2, 4: 0}}
	assert.Equal(t, 0.5, fc.LineRate())
}
