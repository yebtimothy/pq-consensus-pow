package powbridge_test

import (
	"testing"

	"github.com/yebtimothy/pq-consensus-pow/powbridge"
)

func TestKeygenSignVerifyFusedRoundTrip(t *testing.T) {
	pk := make([]byte, powbridge.PublicKeyBytes)
	sk := make([]byte, powbridge.PrivateKeyBytes)
	if err := powbridge.KeyPairGenerate(pk, sk); err != nil {
		t.Fatalf("keygen: %v", err)
	}

	challenge := []byte("pq-consensus-pow-test-challenge")
	const difficulty uint = 6

	sig, err := powbridge.ProveFused(challenge, sk, difficulty, 1<<22, 2)
	if err != nil {
		t.Fatalf("prove fused: %v", err)
	}
	if err := powbridge.VerifyFused(challenge, sig, pk, difficulty); err != nil {
		t.Fatalf("verify fused: %v", err)
	}
}

func TestSignVerifyMessage(t *testing.T) {
	pk := make([]byte, powbridge.PublicKeyBytes)
	sk := make([]byte, powbridge.PrivateKeyBytes)
	if err := powbridge.KeyPairGenerate(pk, sk); err != nil {
		t.Fatalf("keygen: %v", err)
	}

	msg := []byte("prevote:1:0:abc123")
	sig := make([]byte, powbridge.SignatureBytes)
	n, err := powbridge.Sign(sk, msg, sig)
	if err != nil {
		t.Fatalf("sign: %v", err)
	}
	if err := powbridge.Verify(pk, msg, sig[:n]); err != nil {
		t.Fatalf("verify: %v", err)
	}
}
