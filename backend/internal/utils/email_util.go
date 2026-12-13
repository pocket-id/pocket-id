package utils

import (
	"strings"

	"golang.org/x/net/idna"
)

// EmailToASCII returns the address with its domain in punycode, so it can be sent through an SMTP server without SMTPUTF8 support unless the local part is internationalized too
// An address whose domain isn't a valid host name, such as an IP literal, is returned unchanged
func EmailToASCII(email string) string {
	at := strings.LastIndexByte(email, '@')
	if at < 0 {
		return email
	}
	domain, err := idna.Lookup.ToASCII(email[at+1:])
	if err != nil {
		return email
	}
	return email[:at+1] + domain
}
