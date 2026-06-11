package consensus

import (
	"testing"

	"github.com/yebtimothy/pq-consensus-pow/keys"
)

func TestPruneProposalCache(t *testing.T) {
	kp, err := keys.GenerateKeyPair()
	if err != nil {
		t.Fatalf("keygen: %v", err)
	}

	eng := NewEngine(nil, kp, []string{kp.Address()}, TestEngineConfig())

	for h := int64(1); h <= 5; h++ {
		eng.proposals[h] = map[int32]map[string]*PowProposal{
			0: {"abc": {Height: h, Round: 0}},
		}
	}

	eng.pruneProposalCache(4)

	for h := int64(1); h <= 3; h++ {
		if _, ok := eng.proposals[h]; ok {
			t.Fatalf("height %d should have been pruned", h)
		}
	}
	for h := int64(4); h <= 5; h++ {
		if _, ok := eng.proposals[h]; !ok {
			t.Fatalf("height %d should be retained", h)
		}
	}
}
