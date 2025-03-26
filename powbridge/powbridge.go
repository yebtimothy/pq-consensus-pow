// Package powbridge links Go to pq-pow-dilithium and pq-dilithium-c via CGO.
package powbridge

/*
#cgo CFLAGS: -I${SRCDIR}/../../pq-pow-dilithium/include -I${SRCDIR}/../../pq-dilithium-c/include -I${SRCDIR}/../../pq-dilithium-c/src
#cgo LDFLAGS: -L${SRCDIR}/../../pq-pow-dilithium -lpqpow -L${SRCDIR}/../../pq-dilithium-c -lpqdilithium -lm -pthread

#include <stdlib.h>
#include <stdint.h>
#include "api.h"
#include "pow.h"
*/
import "C"
import (
	"errors"
	"fmt"
	"unsafe"
)

// ML-DSA-65 (Dilithium3) packed key and signature sizes from pq-dilithium-c.
const (
	PublicKeyBytes  = C.PQC_DILITHIUM_PUBLICKEYBYTES
	PrivateKeyBytes = C.PQC_DILITHIUM_SECRETKEYBYTES
	SignatureBytes  = C.PQC_DILITHIUM_BYTES
)

var (
	ErrProveFailed  = errors.New("powbridge: fused mining failed")
	ErrVerifyFailed = errors.New("powbridge: verification failed")
	ErrKeygenFailed = errors.New("powbridge: key generation failed")
	ErrSignFailed   = errors.New("powbridge: signing failed")
)

// KeyPairGenerate fills pk and sk with a new ML-DSA-65 keypair (pq-dilithium-c format).
func KeyPairGenerate(pk, sk []byte) error {
	if len(pk) < int(PublicKeyBytes) || len(sk) < int(PrivateKeyBytes) {
		return fmt.Errorf("powbridge: pk/sk buffer too small")
	}
	if C.pqc_dilithium_keypair(
		(*C.uint8_t)(unsafe.Pointer(&pk[0])),
		(*C.uint8_t)(unsafe.Pointer(&sk[0])),
	) != 0 {
		return ErrKeygenFailed
	}
	return nil
}

// Sign produces a standard ML-DSA signature over msg (used for prevotes/precommits).
func Sign(sk []byte, msg []byte, sig []byte) (int, error) {
	if len(sk) < int(PrivateKeyBytes) {
		return 0, fmt.Errorf("powbridge: sk buffer too small")
	}
	if len(sig) < int(SignatureBytes) {
		return 0, fmt.Errorf("powbridge: sig buffer too small")
	}
	var siglen C.size_t
	rc := C.pqc_dilithium_sign(
		(*C.uint8_t)(unsafe.Pointer(&sig[0])),
		&siglen,
		(*C.uint8_t)(unsafe.Pointer(&msg[0])),
		C.size_t(len(msg)),
		(*C.uint8_t)(unsafe.Pointer(&sk[0])),
	)
	if rc != 0 {
		return 0, ErrSignFailed
	}
	return int(siglen), nil
}

// Verify checks a standard ML-DSA signature.
func Verify(pk, msg, sig []byte) error {
	if len(pk) < int(PublicKeyBytes) {
		return fmt.Errorf("powbridge: pk buffer too small")
	}
	rc := C.pqc_dilithium_verify(
		(*C.uint8_t)(unsafe.Pointer(&sig[0])),
		C.size_t(len(sig)),
		(*C.uint8_t)(unsafe.Pointer(&msg[0])),
		C.size_t(len(msg)),
		(*C.uint8_t)(unsafe.Pointer(&pk[0])),
	)
	if rc != 0 {
		return ErrVerifyFailed
	}
	return nil
}

// ProveFused mines a fused PoW signature whose c_tilde meets difficulty.
func ProveFused(challenge, sk []byte, difficulty uint, maxIters uint64, numThreads uint) ([]byte, error) {
	if len(sk) < int(PrivateKeyBytes) {
		return nil, fmt.Errorf("powbridge: sk buffer too small")
	}
	if len(challenge) > C.POW_MAX_CHALLENGE {
		return nil, fmt.Errorf("powbridge: challenge too long")
	}

	sig := make([]byte, SignatureBytes)
	var siglen C.size_t
	var iters C.uint64_t

	var chPtr *C.uint8_t
	if len(challenge) > 0 {
		chPtr = (*C.uint8_t)(unsafe.Pointer(&challenge[0]))
	}

	rc := C.pow_prove_fused_mt(
		(*C.uint8_t)(unsafe.Pointer(&sig[0])),
		&siglen,
		chPtr,
		C.size_t(len(challenge)),
		C.uint(difficulty),
		C.uint64_t(maxIters),
		(*C.uint8_t)(unsafe.Pointer(&sk[0])),
		C.uint(numThreads),
		&iters,
	)
	if rc != 0 {
		return nil, ErrProveFailed
	}
	return sig[:int(siglen)], nil
}

// VerifyFused checks a fused PoW solution for the given challenge and difficulty.
func VerifyFused(challenge, sig, pk []byte, difficulty uint) error {
	if len(pk) < int(PublicKeyBytes) {
		return fmt.Errorf("powbridge: pk buffer too small")
	}
	var chPtr *C.uint8_t
	if len(challenge) > 0 {
		chPtr = (*C.uint8_t)(unsafe.Pointer(&challenge[0]))
	}
	rc := C.pow_verify_fused(
		(*C.uint8_t)(unsafe.Pointer(&sig[0])),
		C.size_t(len(sig)),
		chPtr,
		C.size_t(len(challenge)),
		C.uint(difficulty),
		(*C.uint8_t)(unsafe.Pointer(&pk[0])),
	)
	if rc != 0 {
		return ErrVerifyFailed
	}
	return nil
}
