package utils

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestEmailToASCII(t *testing.T) {
	tests := []struct {
		name  string
		email string
		want  string
	}{
		{"ascii address", "user@example.com", "user@example.com"},
		{"local part keeps its case", "John.Doe@example.com", "John.Doe@example.com"},
		{"unicode domain", "Me@云.みんな", "Me@xn--9kq.xn--q9jyb4c"}, //nolint:gosmopolitan
		{"punycode domain", "me@xn--9kq.xn--q9jyb4c", "me@xn--9kq.xn--q9jyb4c"},
		{"unicode local part stays unicode", "ü@exämple.de", "ü@xn--exmple-cua.de"},
		{"uppercase unicode domain", "user@EXÄMPLE.DE", "user@xn--exmple-cua.de"},
		{"fullwidth domain", "user@ｅｘａｍｐｌｅ.com", "user@example.com"},
		{"ideographic full stop in domain", "user@exämple。de", "user@xn--exmple-cua.de"},
		{"eszett is not mapped to ss", "user@straße.de", "user@xn--strae-oqa.de"},
		{"quoted local part containing @", `"a@b"@exämple.de`, `"a@b"@xn--exmple-cua.de`},
		{"ip literal", "user@[127.0.0.1]", "user@[127.0.0.1]"},
		{"underscore in domain", "user@exa_mple.com", "user@exa_mple.com"},
		{"right-to-left label mixed with latin", "user@aא.com", "user@aא.com"},
		{"no @", "not-an-email", "not-an-email"},
		{"empty", "", ""},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			assert.Equal(t, tt.want, EmailToASCII(tt.email))
		})
	}
}
