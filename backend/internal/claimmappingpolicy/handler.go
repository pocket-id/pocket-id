package claimmappingpolicy

import (
	"context"

	"github.com/gin-gonic/gin"
	"github.com/pocket-id/pocket-id/backend/internal/dto"
	"github.com/pocket-id/pocket-id/backend/internal/utils"
)

type handler struct {
	service *Service
}

func newHandler(service *Service) *handler {
	return &handler{service: service}
}

func (h *handler) list(c *gin.Context) (dto.Paginated[ClaimMappingPolicyMetadataDto], error) {
	return h.listPolicies(c.Request.Context(), c.Query("search"), utils.ParseListRequestOptions(c))
}

func (h *handler) listPolicies(ctx context.Context, searchTerm string, listRequestOptions utils.ListRequestOptions) (dto.Paginated[ClaimMappingPolicyMetadataDto], error) {
	claimMappingPolicies, pagination, err := h.service.ListClaimMappingPolicy(ctx, searchTerm, listRequestOptions)
	if err != nil {
		return dto.Paginated[ClaimMappingPolicyMetadataDto]{}, err
	}

	clientCounts, err := h.service.ClientCounts(ctx, claimMappingPolicies)
	if err != nil {
		return dto.Paginated[ClaimMappingPolicyMetadataDto]{}, err
	}

	dtos := make([]ClaimMappingPolicyMetadataDto, len(claimMappingPolicies))
	for i, claimMappingPolicy := range claimMappingPolicies {
		dtos[i] = ClaimMappingPolicyMetadataDto{
			ID:          claimMappingPolicy.ID,
			Name:        claimMappingPolicy.Name,
			IsDefault:   claimMappingPolicy.IsDefault,
			CreatedAt:   claimMappingPolicy.CreatedAt,
			ClaimCount:  len(claimMappingPolicy.ClaimMappings),
			ClientCount: clientCounts[claimMappingPolicy.ID],
		}
	}
	return dto.Paginated[ClaimMappingPolicyMetadataDto]{
		Data:       dtos,
		Pagination: pagination,
	}, nil
}

func (h *handler) create(c *gin.Context, input ClaimMappingPolicyDto) (ClaimMappingPolicyDto, error) {
	claimMappingPolicy, err := h.service.CreateClaimMappingPolicy(c.Request.Context(), input)
	if err != nil {
		return ClaimMappingPolicyDto{}, err
	}

	return h.toDto(c.Request.Context(), claimMappingPolicy)
}

func (h *handler) get(c *gin.Context) (ClaimMappingPolicyDto, error) {
	claimMappingPolicy, err := h.service.GetClaimMappingPolicy(c.Request.Context(), c.Param("id"))
	if err != nil {
		return ClaimMappingPolicyDto{}, err
	}

	return h.toDto(c.Request.Context(), claimMappingPolicy)
}

func (h *handler) toDto(ctx context.Context, claimMappingPolicy ClaimMappingPolicy) (ClaimMappingPolicyDto, error) {
	clientCounts, err := h.service.ClientCounts(ctx, []ClaimMappingPolicy{claimMappingPolicy})
	if err != nil {
		return ClaimMappingPolicyDto{}, err
	}

	var claimMappingPolicyDto ClaimMappingPolicyDto
	err = dto.MapStruct(claimMappingPolicy, &claimMappingPolicyDto)
	if err != nil {
		return ClaimMappingPolicyDto{}, err
	}
	claimMappingPolicyDto.ClaimCount = len(claimMappingPolicy.ClaimMappings)
	claimMappingPolicyDto.ClientCount = clientCounts[claimMappingPolicy.ID]
	return claimMappingPolicyDto, nil
}

func (h *handler) delete(c *gin.Context) error {
	return h.service.DeleteClaimMappingPolicy(c.Request.Context(), c.Param("id"))
}

func (h *handler) update(c *gin.Context, update dto.Update[ClaimMappingPolicyDto]) (ClaimMappingPolicyDto, error) {
	claimMappingPolicy, err := h.service.UpdateClaimMappingPolicy(c.Request.Context(), c.Param("id"), update)
	if err != nil {
		return ClaimMappingPolicyDto{}, err
	}

	return h.toDto(c.Request.Context(), claimMappingPolicy)
}

func (h *handler) listClients(c *gin.Context) (dto.Paginated[dto.ClientMetaDataDto], error) {
	searchTerm := c.Query("search")
	listRequestOptions := utils.ParseListRequestOptions(c)

	clients, pagination, err := h.service.ListClientsByClaimMappingPolicy(
		c.Request.Context(), c.Param("id"), searchTerm, listRequestOptions,
	)
	if err != nil {
		return dto.Paginated[dto.ClientMetaDataDto]{}, err
	}

	var dtos []dto.ClientMetaDataDto
	err = dto.MapStructList(clients, &dtos)
	if err != nil {
		return dto.Paginated[dto.ClientMetaDataDto]{}, err
	}

	return dto.Paginated[dto.ClientMetaDataDto]{
		Data:       dtos,
		Pagination: pagination,
	}, nil
}

func (h *handler) listAssignableClients(c *gin.Context) (dto.Paginated[dto.ClientMetaDataDto], error) {
	searchTerm := c.Query("search")
	listRequestOptions := utils.ParseListRequestOptions(c)

	clients, pagination, err := h.service.ListAssignableClients(
		c.Request.Context(), c.Param("id"), searchTerm, listRequestOptions,
	)
	if err != nil {
		return dto.Paginated[dto.ClientMetaDataDto]{}, err
	}

	var dtos []dto.ClientMetaDataDto
	err = dto.MapStructList(clients, &dtos)
	if err != nil {
		return dto.Paginated[dto.ClientMetaDataDto]{}, err
	}

	return dto.Paginated[dto.ClientMetaDataDto]{
		Data:       dtos,
		Pagination: pagination,
	}, nil
}

func (h *handler) assignClient(c *gin.Context) error {
	err := h.service.AssignClientToClaimMappingPolicy(
		c.Request.Context(), c.Param("id"), c.Param("clientId"),
	)
	if err != nil {
		return err
	}

	return nil
}

func (h *handler) removeClient(c *gin.Context) error {
	err := h.service.RemoveClientFromClaimMappingPolicy(
		c.Request.Context(), c.Param("id"), c.Param("clientId"),
	)
	if err != nil {
		return err
	}

	return nil
}
