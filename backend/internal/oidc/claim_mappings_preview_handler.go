package oidc

import (
	"github.com/gin-gonic/gin"

	"github.com/pocket-id/pocket-id/backend/internal/claimmappingpolicy"
)

type claimMappingsPreviewHandler struct {
	claimsService *ClaimsService
}

func (h *claimMappingsPreviewHandler) previewClaimMappings(c *gin.Context, input claimMappingsPreviewInput) (ClaimMappingsPreview, error) {
	err := claimmappingpolicy.ValidateClaimMappings(input.ClaimMappings)
	if err != nil {
		return ClaimMappingsPreview{}, err
	}

	preview, err := h.claimsService.PreviewClaimMappings(c.Request.Context(), input.UserID, input.Scopes, claimmappingpolicy.ClaimMappingsFromDto(input.ClaimMappings))
	if err != nil {
		return ClaimMappingsPreview{}, err
	}

	return *preview, nil
}
