package consensus

import (
	"github.com/yebtimothy/pq-consensus-pow/keys"
	"github.com/yebtimothy/pq-consensus-pow/powbridge"
)

func proveFused(kp *keys.KeyPair, challenge []byte, difficulty uint, maxIters uint64, threads uint) ([]byte, error) {
	return powbridge.ProveFused(challenge, kp.PrivateKey, difficulty, maxIters, threads)
}

func verifyFused(pk, challenge, sig []byte, difficulty uint) error {
	return powbridge.VerifyFused(challenge, sig, pk, difficulty)
}
