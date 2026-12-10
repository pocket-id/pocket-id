package oidc

import (
	"context"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/gin-gonic/gin"

	"github.com/pocket-id/pocket-id/backend/internal/appconfig"
	"github.com/pocket-id/pocket-id/backend/internal/apperror"
	"github.com/pocket-id/pocket-id/backend/internal/auditlogs"
	"github.com/pocket-id/pocket-id/backend/internal/authz"
	"github.com/pocket-id/pocket-id/backend/internal/dto"
	"github.com/pocket-id/pocket-id/backend/internal/httpserver"
	"github.com/pocket-id/pocket-id/backend/internal/model"
	"github.com/pocket-id/pocket-id/backend/internal/utils"
)

type clientHandler struct {
	service   *clientService
	appConfig appconfig.AppConfigResolver
	apiAccess APIAccessProvider
	// Fills the member counts of the allowed groups, which the client's Access tab lists
	groupMembers GroupMemberCounter
}

func (h *clientHandler) getClientHandler(c *gin.Context) (dto.ClientWithAllowedUserGroupsDto, error) {
	clientId := c.Param("id")
	client, err := h.service.GetClient(c.Request.Context(), clientId)
	if err != nil {
		return dto.ClientWithAllowedUserGroupsDto{}, err
	}

	return h.toClientWithAllowedUserGroupsDto(c.Request.Context(), client)
}

func (h *clientHandler) toClientWithAllowedUserGroupsDto(ctx context.Context, client model.Client) (dto.ClientWithAllowedUserGroupsDto, error) {
	var clientDto dto.ClientWithAllowedUserGroupsDto
	if err := dto.MapStruct(client, &clientDto); err != nil {
		return dto.ClientWithAllowedUserGroupsDto{}, err
	}
	clientDto.HasDarkLogo = client.HasDarkLogo()

	if err := h.groupMembers.FillMemberCounts(ctx, clientDto.AllowedUserGroups); err != nil {
		return dto.ClientWithAllowedUserGroupsDto{}, err
	}
	return clientDto, nil
}

func (h *clientHandler) listClientsHandler(c *gin.Context) (dto.Paginated[dto.ClientWithAllowedGroupsDto], error) {
	searchTerm := c.Query("search")
	listRequestOptions := utils.ParseListRequestOptions(c)

	clients, pagination, err := h.service.ListClients(c.Request.Context(), searchTerm, listRequestOptions)
	if err != nil {
		return dto.Paginated[dto.ClientWithAllowedGroupsDto]{}, err
	}

	// Map the user groups to DTOs
	var clientsDto = make([]dto.ClientWithAllowedGroupsDto, len(clients))
	for i, client := range clients {
		var clientDto dto.ClientWithAllowedGroupsDto
		if err := dto.MapStruct(client, &clientDto); err != nil {
			return dto.Paginated[dto.ClientWithAllowedGroupsDto]{}, err
		}
		clientDto.HasDarkLogo = client.HasDarkLogo()
		clientsDto[i] = clientDto
	}

	return dto.Paginated[dto.ClientWithAllowedGroupsDto]{
		Data:       clientsDto,
		Pagination: pagination,
	}, nil
}

func (h *clientHandler) createClientHandler(c *gin.Context, input dto.ClientCreateDto) (dto.ClientCreatedDto, error) {
	config, err := h.appConfig.GetConfig(c.Request.Context())
	if err != nil {
		return dto.ClientCreatedDto{}, err
	}

	client, createdSecret, err := h.service.CreateClient(c.Request.Context(), input, auditlogs.OriginFrom(c), config.AutoCreateClientSecret.IsTrue())
	if err != nil {
		return dto.ClientCreatedDto{}, err
	}

	var clientDto dto.ClientCreatedDto
	err = dto.MapStruct(client, &clientDto)
	if err != nil {
		return dto.ClientCreatedDto{}, err
	}
	if createdSecret != "" {
		var secretDto dto.ClientSecretCreatedDto
		if err := dto.MapStruct(client.Credentials.Secrets[0], &secretDto); err != nil {
			return dto.ClientCreatedDto{}, err
		}
		secretDto.Secret = createdSecret
		clientDto.CreatedSecret = &secretDto
	}

	return clientDto, nil
}

func (h *clientHandler) deleteClientHandler(c *gin.Context) error {
	return h.service.DeleteClient(c.Request.Context(), c.Param("id"), auditlogs.OriginFrom(c))
}

func (h *clientHandler) updateClientHandler(c *gin.Context, update dto.Update[dto.ClientUpdateDto]) (dto.ClientWithAllowedUserGroupsDto, error) {
	client, err := h.service.UpdateClient(c.Request.Context(), c.Param("id"), update, auditlogs.OriginFrom(c))
	if err != nil {
		return dto.ClientWithAllowedUserGroupsDto{}, err
	}

	return h.toClientWithAllowedUserGroupsDto(c.Request.Context(), client)
}

func (h *clientHandler) refreshClientMetadataHandler(c *gin.Context) (dto.ClientWithAllowedUserGroupsDto, error) {
	client, err := h.service.RefreshClientMetadata(c.Request.Context(), c.Param("id"))
	if err != nil {
		return dto.ClientWithAllowedUserGroupsDto{}, err
	}

	return h.toClientWithAllowedUserGroupsDto(c.Request.Context(), client)
}

func (h *clientHandler) listClientSecretsHandler(c *gin.Context) ([]dto.ClientSecretDto, error) {
	secrets, err := h.service.ListClientSecrets(c.Request.Context(), c.Param("id"))
	if err != nil {
		return nil, err
	}

	var secretsDto []dto.ClientSecretDto
	err = dto.MapStructList(secrets, &secretsDto)
	if err != nil {
		return nil, err
	}

	return secretsDto, nil
}

func (h *clientHandler) createClientSecretHandler(c *gin.Context) (dto.ClientSecretCreatedDto, error) {
	// The body is optional, so it is bound here instead of by the endpoint
	var input dto.ClientSecretCreateDto
	err := httpserver.BindOptionalJSON(c, &input)
	if err != nil {
		return dto.ClientSecretCreatedDto{}, err
	}

	created, secret, err := h.service.CreateClientSecret(c.Request.Context(), c.Param("id"), input, auditlogs.OriginFrom(c))
	if err != nil {
		return dto.ClientSecretCreatedDto{}, err
	}

	var secretDto dto.ClientSecretCreatedDto
	err = dto.MapStruct(created, &secretDto)
	secretDto.Secret = secret
	return secretDto, err
}

func (h *clientHandler) deleteClientSecretHandler(c *gin.Context) error {
	return h.service.DeleteClientSecret(c.Request.Context(), c.Param("id"), c.Param("secretId"), auditlogs.OriginFrom(c))
}

func (h *clientHandler) getClientLogoHandler(c *gin.Context) error {
	lightLogo, _ := strconv.ParseBool(c.DefaultQuery("light", "true"))

	reader, size, mimeType, err := h.service.GetClientLogo(c.Request.Context(), c.Param("id"), lightLogo)
	if err != nil {
		return err
	}
	defer reader.Close()

	utils.SetCacheControlHeader(c, 15*time.Minute, 12*time.Hour)

	c.Header("Content-Type", mimeType)
	// An uploaded SVG opened directly renders as a document, so a second policy sandboxes it to keep it from running scripts
	c.Writer.Header().Add("Content-Security-Policy", "sandbox")
	c.DataFromReader(http.StatusOK, size, mimeType, reader, nil)
	return nil
}

func (h *clientHandler) updateClientLogoHandler(c *gin.Context) error {
	file, err := httpserver.FormFile(c, "file")
	if err != nil {
		return err
	}

	lightLogo, _ := strconv.ParseBool(c.DefaultQuery("light", "true"))

	return h.service.UpdateClientLogo(c.Request.Context(), c.Param("id"), file, lightLogo)
}

func (h *clientHandler) deleteClientLogoHandler(c *gin.Context) error {
	var err error

	lightLogo, _ := strconv.ParseBool(c.DefaultQuery("light", "true"))
	if lightLogo {
		err = h.service.DeleteClientLogo(c.Request.Context(), c.Param("id"))
	} else {
		err = h.service.DeleteClientDarkLogo(c.Request.Context(), c.Param("id"))
	}

	if err != nil {
		return err
	}

	return nil
}

func (h *clientHandler) updateAllowedUserGroupsHandler(c *gin.Context, input dto.ClientUpdateAllowedUserGroupsDto) (dto.ClientWithAllowedUserGroupsDto, error) {
	client, err := h.service.UpdateAllowedUserGroups(c.Request.Context(), c.Param("id"), input, auditlogs.OriginFrom(c))
	if err != nil {
		return dto.ClientWithAllowedUserGroupsDto{}, err
	}

	return h.toClientWithAllowedUserGroupsDto(c.Request.Context(), client)
}

func (h *clientHandler) listOwnAuthorizedClientsHandler(c *gin.Context) (dto.Paginated[dto.AuthorizedClientDto], error) {
	return h.listAuthorizedClients(c, authz.PrincipalFrom(c).UserID)
}

func (h *clientHandler) listAuthorizedClientsHandler(c *gin.Context) (dto.Paginated[dto.AuthorizedClientDto], error) {
	return h.listAuthorizedClients(c, c.Param("id"))
}

func (h *clientHandler) listAuthorizedClients(c *gin.Context, userID string) (dto.Paginated[dto.AuthorizedClientDto], error) {
	searchTerm := c.Query("search")
	listRequestOptions := utils.ParseListRequestOptions(c)

	authorizedClients, pagination, err := h.service.ListAuthorizedClients(c.Request.Context(), userID, searchTerm, listRequestOptions)
	if err != nil {
		return dto.Paginated[dto.AuthorizedClientDto]{}, err
	}

	// Map the clients to DTOs
	var authorizedClientsDto []dto.AuthorizedClientDto
	if err := dto.MapStructList(authorizedClients, &authorizedClientsDto); err != nil {
		return dto.Paginated[dto.AuthorizedClientDto]{}, err
	}

	return dto.Paginated[dto.AuthorizedClientDto]{Data: authorizedClientsDto, Pagination: pagination}, nil
}

func (h *clientHandler) revokeOwnClientAuthorizationHandler(c *gin.Context) error {
	origin := auditlogs.OriginFrom(c)
	return h.service.RevokeAuthorizedClient(c.Request.Context(), origin.Principal.UserID, c.Param("clientId"), origin)
}

func (h *clientHandler) listOwnAccessibleClientsHandler(c *gin.Context) (dto.Paginated[dto.AccessibleClientDto], error) {
	searchTerm := c.Query("search")
	listRequestOptions := utils.ParseListRequestOptions(c)

	userID := authz.PrincipalFrom(c).UserID

	clients, pagination, err := h.service.ListAccessibleClients(c.Request.Context(), userID, searchTerm, listRequestOptions)
	if err != nil {
		return dto.Paginated[dto.AccessibleClientDto]{}, err
	}

	return dto.Paginated[dto.AccessibleClientDto]{
		Data:       clients,
		Pagination: pagination,
	}, nil
}

func (h *clientHandler) getClientPreviewHandler(c *gin.Context) (dto.ClientPreviewDto, error) {
	clientID := c.Param("id")
	userID := c.Param("userId")
	scopes := c.Query("scopes")

	if clientID == "" {
		return dto.ClientPreviewDto{}, apperror.MissingField("clientId")
	}

	if userID == "" {
		return dto.ClientPreviewDto{}, apperror.MissingField("userId")
	}

	preview, err := h.service.GetClientPreview(
		c.Request.Context(),
		clientID,
		userID,
		strings.Split(scopes, " "),
		authz.PrincipalFrom(c).AuthenticationMethod)

	if err != nil {
		return dto.ClientPreviewDto{}, err
	}

	return *preview, nil
}
