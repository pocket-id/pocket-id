package common

import (
	"testing"

	"github.com/stretchr/testify/require"
)

func TestIsReservedClaimIgnoresUnicodeCase(t *testing.T) {
	for _, key := range []string{"ſub", "groupſ"} {
		require.True(t, IsReservedCustomClaim(key), key)
	}
}
