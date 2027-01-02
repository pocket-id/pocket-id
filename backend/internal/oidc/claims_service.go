package oidc

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"slices"
	"strings"

	"github.com/pocket-id/fosite/v2"
	fositejwt "github.com/pocket-id/fosite/v2/token/jwt"
	"github.com/pocket-id/pocket-id/backend/internal/appconfig"
	"github.com/pocket-id/pocket-id/backend/internal/apperror"
	"github.com/pocket-id/pocket-id/backend/internal/claimmappingpolicy"
	"github.com/pocket-id/pocket-id/backend/internal/common"
	"github.com/pocket-id/pocket-id/backend/internal/emailverification"
	"github.com/pocket-id/pocket-id/backend/internal/model"
	"gorm.io/gorm"
)

type TokenType string

const (
	IDTokenType     TokenType = "id-token"
	AccessTokenType TokenType = "access-token"
	UserInfoType    TokenType = "user-info"
)

const emailVerificationRequiredHint = "You must verify your email address before you can access this service."

type ClaimsService struct {
	db           *gorm.DB
	customClaims CustomClaimSource
	baseURL      string
	signer       TokenSigner
	appConfig    appconfig.AppConfigResolver
}

func newClaimsService(db *gorm.DB, customClaims CustomClaimSource, baseURL string, signer TokenSigner, appConfig appconfig.AppConfigResolver) *ClaimsService {
	return &ClaimsService{
		db:           db,
		customClaims: customClaims,
		baseURL:      baseURL,
		signer:       signer,
		appConfig:    appConfig,
	}
}

// isEmailVerificationPending reports whether the user still has to verify their email before tokens can be issued for them
func (s *ClaimsService) isEmailVerificationPending(ctx context.Context, user *model.User) (bool, error) {
	if !emailverification.CanBePending(user) {
		return false, nil
	}

	cfg, err := s.appConfig.GetConfig(ctx)
	if err != nil {
		return false, err
	}

	return emailverification.IsPending(cfg, user), nil
}

// errClaimsUserNotFound is returned when the user whose claims are requested no longer exists
// Callers map it to the error their endpoint expects, e.g. invalid_grant on the token endpoint
var errClaimsUserNotFound = errors.New("user not found")

// userClaimsSource holds everything needed to build the claims of a user for a client
// It is loaded once per request so every token built from it sees the same data and no query is repeated
// The client comes with its allowed groups and stays empty when a policy is previewed without one
type userClaimsSource struct {
	user         model.User
	client       model.Client
	policy       claimmappingpolicy.ClaimMappingPolicy
	customClaims map[string]any
}

// loadUserClaimsSource reads the user with its groups, the claim mapping policy of the client and, when the policy needs them, the custom claims of the user
func (s *ClaimsService) loadUserClaimsSource(ctx context.Context, userID string, client model.Client) (*userClaimsSource, error) {
	src, err := s.loadClaimsSource(ctx, userID, func(ctx context.Context) (*claimmappingpolicy.ClaimMappingPolicy, error) {
		return claimmappingpolicy.ClientPolicy(ctx, dbFromContext(ctx, s.db), client.ID)
	})
	if err != nil {
		return nil, err
	}
	src.client = client
	return src, nil
}

// loadClaimsSource is loadUserClaimsSource with the policy coming from loadPolicy, which runs inside the same transaction
func (s *ClaimsService) loadClaimsSource(ctx context.Context, userID string, loadPolicy func(ctx context.Context) (*claimmappingpolicy.ClaimMappingPolicy, error)) (*userClaimsSource, error) {
	// The transaction only reads, so that on SQLite it doesn't wait for the write lock
	var src userClaimsSource
	var customClaims []model.CustomClaim
	var snapshot model.LDAPClaimAttributes
	err := withTx(ctx, s.db, func(ctx context.Context) error {
		db := dbFromContext(ctx, s.db)

		// Load the user with its groups, which back the groups claim, the group restriction and the group custom claims
		err := db.
			Preload("UserGroups").
			First(&src.user, "id = ?", userID).
			Error
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return errClaimsUserNotFound
		} else if err != nil {
			return err
		}

		policy, err := loadPolicy(ctx)
		if err != nil {
			return fmt.Errorf("failed to load claim mapping policy: %w", err)
		}
		src.policy = *policy

		// Custom claims cost an extra query, so they are only read when the policy can release one
		// A service wired without a custom claim source simply has none
		if s.customClaims == nil || !policyHasCustomClaimMapping(src.policy) {
			return nil
		}

		customClaims, err = s.customClaims.GetCustomClaimsForUserWithUserGroups(ctx, src.user.ID, db)
		if err != nil {
			return err
		}

		// Read the snapshot alongside the user's claims, including templates escaped in JSON strings
		if src.user.LdapID != nil && slices.ContainsFunc(customClaims, mayReferenceLDAP) {
			return db.Where("user_id = ?", src.user.ID).Find(&snapshot).Error
		}
		return nil
	}, &sql.TxOptions{ReadOnly: true})
	if err != nil {
		return nil, err
	}

	// Consult the config actor outside the transaction so a removed attribute stops being released before the next sync
	attributes, err := s.allowedLDAPAttributes(ctx, snapshot.Attributes)
	if err != nil {
		return nil, err
	}
	if len(customClaims) > 0 {
		src.customClaims = mergeCustomClaims(customClaims, attributes)
	}
	return &src, nil
}

// mergeCustomClaims parses the custom claim values and combines the ones that share a key, which happens when several groups set the same claim
// A single distinct value stays as it is, while several values or any array value become one array without duplicates
func mergeCustomClaims(customClaims []model.CustomClaim, attributes model.LDAPAttributes) map[string]any {
	values := make(map[string][]any, len(customClaims))
	for _, claim := range customClaims {
		// Parse first so directory text cannot change the JSON structure or type of a claim
		value := parseCustomClaimValue(claim.Value)
		if mayReferenceLDAP(claim) {
			remaining := maxLDAPClaimBytes
			resolved, ok := resolveLDAPClaim(value, attributes, &remaining)
			if !ok {
				continue
			}
			value = resolved
		}
		values[claim.Key] = append(values[claim.Key], value)
	}

	merged := make(map[string]any, len(values))
	for key, claimValues := range values {
		if len(claimValues) == 1 {
			merged[key] = claimValues[0]
			continue
		}

		// Flatten all values into one list, finding duplicates by their JSON encoding because comparing every pair of items takes quadratic time
		list := []any{}
		hasList := false
		seen := map[string]struct{}{}
		for _, value := range claimValues {
			items, isList := value.([]any)
			if isList {
				hasList = true
			} else {
				items = []any{value}
			}
			for _, item := range items {
				// The items were parsed from JSON or are plain strings, so encoding them can't fail
				encoded, _ := json.Marshal(item) //nolint:errchkjson
				if _, ok := seen[string(encoded)]; !ok {
					seen[string(encoded)] = struct{}{}
					list = append(list, item)
				}
			}
		}

		// Groups that agree on a scalar value keep it a scalar
		if len(list) == 1 && !hasList {
			merged[key] = list[0]
		} else {
			merged[key] = list
		}
	}
	return merged
}

func policyHasCustomClaimMapping(policy claimmappingpolicy.ClaimMappingPolicy) bool {
	return slices.ContainsFunc(policy.ClaimMappings, func(mapping claimmappingpolicy.ClaimMapping) bool {
		return mapping.SourceType == claimmappingpolicy.MappingSourceCustomClaim
	})
}

// loadGrantClaimsSource loads the claims source of the user behind a grant or token and re-checks that the user is still allowed to use the client
// Grants without a resource owner (client_credentials) have no user to validate and get a nil source
// They carry an empty subject while the token is requested and the client's own subject once it is issued
func (s *ClaimsService) loadGrantClaimsSource(ctx context.Context, userID string, client Client) (*userClaimsSource, error) {
	if userID == "" || userID == ClientSubject(client.GetID()) {
		return nil, nil
	}

	src, err := s.loadUserClaimsSource(ctx, userID, client.Client)
	if errors.Is(err, errClaimsUserNotFound) {
		return nil, fosite.ErrInvalidGrant.WithHint("The user account no longer exists.")
	} else if err != nil {
		return nil, err
	}

	if src.user.Disabled {
		return nil, fosite.ErrInvalidGrant.WithHint("The user account is disabled.")
	}

	// The authorization middleware already stops these users at the authorize step, but grants issued before the email became unverified, such as refresh tokens, are only checked here
	pending, err := s.isEmailVerificationPending(ctx, &src.user)
	if err != nil {
		return nil, err
	}
	if pending {
		return nil, fosite.ErrInvalidGrant.WithHint(emailVerificationRequiredHint)
	}

	if !IsUserGroupAllowedToAuthorize(src.user, client.Client) {
		return nil, fosite.ErrAccessDenied.WithHint("You are not allowed to access this service.")
	}

	return src, nil
}

// requireAuthorization rejects a grant of a client the user no longer authorizes
// Revoking the authorization revokes its grants as well, but misses a code or refresh token that is stored at the same moment
func (s *ClaimsService) requireAuthorization(ctx context.Context, userID, clientID string) error {
	err := s.db.WithContext(ctx).Select("user_id").First(&model.UserAuthorizedClient{}, "user_id = ? AND client_id = ?", userID, clientID).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return fosite.ErrInvalidGrant.WithHint("The user no longer authorizes this client.")
	}
	return err
}

// ClaimMappingsPreview holds the claims that a list of claim mappings releases into each token type
type ClaimMappingsPreview struct {
	IDToken     map[string]any `json:"idToken"`
	AccessToken map[string]any `json:"accessToken"`
	UserInfo    map[string]any `json:"userInfo"`
}

// PreviewClaimMappings builds the claims that mappings release for a user and set of scopes, so a policy can be checked before it is saved
// Only the mapped claims are returned: the ones Pocket ID sets itself depend on the client and the session
func (s *ClaimsService) PreviewClaimMappings(ctx context.Context, userID string, scopes []string, mappings claimmappingpolicy.ClaimMappings) (*ClaimMappingsPreview, error) {
	src, err := s.loadClaimsSource(ctx, userID, func(context.Context) (*claimmappingpolicy.ClaimMappingPolicy, error) {
		return &claimmappingpolicy.ClaimMappingPolicy{ClaimMappings: mappings}, nil
	})
	if errors.Is(err, errClaimsUserNotFound) {
		return nil, apperror.NotFound("User")
	} else if err != nil {
		return nil, err
	}

	preview := &ClaimMappingsPreview{
		AccessToken: s.buildClaims(src, scopes, AccessTokenType),
	}

	// Without openid a real authorization issues no ID token and /userinfo rejects the access token, so the preview leaves both out
	if slices.Contains(scopes, "openid") {
		preview.IDToken = s.buildClaims(src, scopes, IDTokenType)
		preview.UserInfo = s.buildClaims(src, scopes, UserInfoType)
	}

	return preview, nil
}

// applyTokenClaims applies the claims of a user to both the ID token and the access token of the session based on the granted scopes
func (s *ClaimsService) applyTokenClaims(session *Session, client Client, scopes fosite.Arguments, src *userClaimsSource) error {
	// The algorithm on the ID token header picks the key fosite signs with, and the digest of at_hash and c_hash (e.g. RS384 -> SHA-384, ES512 -> SHA-512)
	// A client without its own algorithm gets the default key's, which also keeps the digest right when that key is not a 256-bit algorithm
	// The signer is always wired in production: it is only nil in unit tests that do not assert hash correctness
	if client.TokenSigningAlg != "" {
		session.IDTokenHeaders().Add("alg", client.TokenSigningAlg)
	} else if s.signer != nil {
		alg, err := s.signer.GetKeyAlg()
		if err != nil {
			return err
		}
		session.IDTokenHeaders().Add("alg", alg.String())
	}

	// Both tokens are built from the same source, so they always agree on the user data
	applyUserClaimsToIDToken(
		session, src.user.ID,
		s.buildClaims(src, scopes, IDTokenType),
	)
	applyUserClaimsToAccessToken(
		session,
		s.buildClaims(src, scopes, AccessTokenType),
	)

	return nil
}

func applyUserClaimsToIDToken(session *Session, userID string, claims map[string]any) {
	idTokenClaims := session.IDTokenClaims()
	idTokenClaims.Subject = userID
	idTokenClaims.Extra = claims
	idTokenClaims.Extra[common.TokenTypeClaim] = string(IDTokenType)
	if session.SessionID != "" {
		idTokenClaims.Extra[common.SessionIDClaim] = session.SessionID
	}
}

func applyUserClaimsToAccessToken(session *Session, claims map[string]any) {
	jwtClaims := session.GetJWTClaims().(*fositejwt.JWTClaims)
	jwtClaims.Extra = claims
	if session.SessionID != "" {
		jwtClaims.Extra[common.SessionIDClaim] = session.SessionID
	}
}

// buildClaims applies the mappings of the policy that target the token type and match the scopes
// It works on already loaded data, so it never touches the database and cannot fail
func (s *ClaimsService) buildClaims(src *userClaimsSource, scopes []string, tokenType TokenType) map[string]any {
	claims := make(map[string]any, len(src.policy.ClaimMappings))
	for _, mapping := range src.policy.ClaimMappings {
		if ((mapping.IDToken && tokenType == IDTokenType) ||
			(mapping.AccessToken && tokenType == AccessTokenType) ||
			(mapping.UserInfo && tokenType == UserInfoType)) &&
			isScopeMatching(scopes, mapping.Scope) {
			s.applyUserClaims(claims, src, mapping)
		}
	}

	// The subject is not mappable: tokens get it from the session, while userinfo must always return it per OIDC Core 5.3.2
	if tokenType == UserInfoType {
		claims["sub"] = src.user.ID
	}

	return claims
}

// parseCustomClaimValue decodes a custom claim value that is a JSON document and returns any other value as a plain string
// Integers are kept as int64 because float64 drops digits past 2^53 and is written in exponent form in signed tokens
func parseCustomClaimValue(value string) any {
	decoder := json.NewDecoder(strings.NewReader(value))
	decoder.UseNumber()

	var parsed any
	if err := decoder.Decode(&parsed); err != nil || decoder.Decode(new(any)) != io.EOF {
		return value
	}

	normalized, err := normalizeJSONNumbers(parsed)
	if err != nil {
		return value
	}
	return normalized
}

// normalizeJSONNumbers replaces every json.Number with an int64 when it is an integer and with a float64 otherwise
func normalizeJSONNumbers(value any) (any, error) {
	switch v := value.(type) {
	case json.Number:
		if i, err := v.Int64(); err == nil {
			return i, nil
		}
		return v.Float64()
	case map[string]any:
		for key, item := range v {
			normalized, err := normalizeJSONNumbers(item)
			if err != nil {
				return nil, err
			}
			v[key] = normalized
		}
	case []any:
		for i, item := range v {
			normalized, err := normalizeJSONNumbers(item)
			if err != nil {
				return nil, err
			}
			v[i] = normalized
		}
	}
	return value, nil
}

func isScopeMatching(requestedScopes []string, claimScopes []string) bool {
	for _, claimScope := range claimScopes {
		if slices.Contains(requestedScopes, claimScope) {
			return true
		}
	}
	return false
}

func (s *ClaimsService) applyUserClaims(claims map[string]any, src *userClaimsSource, mapping claimmappingpolicy.ClaimMapping) {
	user := src.user
	switch mapping.SourceType {
	case claimmappingpolicy.MappingSourceUserField:
		// Map from user field
		switch claimmappingpolicy.UserField(mapping.SourceValue) {
		case claimmappingpolicy.UserFieldID:
			claims[mapping.ClaimName] = user.ID
		case claimmappingpolicy.UserFieldEmail:
			if user.Email != nil && *user.Email != "" {
				claims[mapping.ClaimName] = *user.Email
			}
		case claimmappingpolicy.UserFieldEmailVerified:
			// Emitting email_verified without an email (OIDC Core §5.1) is malformed and can mislead relying parties that key trust decisions on it
			if user.Email != nil && *user.Email != "" {
				claims[mapping.ClaimName] = user.EmailVerified
			}
		case claimmappingpolicy.UserFieldFirstName:
			claims[mapping.ClaimName] = user.FirstName
		case claimmappingpolicy.UserFieldLastName:
			claims[mapping.ClaimName] = user.LastName
		case claimmappingpolicy.UserFieldFullName:
			claims[mapping.ClaimName] = user.FullName()
		case claimmappingpolicy.UserFieldDisplayName:
			claims[mapping.ClaimName] = user.DisplayName
		case claimmappingpolicy.UserFieldUsername:
			claims[mapping.ClaimName] = user.Username
		case claimmappingpolicy.UserFieldLocale:
			if user.Locale != nil {
				claims[mapping.ClaimName] = user.Locale
			}
		case claimmappingpolicy.UserFieldPicture:
			claims[mapping.ClaimName] = s.baseURL + "/api/users/" + user.ID + "/profile-picture.png"
		case claimmappingpolicy.UserFieldGroups:
			userGroups := make([]string, len(user.UserGroups))
			for i, group := range user.UserGroups {
				userGroups[i] = group.Name
			}
			claims[mapping.ClaimName] = userGroups
		case claimmappingpolicy.UserFieldClientGroups:
			// The allowed groups only count while the client is limited to them, so a client open to all users gets an empty list and never learns the user's memberships through this field
			clientGroups := []string{}
			if src.client.IsGroupRestricted {
				for _, group := range user.UserGroups {
					allowed := slices.ContainsFunc(src.client.AllowedUserGroups, func(allowedGroup model.UserGroup) bool {
						return allowedGroup.ID == group.ID
					})
					if allowed {
						clientGroups = append(clientGroups, group.Name)
					}
				}
			}
			claims[mapping.ClaimName] = clientGroups
		}

	case claimmappingpolicy.MappingSourceCustomClaim:
		// Map from custom claim
		if mapping.SourceValue != "*" {
			if value, ok := src.customClaims[mapping.SourceValue]; ok {
				claims[mapping.ClaimName] = value
			}
			break
		}
		for key, value := range src.customClaims {
			claimName := mapping.ClaimName
			if mapping.ClaimName == "*" {
				// A custom claim that passes through under its own name must not stand in for a claim the policy sets itself, whatever the order of the mappings
				// Names are compared without case, because a relying party that reads claims that way would take either one
				mapped := slices.ContainsFunc(src.policy.ClaimMappings, func(m claimmappingpolicy.ClaimMapping) bool {
					return strings.EqualFold(m.ClaimName, key)
				})
				if mapped {
					continue
				}
				claimName = key
			}
			claims[claimName] = value
		}

	case claimmappingpolicy.MappingSourceStatic:
		claims[mapping.ClaimName] = parseCustomClaimValue(mapping.SourceValue)
	}
}
