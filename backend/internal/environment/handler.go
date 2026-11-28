package environment

import (
	"time"

	"github.com/gin-gonic/gin"

	"github.com/pocket-id/pocket-id/backend/internal/utils"
	"github.com/pocket-id/pocket-id/backend/internal/version"
)

type latestVersionDto struct {
	LatestVersion string `json:"latestVersion"`
}

type currentVersionDto struct {
	CurrentVersion string `json:"currentVersion"`
}

type warningsDto struct {
	Warnings []warning `json:"warnings"`
}

type handler struct {
	service *Service
}

func newHandler(service *Service) *handler {
	return &handler{service: service}
}

func (h *handler) getLatestVersion(c *gin.Context) (latestVersionDto, error) {
	tag, err := h.service.GetLatestVersion(c.Request.Context())
	if err != nil {
		return latestVersionDto{}, err
	}

	utils.SetCacheControlHeader(c, 5*time.Minute, 15*time.Minute)

	return latestVersionDto{LatestVersion: tag}, nil
}

func (h *handler) getCurrentVersion(c *gin.Context) (currentVersionDto, error) {
	return currentVersionDto{CurrentVersion: version.Current}, nil
}

func (h *handler) getWarnings(c *gin.Context) (warningsDto, error) {
	warnings, err := h.service.Warnings(c.Request.Context())
	if err != nil {
		return warningsDto{}, err
	}
	return warningsDto{Warnings: warnings}, nil
}
