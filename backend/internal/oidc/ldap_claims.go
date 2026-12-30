package oidc

import (
	"context"
	"strings"

	"github.com/pocket-id/pocket-id/backend/internal/model"
)

const ldapPrefix = "{{ldap."

// Bound expansion across all templated strings in a single source claim
const maxLDAPClaimBytes = 16 * 1024

func mayReferenceLDAP(claim model.CustomClaim) bool {
	return strings.Contains(claim.Value, ldapPrefix) || strings.Contains(claim.Value, `\u`)
}

// Only values still selected by the administrator may be released from the last successful sync
func (s *ClaimsService) allowedLDAPAttributes(ctx context.Context, stored model.LDAPAttributes) (model.LDAPAttributes, error) {
	if len(stored) == 0 {
		return nil, nil
	}
	cfg, err := s.appConfig.GetConfig(ctx)
	if err != nil {
		return nil, err
	}
	if !cfg.LdapEnabled.IsTrue() {
		return nil, nil
	}

	names, err := model.ParseLDAPClaimAttributes(cfg.LdapClaimAttributes.String())
	if err != nil {
		return nil, err
	}
	allowed := make(model.LDAPAttributes, len(names))
	for _, name := range names {
		key := strings.ToLower(name)
		if value := stored[key]; model.ValidLDAPClaimValue(value) {
			allowed[key] = value
		}
	}
	return allowed, nil
}

// resolveLDAPClaim walks freshly decoded JSON values without templating keys or partial claims
func resolveLDAPClaim(value any, attributes model.LDAPAttributes, remaining *int) (any, bool) {
	switch v := value.(type) {
	case map[string]any:
		for key, item := range v {
			resolved, ok := resolveLDAPClaim(item, attributes, remaining)
			if !ok {
				return nil, false
			}
			v[key] = resolved
		}
	case []any:
		for i, item := range v {
			resolved, ok := resolveLDAPClaim(item, attributes, remaining)
			if !ok {
				return nil, false
			}
			v[i] = resolved
		}
	case string:
		before, rest, found := strings.Cut(v, ldapPrefix)
		if !found {
			return v, true
		}

		// Scan only the template so an attribute cannot introduce another reference
		var result strings.Builder
		for found {
			name, after, closed := strings.Cut(rest, "}}")
			if !closed {
				return nil, false
			}
			key, valid := model.LDAPClaimAttributeKey(name)
			replacement, ok := attributes[key]
			if !valid || !ok || len(before)+len(replacement) > *remaining {
				return nil, false
			}
			*remaining -= len(before) + len(replacement)
			result.WriteString(before)
			result.WriteString(replacement)
			before, rest, found = strings.Cut(after, ldapPrefix)
		}
		if len(before) > *remaining {
			return nil, false
		}
		*remaining -= len(before)
		result.WriteString(before)
		return result.String(), true
	}
	return value, true
}
