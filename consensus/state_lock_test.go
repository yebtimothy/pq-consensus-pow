package consensus

import (
	"testing"

	"github.com/yebtimothy/pq-consensus-pow/keys"
)

func TestPrevoteTargetOnProposeTimeoutPrefersLockedBlock(t *testing.T) {
	cs := NewConsensusState([]string{"validator-a"})

	valid := &Block{Height: 1, Round: 0, Txs: []string{"valid-tx"}}
	cs.ValidBlock = valid
	cs.ValidRound = 0

	locked := &Block{Height: 1, Round: 1, Txs: []string{"locked-tx"}}
	cs.LockedBlock = locked
	cs.LockedRound = 1

	if got := cs.prevoteTargetOnProposeTimeout(); got != locked.Hash() {
		t.Fatalf("want locked hash %s, got %s", locked.Hash(), got)
	}
}

func TestPrevoteTargetOnProposeTimeoutFallsBackToValidBlock(t *testing.T) {
	cs := NewConsensusState([]string{"validator-a"})

	valid := &Block{Height: 1, Round: 0, Txs: []string{"valid-tx"}}
	cs.ValidBlock = valid
	cs.ValidRound = 0

	if got := cs.prevoteTargetOnProposeTimeout(); got != valid.Hash() {
		t.Fatalf("want valid hash %s, got %s", valid.Hash(), got)
	}
}

func TestProposalConflictsWithLock(t *testing.T) {
	cs := NewConsensusState([]string{"validator-a"})

	locked := &Block{Height: 1, Round: 0, Txs: []string{"locked-tx"}}
	cs.LockedBlock = locked
	cs.LockedRound = 2

	conflict := &PowProposal{
		Height: 1,
		Round:  1,
		Block:  Block{Height: 1, Round: 1, Txs: []string{"other-tx"}},
	}

	if !cs.proposalConflictsWithLock(conflict) {
		t.Fatal("expected conflicting proposal to be rejected")
	}

	conflict.Round = 3
	if cs.proposalConflictsWithLock(conflict) {
		t.Fatal("expected later-round proposal not to conflict with lock")
	}
}

func TestBuildProposeBlockReusesValidBlock(t *testing.T) {
	kp, err := keys.GenerateKeyPair()
	if err != nil {
		t.Fatalf("keygen: %v", err)
	}

	eng := NewEngine(nil, kp, []string{kp.Address()}, TestEngineConfig())
	valid := Block{
		Height:        1,
		Round:         0,
		Txs:           []string{"carry-forward"},
		PrevBlockHash: "",
		Proposer:      "old-proposer",
	}
	eng.State.ValidBlock = &valid
	eng.State.ValidRound = 0

	block := eng.buildProposeBlock(1, 2, kp.Address(), "")
	if block.Txs[0] != "carry-forward" {
		t.Fatalf("expected valid block reuse, got txs %v", block.Txs)
	}
	if block.Round != 2 {
		t.Fatalf("expected round 2, got %d", block.Round)
	}
	if block.Proposer != kp.Address() {
		t.Fatal("expected current proposer on reused block")
	}
}
