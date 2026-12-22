package apikey

import (
	datatype "github.com/pocket-id/pocket-id/backend/internal/model/types"
)

type apiKeyCreateDto struct {
	Name        string              `json:"name" binding:"required,min=3,max=50" unorm:"nfc"`
	Description *string             `json:"description" binding:"omitempty,max=1000" unorm:"nfc"`
	ExpiresAt   datatype.DateTime   `json:"expiresAt" binding:"required"`
	Scopes      datatype.StringList `json:"scopes" binding:"required,min=1"`
}

type apiKeyUpdateDto struct {
	Name        string              `json:"name" binding:"required,min=3,max=50" unorm:"nfc"`
	Description *string             `json:"description" binding:"omitempty,max=1000" unorm:"nfc"`
	Scopes      datatype.StringList `json:"scopes" binding:"required,min=1"`
}

type apiKeyRenewDto struct {
	ExpiresAt        datatype.DateTime `json:"expiresAt" binding:"required"`
	GracePeriodHours int               `json:"gracePeriodHours" binding:"min=0"`
}

type apiKeyDto struct {
	ID                   string              `json:"id"`
	Name                 string              `json:"name"`
	Description          *string             `json:"description"`
	ExpiresAt            datatype.DateTime   `json:"expiresAt"`
	LastUsedAt           *datatype.DateTime  `json:"lastUsedAt"`
	CreatedAt            datatype.DateTime   `json:"createdAt"`
	ExpirationEmailSent  bool                `json:"expirationEmailSent"`
	Scopes               datatype.StringList `json:"scopes"`
	PreviousKeyExpiresAt *datatype.DateTime  `json:"previousKeyExpiresAt"`
}

type apiKeyResponseDto struct {
	ApiKey apiKeyDto `json:"apiKey"`
	Token  string    `json:"token"`
}
