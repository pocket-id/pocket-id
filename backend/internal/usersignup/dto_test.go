package usersignup

import (
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/pocket-id/pocket-id/backend/internal/httpserver"
	"github.com/pocket-id/pocket-id/backend/internal/utils"
)

func TestEmailLengthIsLimited(t *testing.T) {
	email := "user@" + strings.Repeat(strings.Repeat("a", 60)+".", 5) + "com"
	require.ErrorContains(t, httpserver.Validate(&signUpDto{Username: "user", Email: &email}), "max")
	require.ErrorContains(t, httpserver.Validate(&signupTokenCreateDto{TTL: utils.JSONDuration{Duration: time.Hour}, UsageLimit: 1, Email: email}), "max")
}
