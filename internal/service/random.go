package service

import (
	"crypto/rand"
	"encoding/base64"
)

// codeAlphabet has 32 symbols without the look-alikes 0/O and 1/I, so byte%32 is unbiased.
const codeAlphabet = "ABCDEFGHJKLMNPQRSTUVWXYZ23456789"

const codeLen = 6

// newCode returns a random location code, e.g. "K7Q2XM".
func newCode() string {
	b := make([]byte, codeLen)
	_, _ = rand.Read(b) // crypto/rand.Read never returns an error
	for i := range b {
		b[i] = codeAlphabet[int(b[i])%len(codeAlphabet)]
	}
	return string(b)
}

// newToken returns a 16-character URL-safe invite token.
func newToken() string {
	b := make([]byte, 12)
	_, _ = rand.Read(b)
	return base64.RawURLEncoding.EncodeToString(b)
}

// codeGen is swapped in tests to force code collisions.
var codeGen = newCode
