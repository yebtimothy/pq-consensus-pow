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

	ok, err := prop.VerifyPow()
	if err != nil {
		t.Fatalf("verify pow err: %v", err)
	}
	if !ok {
		t.Fatal("verify pow: rejected valid proposal")
	}

	prop.PowSig = prop.PowSig[:len(prop.PowSig)-2] + "ff"
	ok, _ = prop.VerifyPow()
	if ok {
		t.Fatal("tampered pow sig should fail")
	}
}
