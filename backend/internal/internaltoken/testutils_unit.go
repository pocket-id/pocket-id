//go:build unit

// This file contains utils for unit tests and it's only built when the "unit" tag is set

package internaltoken

// NewKeysFromSecret returns keys derived from the given secret rather than from the one stored for the instance
func NewKeysFromSecret(secret []byte) *Keys {
	k := &Keys{}
	k.secret.Store(&secret)
	return k
}
