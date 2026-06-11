package consensus_test

import (
	"testing"

	"github.com/yebtimothy/pq-consensus-pow/consensus"
	"github.com/yebtimothy/pq-consensus-pow/keys"
)

func TestPowProposalRoundTrip(t *testing.T) {
	kp, err := keys.GenerateKeyPair()
	if err != nil {
		t.Fatalf("keygen: %v", err)
	}

	block := consensus.Block{
		Height:        1,
		Round:         0,
		Txs:           []string{"tx1"},
		PrevBlockHash: "",
		Proposer:      kp.Address(),
	}

	prop := consensus.PowProposal{
		Height: 1,
		Round:  0,
		Block:  block,
	}

	if err := prop.SignPow(kp, 6, 1<<22, 2); err != nil {
		t.Fatalf("sign pow: %v", err)
	}

	const minD uint = 6

	ok, err := prop.VerifyPow(minD)
	if err != nil {
		t.Fatalf("verify pow err: %v", err)
	}
	if !ok {
		t.Fatal("verify pow: rejected valid proposal")
	}

	prop.PowSig = prop.PowSig[:len(prop.PowSig)-2] + "ff"
	ok, _ = prop.VerifyPow(minD)
	if ok {
		t.Fatal("tampered pow sig should fail")
	}
}

func TestPowProposalValidateStructure(t *testing.T) {
	kp, err := keys.GenerateKeyPair()
	if err != nil {
		t.Fatalf("keygen: %v", err)
	}

	block := consensus.Block{
		Height:        1,
		Round:         0,
		Txs:           []string{"tx1"},
		PrevBlockHash: "",
		Proposer:      kp.Address(),
	}

	prop := consensus.PowProposal{
		Height:   1,
		Round:    0,
		Block:    block,
		Proposer: kp.Address(),
	}

	if err := prop.ValidateStructure(""); err != nil {
		t.Fatalf("valid structure: %v", err)
	}

	prop.Block.Height = 2
	if err := prop.ValidateStructure(""); err == nil {
		t.Fatal("expected height mismatch error")
	}
	prop.Block.Height = 1

	prop.Block.PrevBlockHash = "deadbeef"
	if err := prop.ValidateStructure(""); err == nil {
		t.Fatal("expected prev hash mismatch at genesis")
	}
}

func TestPowProposalRejectsBelowNetworkDifficulty(t *testing.T) {
	kp, err := keys.GenerateKeyPair()
	if err != nil {
		t.Fatalf("keygen: %v", err)
	}

	block := consensus.Block{
		Height:        1,
		Round:         0,
		Txs:           []string{"tx1"},
		PrevBlockHash: "",
		Proposer:      kp.Address(),
	}

	prop := consensus.PowProposal{
		Height: 1,
		Round:  0,
		Block:  block,
	}

	const minedD uint = 4
	const networkMinD uint = 6

	if err := prop.SignPow(kp, minedD, 1<<22, 2); err != nil {
		t.Fatalf("sign pow: %v", err)
	}

	ok, err := prop.VerifyPow(networkMinD)
	if err == nil {
		t.Fatal("expected error for difficulty below network minimum")
	}
	if ok {
		t.Fatal("proposal mined below network minimum should be rejected")
	}
}
