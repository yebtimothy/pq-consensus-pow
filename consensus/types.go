package consensus

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"strconv"
	"strings"

	"github.com/yebtimothy/pq-consensus-pow/keys"
)

// VoteType represents the step of consensus voting.
type VoteType string

const (
	VotePrevote   VoteType = "prevote"
	VotePrecommit VoteType = "precommit"
)

// Block represents a proposed or committed block.
type Block struct {
	Height        int64    `json:"height"`
	Round         int32    `json:"round"`
	Txs           []string `json:"txs"`
	PrevBlockHash string   `json:"prev_block_hash"`
	Proposer      string   `json:"proposer"`
}

// canonicalBytes returns a deterministic, delimiter-separated wire encoding
// used for consensus hashing (independent of JSON field ordering).
func (b *Block) canonicalBytes() []byte {
	var sb strings.Builder
	sb.WriteString(strconv.FormatInt(b.Height, 10))
	sb.WriteByte(0)
	sb.WriteString(strconv.FormatInt(int64(b.Round), 10))
	sb.WriteByte(0)
	sb.WriteString(b.PrevBlockHash)
	sb.WriteByte(0)
	sb.WriteString(b.Proposer)
	sb.WriteByte(0)
	sb.WriteString(strconv.Itoa(len(b.Txs)))
	for _, tx := range b.Txs {
		sb.WriteByte(0)
		sb.WriteString(tx)
	}
	return []byte(sb.String())
}

// Hash returns the SHA256 hex digest of the canonical block encoding.
func (b *Block) Hash() string {
	sum := sha256.Sum256(b.canonicalBytes())
	return hex.EncodeToString(sum[:])
}

// PowProposal is a block proposal with a fused ML-DSA PoW signature.
type PowProposal struct {
	Height     int64  `json:"height"`
	Round      int32  `json:"round"`
	Block      Block  `json:"block"`
	Proposer   string `json:"proposer"`
	PowSig     string `json:"pow_sig"`
	Difficulty uint   `json:"difficulty"`
}

// Challenge returns the bytes bound into the fused PoW miner (height:round:blockHash).
func (p *PowProposal) Challenge() []byte {
	return []byte(fmt.Sprintf("%d:%d:%s", p.Height, p.Round, p.Block.Hash()))
}

// ValidateStructure checks that embedded block metadata matches the proposal
// envelope and the expected parent block hash (empty at genesis).
func (p *PowProposal) ValidateStructure(expectedPrevHash string) error {
	if p.Block.Height != p.Height {
		return fmt.Errorf("block height %d != proposal height %d", p.Block.Height, p.Height)
	}
	if p.Block.Round != p.Round {
		return fmt.Errorf("block round %d != proposal round %d", p.Block.Round, p.Round)
	}
	if p.Block.Proposer != p.Proposer {
		return fmt.Errorf("block proposer mismatch")
	}
	if p.Block.PrevBlockHash != expectedPrevHash {
		return fmt.Errorf("block prev hash mismatch: want %s got %s", expectedPrevHash, p.Block.PrevBlockHash)
	}
	return nil
}

// SignPow mines a fused PoW signature at the given difficulty using the proposer secret key.
func (p *PowProposal) SignPow(kp *keys.KeyPair, difficulty uint, maxIters uint64, threads uint) error {
	sig, err := proveFused(kp, p.Challenge(), difficulty, maxIters, threads)
	if err != nil {
		return err
	}
	p.PowSig = hex.EncodeToString(sig)
	p.Proposer = kp.Address()
	p.Difficulty = difficulty
	return nil
}

// VerifyPow checks proposer identity and fused PoW at the declared difficulty.
// minDifficulty is the network-enforced floor; proposals below it are rejected
// even if the signature is valid at a lower target.
func (p *PowProposal) VerifyPow(minDifficulty uint) (bool, error) {
	if p.Proposer == "" || p.PowSig == "" {
		return false, fmt.Errorf("missing proposer or pow signature")
	}
	if p.Difficulty < minDifficulty {
		return false, fmt.Errorf("difficulty %d below network minimum %d", p.Difficulty, minDifficulty)
	}
	sig, err := hex.DecodeString(p.PowSig)
	if err != nil {
		return false, fmt.Errorf("invalid pow_sig hex: %w", err)
	}
	pk, err := hex.DecodeString(p.Proposer)
	if err != nil {
		return false, fmt.Errorf("invalid proposer hex: %w", err)
	}
	if err := verifyFused(pk, p.Challenge(), sig, p.Difficulty); err != nil {
		return false, nil
	}
	return true, nil
}

// Vote represents a validator prevote or precommit (standard ML-DSA signature).
type Vote struct {
	Type      VoteType `json:"type"`
	Height    int64    `json:"height"`
	Round     int32    `json:"round"`
	BlockHash string   `json:"block_hash"`
	Validator string   `json:"validator"`
	Signature string   `json:"signature"`
}

// SignPayload returns the bytes the validator signs for a vote.
func (v *Vote) SignPayload() []byte {
	return []byte(fmt.Sprintf("%s:%d:%d:%s", v.Type, v.Height, v.Round, v.BlockHash))
}

// Sign signs the vote with the validator keypair.
func (v *Vote) Sign(kp *keys.KeyPair) error {
	payload := v.SignPayload()
	sigBytes, err := kp.Sign(payload)
	if err != nil {
		return err
	}
	v.Signature = hex.EncodeToString(sigBytes)
	v.Validator = kp.Address()
	return nil
}

// Verify checks the vote signature.
func (v *Vote) Verify() (bool, error) {
	payload := v.SignPayload()
	sigBytes, err := hex.DecodeString(v.Signature)
	if err != nil {
		return false, fmt.Errorf("invalid signature hex: %w", err)
	}
	return keys.Verify(v.Validator, payload, sigBytes)
}
