package game

import "crypto/rand"

// codeChars has 32 characters, so a random byte mod 32 is unbiased.
const codeChars = "ABCDEFGHJKLMNPQRSTUVWXYZ23456789"
const codeLength = 5

// GenerateCode returns a random game code. Codes are unguessable rather than
// secret (players share them), so they come from crypto/rand.
func GenerateCode() string {
	b := make([]byte, codeLength)
	rand.Read(b) // never returns an error
	for i := range b {
		b[i] = codeChars[int(b[i])%len(codeChars)]
	}
	return string(b)
}
