package update

import (
	"crypto/ed25519"
	"encoding/base64"

	"github.com/0c-biggo/0c-ime/internal/product"
)

func releaseKeys() []ed25519.PublicKey { return decodeKeys(product.ReleaseKeys) }

func decodeKeys(texts []string) []ed25519.PublicKey {
	var keys []ed25519.PublicKey
	for _, t := range texts {
		if raw, err := base64.StdEncoding.DecodeString(t); err == nil && len(raw) == ed25519.PublicKeySize {
			keys = append(keys, ed25519.PublicKey(raw))
		}
	}
	return keys
}
