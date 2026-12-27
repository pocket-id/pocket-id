package dto

import (
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/go-playground/validator/v10"
	"github.com/stretchr/testify/require"
)

func TestMergePatchAppliesToCurrentState(t *testing.T) {
	type mapping struct {
		Claim   string `json:"claim"`
		IDToken bool   `json:"idToken"`
	}
	type credentials struct {
		Issuer   string `json:"issuer"`
		Audience string `json:"audience"`
	}
	type input struct {
		Name        string      `json:"name" binding:"required"`
		Description string      `json:"description"`
		Email       *string     `json:"email"`
		Mappings    []mapping   `json:"mappings"`
		Credentials credentials `json:"credentials"`
	}
	email := "current@example.com"
	current := input{
		Name:        "current",
		Description: "current",
		Email:       &email,
		Mappings:    []mapping{{Claim: "a", IDToken: true}},
		Credentials: credentials{Issuer: "current", Audience: "current"},
	}

	for _, test := range []struct {
		name  string
		patch string
		want  input
	}{
		{
			name:  "missing members keep their value",
			patch: `{"name":"changed"}`,
			want:  input{Name: "changed", Description: "current", Email: &email, Mappings: current.Mappings, Credentials: current.Credentials},
		},
		{
			name:  "null clears pointer and plain fields",
			patch: `{"email":null,"description":null}`,
			want:  input{Name: "current", Mappings: current.Mappings, Credentials: current.Credentials},
		},
		{
			name:  "nested objects merge",
			patch: `{"credentials":{"issuer":"changed"}}`,
			want:  input{Name: "current", Description: "current", Email: &email, Mappings: current.Mappings, Credentials: credentials{Issuer: "changed", Audience: "current"}},
		},
		{
			name:  "arrays replace their elements without keeping old fields",
			patch: `{"mappings":[{"claim":"b"}]}`,
			want:  input{Name: "current", Description: "current", Email: &email, Mappings: []mapping{{Claim: "b"}}, Credentials: current.Credentials},
		},
		{
			name:  "members match regardless of case",
			patch: `{"Name":"changed","Email":null,"Credentials":{"Issuer":"changed"}}`,
			want:  input{Name: "changed", Description: "current", Mappings: current.Mappings, Credentials: credentials{Issuer: "changed", Audience: "current"}},
		},
	} {
		t.Run(test.name, func(t *testing.T) {
			var patch any
			require.NoError(t, DecodeJSON(strings.NewReader(test.patch), &patch))

			got, err := MergePatch[input](patch)(current)

			require.NoError(t, err)
			require.Equal(t, test.want, got)
		})
	}
}

// Two members left in the merged object for one field would let the order of the encoded names decide which value wins
func TestMergePatchMatchesTheMembersEncodingJSONMatches(t *testing.T) {
	type input struct {
		FirstName string `json:"firstName"`
	}
	current := input{FirstName: "Tim"}

	merged, err := MergePatch[input](map[string]any{"fir\u017ftName": "Craig"})(current)
	require.NoError(t, err)
	require.Equal(t, "Craig", merged.FirstName)

	// The dotted capital I is no variant of any other letter
	merged, err = MergePatch[input](map[string]any{"f\u0130rstName": nil})(current)
	require.NoError(t, err)
	require.Equal(t, "Tim", merged.FirstName)
}

// Saving a user previews the patch to limit username changes and evaluates it again under the lock, so both must agree
func TestMergePatchIsDeterministicForTwoSpellings(t *testing.T) {
	type input struct {
		Username string `json:"username"`
	}

	for range 100 {
		merged, err := MergePatch[input](map[string]any{"username": "own", "Username": "candidate"})(input{Username: "own"})
		require.NoError(t, err)
		require.Equal(t, "own", merged.Username)
	}
}

func TestMergePatchValidatesMergedResult(t *testing.T) {
	var patch any
	require.NoError(t, DecodeJSON(strings.NewReader(`{"name":null}`), &patch))

	_, err := MergePatch[struct {
		Name string `json:"name" binding:"required"`
	}](patch)(struct{ Name string }{Name: "current"})

	var validationErrors validator.ValidationErrors
	require.ErrorAs(t, err, &validationErrors)
}

// A value that broke a rule when it was stored must not keep the other fields of the resource from being changed
func TestMergePatchRefusesOnlyNewViolations(t *testing.T) {
	valid := UserCreateDto{Username: "user"}
	overLimit := UserCreateDto{Username: "user", LastName: strings.Repeat("a", 100)}

	for _, test := range []struct {
		name    string
		stored  UserCreateDto
		patch   string
		refused bool
	}{
		{name: "another field changes over a stored violation", stored: overLimit, patch: `{"disabled":true}`},
		{name: "a new violation is refused", stored: overLimit, patch: `{"firstName":"` + strings.Repeat("a", 51) + `"}`, refused: true},
		{name: "a stored violation that changes is refused", stored: overLimit, patch: `{"lastName":"` + strings.Repeat("b", 100) + `"}`, refused: true},
		{name: "a value that outgrows its limit when normalized is refused", stored: valid, patch: `{"firstName":"` + strings.Repeat("\u0958", 50) + `"}`, refused: true},
	} {
		t.Run(test.name, func(t *testing.T) {
			var patch any
			require.NoError(t, DecodeJSON(strings.NewReader(test.patch), &patch))

			_, err := MergePatch[UserCreateDto](patch)(test.stored)
			if test.refused {
				var validationErrors validator.ValidationErrors
				require.ErrorAs(t, err, &validationErrors)
			} else {
				require.NoError(t, err)
			}
		})
	}
}

// Clients from before duplicate callback URLs were refused must stay editable, and removing the duplicates must work
func TestMergePatchRefusesNewDuplicateCallbackURLs(t *testing.T) {
	const url = "https://app.example.com/callback"
	unique := ClientUpdateDto{Name: "client", CallbackURLs: []string{url}}
	duplicated := ClientUpdateDto{Name: "client", CallbackURLs: []string{url, url}}

	_, err := MergePatch[ClientUpdateDto](map[string]any{"callbackURLs": []any{url, url}})(unique)
	var validationErrors validator.ValidationErrors
	require.ErrorAs(t, err, &validationErrors)
	require.Equal(t, "callbackURLs", validationErrors[0].Field())

	_, err = MergePatch[ClientUpdateDto](map[string]any{"name": "renamed"})(duplicated)
	require.NoError(t, err)

	_, err = MergePatch[ClientUpdateDto](map[string]any{"callbackURLs": []any{url}})(duplicated)
	require.NoError(t, err)
}

// Some rules read more than one field, so a patch is refused for a field it leaves alone when it makes that field's value invalid
func TestMergePatchValidatesFieldsThePatchLeavesAlone(t *testing.T) {
	var patch any
	require.NoError(t, DecodeJSON(strings.NewReader(`{"isPublic":true}`), &patch))

	_, err := MergePatch[ClientUpdateDto](patch)(ClientUpdateDto{Name: "client", BackchannelLogoutURL: "http://client.example/logout"})

	var validationErrors validator.ValidationErrors
	require.ErrorAs(t, err, &validationErrors)
	require.Equal(t, "backchannelLogoutURL", validationErrors[0].Field())
}

func TestMergePatchIsLinearInTheNumberOfMembers(t *testing.T) {
	patch := make(map[string]any, 100_000)
	for i := range 100_000 {
		patch[strconv.Itoa(i)] = 0
	}

	start := time.Now()
	_, err := MergePatch[struct{}](patch)(struct{}{})
	require.NoError(t, err)
	require.Less(t, time.Since(start), 10*time.Second, "a quadratic merge takes minutes")
}
