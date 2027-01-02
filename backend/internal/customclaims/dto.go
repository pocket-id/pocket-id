package customclaims

type CustomClaimCreateDto struct {
	Key   string `json:"key" binding:"required" unorm:"nfc" jsonschema:"Name of the claim in tokens, such as role"`
	Value string `json:"value" binding:"required" unorm:"nfc" jsonschema:"Value of the claim; a value that parses as JSON, such as [\"admin\",\"editor\"], 42 or true, is emitted as that JSON value in tokens, anything else as a string. Use {{ldap.quota}} for a selected LDAP attribute. An unresolved reference omits this claim"`
}
