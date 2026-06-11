package consensus_test

import (
	"context"
	"testing"
	"time"

	"github.com/yebtimothy/p2p-consensus/network"
	"github.com/yebtimothy/pq-consensus-pow/consensus"
	"github.com/yebtimothy/pq-consensus-pow/keys"
)

func TestPhaseTimersAdvanceRoundWithoutQuorum(t *testing.T) {
	kp, err := keys.GenerateKeyPair()
	if err != nil {
		t.Fatalf("keygen: %v", err)
	}

	// kp is validators[0]; proposer at height 1 round 0 is validators[1].
	validators := []string{
		kp.Address(),
		"aa" + kp.Address()[2:],
		"bb" + kp.Address()[2:],
		"cc" + kp.Address()[2:],
	}

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	node, err := network.NewNode(ctx, 9311)
	if err != nil {
		t.Fatalf("network node: %v", err)
	}
	defer node.Close()

	cfg := consensus.EngineConfig{
		PowDifficulty: 6,
		PowMaxIters:   1 << 20,
		PowThreads:    2,
		ProposeTO:     40 * time.Millisecond,
		PrevoteTO:     40 * time.Millisecond,
		PrecommitTO:   40 * time.Millisecond,
	}

	eng := consensus.NewEngine(node, kp, validators, cfg)
	eng.Start()
	defer eng.Stop()

	deadline := time.Now().Add(500 * time.Millisecond)
	for time.Now().Before(deadline) {
		if eng.State.Round > 0 {
			return
		}
		time.Sleep(20 * time.Millisecond)
	}
	t.Fatalf("expected round > 0 after phase timeouts, still at round %d", eng.State.Round)
}
