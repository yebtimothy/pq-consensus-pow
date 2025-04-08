// Package keys holds ML-DSA-65 key material in pq-dilithium-c packed format.
package keys

import (
	"encoding/hex"
	"fmt"

	"github.com/yebtimothy/pq-consensus-pow/powbridge"
)

// KeyPair is a validator identity backed by pq-dilithium-c key bytes.
type KeyPair struct {
	PublicKey  []byte
	PrivateKey []byte
}

// GenerateKeyPair creates a new random ML-DSA-65 keypair.
func GenerateKeyPair() (*KeyPair, error) {
	pk := make([]byte, powbridge.PublicKeyBytes)
	sk := make([]byte, powbridge.PrivateKeyBytes)
	if err := powbridge.KeyPairGenerate(pk, sk); err != nil {
		return nil, err
	}
	return &KeyPair{PublicKey: pk, PrivateKey: sk}, nil
}

// Address returns the hex-encoded public key used as the validator address.
func (k *KeyPair) Address() string {
	return hex.EncodeToString(k.PublicKey)
}

// Sign signs msg with the private key.
func (k *KeyPair) Sign(msg []byte) ([]byte, error) {
	sig := make([]byte, powbridge.SignatureBytes)
	n, err := powbridge.Sign(k.PrivateKey, msg, sig)
	if err != nil {
		return nil, err
	}
	return sig[:n], nil
}

// Verify checks sig over msg for the given hex-encoded public key address.
func Verify(address string, msg, sig []byte) (bool, error) {
	pk, err := hex.DecodeString(address)
	if err != nil {
		return false, fmt.Errorf("keys: invalid address hex: %w", err)
	}
	if err := powbridge.Verify(pk, msg, sig); err != nil {
		return false, nil
	}
	return true, nil
}
