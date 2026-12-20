package common

// Name is the name of the application
const Name = "pocket-id"

// TokenPrefix starts every secret Pocket ID generates for use outside the browser, so people and secret scanners can recognise it
// It matches the default prefix of opaque tokens in Pocket ID's Fosite fork
const TokenPrefix = "pid"
