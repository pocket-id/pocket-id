package scimsync

import (
	"net/http"

	"github.com/gin-gonic/gin"
	"github.com/italypaleale/francis/actor"

	"github.com/pocket-id/pocket-id/backend/internal/apperror"
	"github.com/pocket-id/pocket-id/backend/internal/dto"
)

type handler struct {
	service *Service
	actors  *actor.Service
}

func (h *handler) getServiceProviderByClient(c *gin.Context) (ScimServiceProviderDTO, error) {
	provider, err := h.service.GetServiceProviderByClient(c.Request.Context(), c.Param("id"))
	if err != nil {
		return ScimServiceProviderDTO{}, err
	}

	return serviceProviderDto(provider)
}

func (h *handler) syncServiceProvider(c *gin.Context) error {
	// Look up the provider here, since an actor on another replica returns its errors without their type
	provider, err := h.service.GetServiceProvider(c.Request.Context(), c.Param("id"))
	if err != nil {
		return err
	}
	if provider.Disabled {
		return apperror.ScimProviderDisabled()
	}

	// The sync runs in the actor's turn, which waits for a scheduled sync that is already running
	_, err = h.actors.Invoke(c.Request.Context(), ActorType, actor.SingletonActorID, methodSyncProvider, c.Param("id"))
	if err != nil {
		return err
	}

	c.Status(http.StatusOK)
	return nil
}

func (h *handler) createServiceProvider(c *gin.Context, input ScimServiceProviderCreateDTO) (ScimServiceProviderDTO, error) {
	provider, err := h.service.CreateServiceProvider(c.Request.Context(), &input)
	if err != nil {
		return ScimServiceProviderDTO{}, err
	}

	return serviceProviderDto(provider)
}

func (h *handler) updateServiceProvider(c *gin.Context, update dto.Update[ScimServiceProviderCreateDTO]) (ScimServiceProviderDTO, error) {
	provider, err := h.service.UpdateServiceProvider(c.Request.Context(), c.Param("id"), update)
	if err != nil {
		return ScimServiceProviderDTO{}, err
	}

	return serviceProviderDto(provider)
}

func (h *handler) deleteServiceProvider(c *gin.Context) error {
	return h.service.DeleteServiceProvider(c.Request.Context(), c.Param("id"))
}

func serviceProviderDto(provider ServiceProvider) (ScimServiceProviderDTO, error) {
	var output ScimServiceProviderDTO
	err := dto.MapStruct(provider, &output)
	if err != nil {
		return ScimServiceProviderDTO{}, err
	}
	output.HasToken = provider.Token != ""
	return output, nil
}
