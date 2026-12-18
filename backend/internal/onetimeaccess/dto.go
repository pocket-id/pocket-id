package onetimeaccess

import (
	"github.com/pocket-id/pocket-id/backend/internal/utils"
)

type tokenCreateDto struct {
	TTL utils.JSONDuration `json:"ttl" binding:"ttl"`
}

type tokenCreatedDto struct {
	Token string `json:"token"`
}

type emailAsUnauthenticatedUserDto struct {
	Email        string `json:"email" binding:"required,email" unorm:"nfc"`
	RedirectPath string `json:"redirectPath" binding:"max=2048"`
}

type exchangeTokenDto struct {
	Token string `json:"token"`
}

type emailAsAdminDto struct {
	TTL utils.JSONDuration `json:"ttl" binding:"ttl"`
}
