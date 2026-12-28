package scimsync

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	datatype "github.com/pocket-id/pocket-id/backend/internal/model/types"
)

// ScimServiceProviderDTO leaves out the token because it lets whoever holds it manage the users of the downstream app
type ScimServiceProviderDTO struct {
	ID             string             `json:"id"`
	Endpoint       string             `json:"endpoint"`
	HasToken       bool               `json:"hasToken"`
	SkipCertVerify bool               `json:"skipCertVerify"`
	SkipGroups     bool               `json:"skipGroups"`
	Disabled       bool               `json:"disabled"`
	LastSyncedAt   *datatype.DateTime `json:"lastSyncedAt"`
	CreatedAt      datatype.DateTime  `json:"createdAt"`
}

type ScimServiceProviderCreateDTO struct {
	Endpoint string `json:"endpoint" binding:"required,url"`
	// Token is a pointer so an update can keep the stored token when it's omitted and remove it when it's empty
	Token          *string `json:"token"`
	ClientID       string  `json:"clientId" binding:"required"`
	SkipCertVerify bool    `json:"skipCertVerify"`
	SkipGroups     bool    `json:"skipGroups"`
	Disabled       bool    `json:"disabled"`
}

type ScimUser struct {
	ScimResourceData
	UserName string     `json:"userName"`
	Name     *ScimName  `json:"name,omitempty"`
	Display  string     `json:"displayName,omitempty"`
	Active   bool       `json:"active"`
	Emails   scimEmails `json:"emails,omitempty"`
}

type scimEmails []ScimEmail

// UnmarshalJSON keeps the first maxScimEmails emails, so one user with more of them doesn't stop the sync for everyone
func (e *scimEmails) UnmarshalJSON(data []byte) (err error) {
	*e, err = decodeScimList[ScimEmail](data, maxScimEmails)
	if errors.Is(err, errScimListTooLong) {
		return nil
	}
	return err
}

type ScimName struct {
	GivenName  string `json:"givenName,omitempty"`
	FamilyName string `json:"familyName,omitempty"`
}

type ScimEmail struct {
	Value   string `json:"value"`
	Type    string `json:"type,omitempty"`
	Primary bool   `json:"primary,omitempty"`
}

type ScimGroup struct {
	ScimResourceData
	Display string `json:"displayName"`
	// Members has no omitempty, because an emptied group must be sent as an empty list for the provider to remove its last member
	Members scimMembers `json:"members"`
}

type scimMembers []ScimGroupMember

// UnmarshalJSON refuses a list with more members than its JSON has room for if each has a value
func (m *scimMembers) UnmarshalJSON(data []byte) (err error) {
	*m, err = decodeScimList[ScimGroupMember](data, 1+len(data)/len(`{"value":""}`))
	return err
}

type ScimGroupMember struct {
	Value string `json:"value"`
}

type ScimListResponse[T any] struct {
	Resources    scimPage[T] `json:"Resources"`
	TotalResults int         `json:"totalResults"`
	StartIndex   int         `json:"startIndex"`
	ItemsPerPage int         `json:"itemsPerPage"`
}

type scimPage[T any] []T

func (p *scimPage[T]) UnmarshalJSON(data []byte) (err error) {
	*p, err = decodeScimList[T](data, scimPageSize)
	return err
}

var errScimListTooLong = errors.New("list is too long")

// decodeScimList returns the first limit items and errScimListTooLong for a longer list, because millions of empty items take far more memory than their JSON
func decodeScimList[T any](data []byte, limit int) ([]T, error) {
	decoder := json.NewDecoder(bytes.NewReader(data))
	start, err := decoder.Token()
	if err != nil || start == nil {
		return nil, err
	}
	if start != json.Delim('[') {
		return nil, fmt.Errorf("expected a list instead of %v", start)
	}

	items := []T{}
	for decoder.More() {
		if len(items) == limit {
			return items, fmt.Errorf("%w: more than %d items", errScimListTooLong, limit)
		}
		var item T
		err = decoder.Decode(&item)
		if err != nil {
			return nil, err
		}
		items = append(items, item)
	}
	return items, nil
}

type ScimResourceData struct {
	ID         string            `json:"id,omitempty"`
	ExternalID string            `json:"externalId,omitempty"`
	Schemas    scimSchemas       `json:"schemas"`
	Meta       *ScimResourceMeta `json:"meta,omitempty"`
}

type scimSchemas []string

// UnmarshalJSON skips the schemas of the provider's resources, which nothing reads
func (*scimSchemas) UnmarshalJSON([]byte) error {
	return nil
}

type ScimResourceMeta struct {
	Location     string    `json:"location,omitempty"`
	ResourceType string    `json:"resourceType,omitempty"`
	Created      time.Time `json:"created"`
	LastModified time.Time `json:"lastModified"`
	Version      string    `json:"version,omitempty"`
}

func (r ScimResourceData) GetID() string {
	return r.ID
}

func (r ScimResourceData) GetExternalID() string {
	return r.ExternalID
}

type ScimResource interface {
	GetID() string
	GetExternalID() string
}
