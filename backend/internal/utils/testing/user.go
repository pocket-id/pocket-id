//go:build unit

package testing

import (
	"testing"

	"github.com/stretchr/testify/require"
	"gorm.io/gorm"

	"github.com/pocket-id/pocket-id/backend/internal/model"
)

// CreateUser creates the user together with the default preferences that creating a user through the service adds
func CreateUser(t *testing.T, db *gorm.DB, user *model.User) {
	t.Helper()
	require.NoError(t, db.Create(user).Error)
	require.NoError(t, db.Select("UserID").Create(&model.UserPreference{UserID: user.ID}).Error)
}
