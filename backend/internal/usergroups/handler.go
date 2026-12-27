package usergroups

import (
	"context"
	"fmt"

	"github.com/gin-gonic/gin"

	"github.com/pocket-id/pocket-id/backend/internal/appconfig"
	"github.com/pocket-id/pocket-id/backend/internal/auditlogs"
	"github.com/pocket-id/pocket-id/backend/internal/dto"
	"github.com/pocket-id/pocket-id/backend/internal/model"
	"github.com/pocket-id/pocket-id/backend/internal/utils"
)

type handler struct {
	appConfig appconfig.AppConfigResolver
	service   *Service
}

func newHandler(appConfig appconfig.AppConfigResolver, service *Service) *handler {
	return &handler{appConfig: appConfig, service: service}
}

func (h *handler) list(c *gin.Context) (dto.Paginated[dto.UserGroupMinimalDto], error) {
	return h.listGroups(c.Request.Context(), c.Query("search"), utils.ParseListRequestOptions(c))
}

func (h *handler) listGroups(ctx context.Context, searchTerm string, listRequestOptions utils.ListRequestOptions) (dto.Paginated[dto.UserGroupMinimalDto], error) {
	groups, pagination, err := h.service.List(ctx, searchTerm, listRequestOptions)
	if err != nil {
		return dto.Paginated[dto.UserGroupMinimalDto]{}, err
	}

	// Map the user groups to DTOs
	var groupsDto = make([]dto.UserGroupMinimalDto, len(groups))
	for i, group := range groups {
		var groupDto dto.UserGroupMinimalDto
		if err := dto.MapStruct(group, &groupDto); err != nil {
			return dto.Paginated[dto.UserGroupMinimalDto]{}, err
		}
		groupsDto[i] = groupDto
	}
	if err := h.service.FillMemberCounts(ctx, groupsDto); err != nil {
		return dto.Paginated[dto.UserGroupMinimalDto]{}, err
	}

	return dto.Paginated[dto.UserGroupMinimalDto]{Data: groupsDto, Pagination: pagination}, nil
}

func (h *handler) get(c *gin.Context) (dto.UserGroupDto, error) {
	group, err := h.service.Get(c.Request.Context(), c.Param("id"))
	if err != nil {
		return dto.UserGroupDto{}, err
	}

	return h.toDto(c, group)
}

func (h *handler) create(c *gin.Context, input dto.UserGroupCreateDto) (dto.UserGroupDto, error) {
	group, err := h.service.Create(c.Request.Context(), input, auditlogs.OriginFrom(c))
	if err != nil {
		return dto.UserGroupDto{}, err
	}

	var groupDto dto.UserGroupDto
	if err := dto.MapStruct(group, &groupDto); err != nil {
		return dto.UserGroupDto{}, err
	}

	return groupDto, nil
}

func (h *handler) update(c *gin.Context, update dto.Update[dto.UserGroupCreateDto]) (dto.UserGroupDto, error) {
	dbConfig, err := h.appConfig.GetConfig(c.Request.Context())
	if err != nil {
		return dto.UserGroupDto{}, fmt.Errorf("error loading app configuration: %w", err)
	}

	group, err := h.service.Update(c.Request.Context(), dbConfig, c.Param("id"), update, auditlogs.OriginFrom(c))
	if err != nil {
		return dto.UserGroupDto{}, err
	}

	return h.toDto(c, group)
}

func (h *handler) delete(c *gin.Context) error {
	dbConfig, err := h.appConfig.GetConfig(c.Request.Context())
	if err != nil {
		return fmt.Errorf("error loading app configuration: %w", err)
	}

	return h.service.Delete(c.Request.Context(), dbConfig, c.Param("id"), auditlogs.OriginFrom(c))
}

func (h *handler) updateUsers(c *gin.Context, input dto.UserGroupUpdateUsersDto) (dto.UserGroupDto, error) {
	err := h.service.ChangeUsers(c.Request.Context(), c.Param("id"), replaceMembers(input.UserIDs), auditlogs.OriginFrom(c))
	if err != nil {
		return dto.UserGroupDto{}, err
	}

	return h.get(c)
}

func (h *handler) addUsers(c *gin.Context, input dto.UserGroupUpdateUsersDto) error {
	return h.service.AddUsers(c.Request.Context(), c.Param("id"), input.UserIDs, auditlogs.OriginFrom(c))
}

func (h *handler) removeUser(c *gin.Context) error {
	return h.service.RemoveUser(c.Request.Context(), c.Param("id"), c.Param("userId"), auditlogs.OriginFrom(c))
}

func (h *handler) updateAllowedClients(c *gin.Context, input dto.UserGroupUpdateAllowedClientsDto) (dto.UserGroupDto, error) {
	userGroup, err := h.service.UpdateAllowedClient(c.Request.Context(), c.Param("id"), input, auditlogs.OriginFrom(c))
	if err != nil {
		return dto.UserGroupDto{}, err
	}

	return h.toDto(c, userGroup)
}

// toDto maps a group and loads its users for the response, unless the caller asked to leave them out
func (h *handler) toDto(c *gin.Context, group model.UserGroup) (dto.UserGroupDto, error) {
	if c.Query("includeUsers") != "false" {
		err := h.service.loadUsers(c.Request.Context(), &group)
		if err != nil {
			return dto.UserGroupDto{}, err
		}
	}

	var groupDto dto.UserGroupDto
	err := dto.MapStruct(group, &groupDto)
	return groupDto, err
}
