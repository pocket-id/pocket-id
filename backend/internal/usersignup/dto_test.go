package usersignup

import (
	"strings"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/pocket-id/pocket-id/backend/internal/httpserver"
)

func TestSignUpLimitsTheEmailLength(t *testing.T) {
	email := "user@" + strings.Repeat(strings.Repeat("a", 60)+".", 5) + "com"
	require.ErrorContains(t, httpserver.Validate(&signUpDto{Username: "user", Email: &email}), "max")
}
