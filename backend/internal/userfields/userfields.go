// Package userfields defines the admin-configured fields of a user profile.
package userfields

import (
	"encoding/json"
	"errors"
	"fmt"
	"regexp"
	"slices"
	"strings"
	"unicode/utf8"

	"github.com/pocket-id/pocket-id/backend/internal/common"
)

type Access string

const (
	AccessHidden   Access = "hidden"
	AccessReadonly Access = "readonly"
	AccessEditable Access = "editable"
)

type Type string

const (
	TypeText      Type = "text"
	TypeMultiline Type = "multiline"
	TypeBoolean   Type = "boolean"
	TypeSelect    Type = "select"
)

type Field struct {
	Key        string   `json:"key"`
	Label      string   `json:"label,omitempty"`
	Type       Type     `json:"type,omitempty"`
	Required   bool     `json:"required,omitempty"`
	UserAccess Access   `json:"userAccess,omitempty"`
	Options    []string `json:"options,omitempty"`
	Pattern    string   `json:"pattern,omitempty"`
	MaxLength  int      `json:"maxLength,omitempty"`
}

type Fields []Field

var BuiltinKeys = []string{"first_name", "last_name", "display_name", "email"}

func isBuiltin(key string) bool {
	return slices.Contains(BuiltinKeys, key)
}

// Parse reads the USER_FIELDS JSON and fills defaults: built-ins are editable, custom fields are hidden text
func Parse(raw string) (Fields, error) {
	if raw == "" {
		return Fields{}, nil
	}
	var fields Fields
	decoder := json.NewDecoder(strings.NewReader(raw))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(&fields); err != nil {
		return nil, fmt.Errorf("invalid user fields: %w", err)
	}
	for i := range fields {
		f := &fields[i]
		if f.UserAccess == "" {
			f.UserAccess = AccessHidden
			if isBuiltin(f.Key) {
				f.UserAccess = AccessEditable
			}
		}
		if f.Type == "" && !isBuiltin(f.Key) {
			f.Type = TypeText
		}
	}
	return fields, nil
}

// Validate checks the structure and the rules across fields, errors name the offending key
func (f Fields) Validate(requireUserEmail bool) error {
	seen := map[string]bool{}
	for _, field := range f {
		if seen[field.Key] {
			return fmt.Errorf("user field %q is defined more than once", field.Key)
		}
		seen[field.Key] = true

		if !slices.Contains([]Access{AccessHidden, AccessReadonly, AccessEditable}, field.UserAccess) {
			return fmt.Errorf("user field %q has unknown userAccess %q", field.Key, field.UserAccess)
		}

		var err error
		if isBuiltin(field.Key) {
			err = field.validateBuiltin(requireUserEmail)
		} else {
			err = field.validateCustom()
		}
		if err != nil {
			return fmt.Errorf("user field %q: %w", field.Key, err)
		}
	}
	// Signup fills the display name from the first and last name only
	if f.Builtin("display_name").Required && !f.Builtin("first_name").Required && !f.Builtin("last_name").Required {
		return errors.New(`user field "display_name" can only be required while first_name or last_name is required`)
	}
	return nil
}

func (f Field) validateBuiltin(requireUserEmail bool) error {
	if f.Label != "" || f.Type != "" || f.Options != nil || f.Pattern != "" || f.MaxLength != 0 {
		return errors.New("built-in fields only support required and userAccess")
	}
	if f.Key == "email" {
		if f.Required {
			return errors.New("email is required through REQUIRE_USER_EMAIL")
		}
		if requireUserEmail && f.UserAccess != AccessEditable {
			return errors.New("email must be editable while REQUIRE_USER_EMAIL is set")
		}
	}
	if f.Required && f.UserAccess != AccessEditable {
		return errors.New("a required field must be editable")
	}
	return nil
}

func (f Field) validateCustom() error {
	if f.Key == "" || common.IsReservedCustomClaim(f.Key) {
		return errors.New("key is empty or reserved")
	}
	if f.Label == "" {
		return errors.New("label is required")
	}
	if !slices.Contains([]Type{TypeText, TypeMultiline, TypeBoolean, TypeSelect}, f.Type) {
		return fmt.Errorf("unknown type %q", f.Type)
	}
	if f.Required && f.Type == TypeBoolean {
		return errors.New("a boolean field cannot be required")
	}
	if f.MaxLength < 0 {
		return errors.New("maxLength must not be negative")
	}
	if f.MaxLength != 0 && (f.Type == TypeBoolean || f.Type == TypeSelect) {
		return fmt.Errorf("maxLength is not allowed for %s", f.Type)
	}
	if f.Type == TypeSelect {
		if len(f.Options) == 0 {
			return errors.New("select needs options")
		}
		for i, option := range f.Options {
			if option == "" || slices.Contains(f.Options[:i], option) {
				return errors.New("options must be unique and not empty")
			}
		}
	} else if f.Options != nil {
		return errors.New("options are only allowed for select")
	}
	if f.Pattern != "" {
		if f.Type == TypeBoolean || f.Type == TypeSelect {
			return fmt.Errorf("pattern is not allowed for %s", f.Type)
		}
		if _, err := regexp.Compile(f.Pattern); err != nil {
			return fmt.Errorf("invalid pattern: %w", err)
		}
	}
	return nil
}

// Builtin returns the settings of a built-in field, a missing entry is editable and optional
func (f Fields) Builtin(key string) Field {
	field := Field{Key: key, UserAccess: AccessEditable}
	if i := slices.IndexFunc(f, func(x Field) bool { return x.Key == key }); i >= 0 {
		field = f[i]
	}
	if key == "email" {
		field.Required = false
	}
	return field
}

// Custom returns the custom fields in config order
func (f Fields) Custom() []Field {
	custom := []Field{}
	for _, field := range f {
		if !isBuiltin(field.Key) {
			custom = append(custom, field)
		}
	}
	return custom
}

// Lookup finds a custom field by key
func (f Fields) Lookup(key string) (Field, bool) {
	for _, field := range f.Custom() {
		if field.Key == key {
			return field, true
		}
	}
	return Field{}, false
}

// ValidateValue checks a value against the field, an empty value is always valid because required is enforced by the caller
func (f Field) ValidateValue(value string) error {
	if value == "" {
		return nil
	}
	if f.MaxLength > 0 && utf8.RuneCountInString(value) > f.MaxLength {
		return fmt.Errorf("%s is longer than %d characters", f.Key, f.MaxLength)
	}
	switch f.Type {
	case TypeBoolean:
		if value != "true" && value != "false" {
			return fmt.Errorf("%s must be true or false", f.Key)
		}
	case TypeSelect:
		if !slices.Contains(f.Options, value) {
			return fmt.Errorf("%s is not one of the allowed options", f.Key)
		}
	case TypeText, TypeMultiline:
		// Only the length and pattern apply
	}
	if f.Pattern != "" {
		matched, err := regexp.MatchString(f.Pattern, value)
		if err != nil || !matched {
			return fmt.Errorf("%s does not match the required format", f.Key)
		}
	}
	return nil
}

func (f Field) UserCanEdit(allowOwnAccountEdit bool) bool {
	return f.UserAccess == AccessEditable && allowOwnAccountEdit
}

func (f Field) UserCanSee() bool {
	return f.UserAccess == AccessReadonly || f.UserAccess == AccessEditable
}
