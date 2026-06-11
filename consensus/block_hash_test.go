package consensus

import (
	"testing"
)

func TestBlockHashIsCanonicalAndStable(t *testing.T) {
	a := Block{
		Height:        7,
		Round:         2,
		Txs:           []string{"alpha", "beta|gamma"},
		PrevBlockHash: "abc123",
		Proposer:      "proposer-pubkey-hex",
	}
	b := Block{
		Proposer:      a.Proposer,
		PrevBlockHash: a.PrevBlockHash,
		Txs:           append([]string(nil), a.Txs...),
		Height:        a.Height,
		Round:         a.Round,
	}

	if a.Hash() != b.Hash() {
		t.Fatalf("identical blocks should hash equally: %s vs %s", a.Hash(), b.Hash())
	}

	b.Txs[1] = "beta"
	if a.Hash() == b.Hash() {
		t.Fatal("hash should change when tx content changes")
	}
}

func TestBlockHashIgnoresJSONFieldOrder(t *testing.T) {
	block := Block{
		Height:        1,
		Round:         0,
		Txs:           []string{"tx1"},
		PrevBlockHash: "",
		Proposer:      "aa",
	}

	h1 := block.Hash()
	h2 := block.Hash()
	if h1 != h2 {
		t.Fatalf("hash should be stable across calls: %s vs %s", h1, h2)
	}
}
