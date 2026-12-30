package model

import (
	"database/sql/driver"
	"encoding/json"
	"errors"
	"regexp"
	"strings"
	"unicode/utf8"

	"github.com/pocket-id/pocket-id/backend/internal/utils"
)

// LDAPClaimAttributes keeps the selected directory values out of general user queries
type LDAPClaimAttributes struct {
	UserID     string `gorm:"primaryKey"`
	Attributes LDAPAttributes
}

type LDAPAttributes map[string]string

func (a *LDAPAttributes) Scan(value any) error {
	return utils.UnmarshalJSONFromDatabase(a, value)
}

func (a LDAPAttributes) Value() (driver.Value, error) {
	return json.Marshal(a)
}

// Directory strings must be bounded and representable in both tokens and Postgres JSONB
func ValidLDAPClaimValue(value string) bool {
	if value == "" || len(value) > 4096 || !utf8.ValidString(value) {
		return false
	}
	for _, r := range value {
		if r < 32 && r != '\n' && r != '\r' && r != '\t' {
			return false
		}
	}
	return true
}

var ldapAttributeName = regexp.MustCompile(`^[A-Za-z][A-Za-z0-9-]*$`)

// LDAPClaimAttributeKey accepts only plain attribute names and rejects known secrets and binary photos
func LDAPClaimAttributeKey(name string) (string, bool) {
	if !ldapAttributeName.MatchString(name) {
		return "", false
	}
	key := strings.ToLower(name)
	compact := strings.ReplaceAll(key, "-", "")
	for _, part := range []string{
		"password", "passwd", "pwd", "credential", "secret", "privatekey", "keytab", "token",
		"ntlm", "nthash", "lmhash", "otpkey", "authkey", "apikey", "krbprincipalkey", "krb5key",
		"photo", "thumbnail",
	} {
		if strings.Contains(compact, part) {
			return "", false
		}
	}
	switch compact {
	case "krbextradata", "userpkcs12", "usercertificate", "sshpublickey", "jpeg", "avatar",
		"otp", "sambant", "sambalm", "oathseed", "totpseed", "pincode", "userpin":
		return "", false
	}
	return key, true
}

// ParseLDAPClaimAttributes validates the same allowlist at configuration, sync and claim release time
func ParseLDAPClaimAttributes(value string) ([]string, error) {
	if value == "" {
		return nil, nil
	}
	var names []string
	if err := json.Unmarshal([]byte(value), &names); err != nil || names == nil {
		return nil, errors.New("expected a JSON array of LDAP attribute names")
	}
	seen := make(map[string]bool, len(names))
	for _, name := range names {
		key, ok := LDAPClaimAttributeKey(name)
		if !ok || seen[key] {
			return nil, errors.New("invalid, sensitive or duplicate LDAP claim attribute")
		}
		seen[key] = true
	}
	return names, nil
}
