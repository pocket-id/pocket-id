package userfields

import (
	"encoding/json"
	"testing"

	"github.com/stretchr/testify/require"
)

const exampleJSON = `[
  { "key": "display_name", "userAccess": "hidden" },
  { "key": "first_name", "required": true },
  { "key": "department", "label": "Department", "type": "select", "options": ["IT", "Sales", "Support"], "userAccess": "readonly" },
  { "key": "ssh_public_key", "label": "SSH public key", "type": "multiline", "userAccess": "editable", "pattern": "^ssh-(ed25519|rsa) ", "maxLength": 1000 },
  { "key": "newsletter", "label": "Newsletter", "type": "boolean", "userAccess": "editable" }
]`

func TestParseDefaults(t *testing.T) {
	for _, raw := range []string{"", "[]"} {
		fields, err := Parse(raw)
		require.NoError(t, err)
		require.Empty(t, fields)
		require.Equal(t, AccessEditable, fields.Builtin("first_name").UserAccess)
	}

	fields, err := Parse(`[{"key":"dept","label":"D"}]`)
	require.NoError(t, err)
	require.Equal(t, TypeText, fields[0].Type)
	require.Equal(t, AccessHidden, fields[0].UserAccess)
}

func TestParseInvalidJSON(t *testing.T) {
	_, err := Parse("{")
	require.Error(t, err)
}

func TestParseRejectsUnknownKeys(t *testing.T) {
	_, err := Parse(`[{"key":"dept","label":"D","userAcess":"editable"}]`)
	require.Error(t, err)
}

func TestValidateRejects(t *testing.T) {
	tests := map[string]string{
		"duplicate key":         `[{"key":"a","label":"A"},{"key":"a","label":"B"}]`,
		"reserved key":          `[{"key":"email_verified","label":"E"}]`,
		"empty key":             `[{"key":"","label":"E"}]`,
		"missing label":         `[{"key":"dept"}]`,
		"unknown type":          `[{"key":"dept","label":"D","type":"date"}]`,
		"select no options":     `[{"key":"dept","label":"D","type":"select"}]`,
		"duplicate option":      `[{"key":"dept","label":"D","type":"select","options":["a","a"]}]`,
		"empty option":          `[{"key":"dept","label":"D","type":"select","options":["a",""]}]`,
		"options on text":       `[{"key":"dept","label":"D","options":["a"]}]`,
		"bad pattern":           `[{"key":"dept","label":"D","pattern":"("}]`,
		"pattern on boolean":    `[{"key":"dept","label":"D","type":"boolean","pattern":"x"}]`,
		"maxLength on boolean":  `[{"key":"dept","label":"D","type":"boolean","maxLength":5}]`,
		"maxLength on select":   `[{"key":"dept","label":"D","type":"select","options":["a"],"maxLength":5}]`,
		"negative maxLength":    `[{"key":"dept","label":"D","maxLength":-1}]`,
		"builtin with label":    `[{"key":"first_name","label":"F"}]`,
		"builtin with type":     `[{"key":"first_name","type":"text"}]`,
		"required not editable": `[{"key":"first_name","required":true,"userAccess":"readonly"}]`,
		"email hidden":          `[{"key":"email","userAccess":"hidden"}]`,
		"email readonly":        `[{"key":"email","userAccess":"readonly"}]`,
		"email required":        `[{"key":"email","required":true}]`,
		"unknown access":        `[{"key":"dept","label":"D","userAccess":"write"}]`,
		"required boolean":      `[{"key":"dept","label":"D","type":"boolean","required":true}]`,
		"display name required": `[{"key":"display_name","required":true}]`,
		"empty groupId":         `[{"key":"first_name","groupAccess":[{"groupId":"","userAccess":"readonly"}]}]`,
		"duplicate groupId":     `[{"key":"dept","label":"D","groupAccess":[{"groupId":"g","userAccess":"readonly"},{"groupId":"g","userAccess":"editable"}]}]`,
		"unknown group access":  `[{"key":"dept","label":"D","groupAccess":[{"groupId":"g","userAccess":"write"}]}]`,
		"missing group access":  `[{"key":"dept","label":"D","groupAccess":[{"groupId":"g"}]}]`,
	}
	for name, raw := range tests {
		t.Run(name, func(t *testing.T) {
			fields, err := Parse(raw)
			if err == nil {
				err = fields.Validate(true)
			}
			require.Error(t, err)
		})
	}
}

func TestValidateErrorNamesKey(t *testing.T) {
	fields, err := Parse(`[{"key":"dept"}]`)
	require.NoError(t, err)
	require.ErrorContains(t, fields.Validate(false), "dept")
}

func TestValidateEmailAccessOnlyMattersWithRequiredEmail(t *testing.T) {
	fields, err := Parse(`[{"key":"email","userAccess":"hidden"}]`)
	require.NoError(t, err)
	require.NoError(t, fields.Validate(false))
}

func TestValidateAccepts(t *testing.T) {
	fields, err := Parse(exampleJSON)
	require.NoError(t, err)
	require.NoError(t, fields.Validate(false))

	require.Len(t, fields.Custom(), 3)
	require.Equal(t, "department", fields.Custom()[0].Key)
	require.True(t, fields.Builtin("first_name").Required)
	require.Equal(t, AccessHidden, fields.Builtin("display_name").UserAccess)
	require.Equal(t, AccessEditable, fields.Builtin("last_name").UserAccess)

	_, ok := fields.Lookup("newsletter")
	require.True(t, ok)
	_, ok = fields.Lookup("first_name")
	require.False(t, ok)

	fields, err = Parse(`[{"key":"display_name","required":true},{"key":"last_name","required":true}]`)
	require.NoError(t, err)
	require.NoError(t, fields.Validate(false))
}

func TestBuiltinEmailIgnoresRequired(t *testing.T) {
	fields := Fields{{Key: "email", Required: true}}
	require.False(t, fields.Builtin("email").Required)
}

func TestValidateValue(t *testing.T) {
	tests := []struct {
		name    string
		field   Field
		value   string
		wantErr bool
	}{
		{"maxLength rejects", Field{Type: TypeText, MaxLength: 3}, "abcd", true},
		{"maxLength counts runes", Field{Type: TypeText, MaxLength: 3}, "äöü", false},
		{"pattern accepts", Field{Type: TypeMultiline, Pattern: `^ssh-(ed25519|rsa) `}, "ssh-ed25519 AAA", false},
		{"pattern rejects", Field{Type: TypeMultiline, Pattern: `^ssh-(ed25519|rsa) `}, "foo", true},
		{"boolean true", Field{Type: TypeBoolean}, "true", false},
		{"boolean false", Field{Type: TypeBoolean}, "false", false},
		{"boolean other", Field{Type: TypeBoolean}, "yes", true},
		{"select accepts", Field{Type: TypeSelect, Options: []string{"IT", "Sales"}}, "IT", false},
		{"select rejects", Field{Type: TypeSelect, Options: []string{"IT", "Sales"}}, "HR", true},
		{"empty text", Field{Type: TypeText, Pattern: "x"}, "", false},
		{"empty boolean", Field{Type: TypeBoolean}, "", false},
		{"empty select", Field{Type: TypeSelect, Options: []string{"IT"}}, "", false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			err := tt.field.ValidateValue(tt.value)
			if tt.wantErr {
				require.Error(t, err)
			} else {
				require.NoError(t, err)
			}
		})
	}
}

func TestUserAccess(t *testing.T) {
	editable := Field{UserAccess: AccessEditable}
	readonly := Field{UserAccess: AccessReadonly}
	hidden := Field{UserAccess: AccessHidden}

	require.True(t, editable.UserCanEdit(true))
	require.False(t, editable.UserCanEdit(false))
	require.False(t, readonly.UserCanEdit(true))
	require.False(t, hidden.UserCanEdit(true))
}

func TestValidateAcceptsGroupAccess(t *testing.T) {
	// Cross rules check only the default, so a required field may be readonly for a group
	fields, err := Parse(`[{"key":"first_name","required":true,"groupAccess":[{"groupId":"g","userAccess":"readonly"}]},{"key":"dept","label":"D","groupAccess":[{"groupId":"g","userAccess":"editable"},{"groupId":"h","userAccess":"hidden"}]}]`)
	require.NoError(t, err)
	require.NoError(t, fields.Validate(true))
}

func TestForGroups(t *testing.T) {
	field := Field{Key: "dept", UserAccess: AccessReadonly, GroupAccess: []GroupAccess{
		{GroupID: "hide", UserAccess: AccessHidden},
		{GroupID: "edit", UserAccess: AccessEditable},
		{GroupID: "read", UserAccess: AccessReadonly},
	}}
	tests := []struct {
		name     string
		groupIDs []string
		want     Access
	}{
		{"no groups keeps the default", nil, AccessReadonly},
		{"one match replaces the default", []string{"edit"}, AccessEditable},
		{"two matches take the most permissive", []string{"hide", "edit"}, AccessEditable},
		{"an override restricts the default", []string{"hide"}, AccessHidden},
		{"unknown ids are ignored", []string{"unknown"}, AccessReadonly},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			fields := Fields{field}
			resolved := fields.ForGroups(tt.groupIDs)
			require.Equal(t, tt.want, resolved[0].UserAccess)
			require.Equal(t, field.GroupAccess, resolved[0].GroupAccess)
			require.Equal(t, AccessReadonly, fields[0].UserAccess)
		})
	}
}

func TestGroupAccessOmittedWhenEmpty(t *testing.T) {
	raw, err := json.Marshal(Field{Key: "dept"})
	require.NoError(t, err)
	require.NotContains(t, string(raw), "groupAccess")
}
