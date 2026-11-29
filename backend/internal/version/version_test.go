package version

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestIsRelease(t *testing.T) {
	assert.True(t, isRelease("3.2.0"))
	assert.True(t, isRelease("v3.2.0-next"))
	assert.False(t, isRelease("1234567"))
	assert.False(t, isRelease("a1b2c3d-dirty"))
	assert.False(t, isRelease(""))
}
