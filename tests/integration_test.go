package tests

import (
	"context"
	"fmt"
	"log"
	"sync"
	"testing"
	"time"

	"github.com/yebtimothy/p2p-consensus/network"
	"github.com/yebtimothy/pq-consensus-pow/consensus"
	"github.com/yebtimothy/pq-consensus-pow/keys"
)

func TestLocalFourNodePowConsensus(t *testing.T) {
	log.Println("[TEST] Starting 4-node PoW-gated BFT local integration test...")

	const numNodes = 4
	keyPairs := make([]*keys.KeyPair, numNodes)
	validators := make([]string, numNodes)

	for i := 0; i < numNodes; i++ {
		kp, err := keys.GenerateKeyPair()
		if err != nil {
			t.Fatalf("failed to generate key pair: %s", err)
		}
		keyPairs[i] = kp
		validators[i] = kp.Address()
	}

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	nodes := make([]*network.Node, numNodes)
	const startPort = 9201

	for i := 0; i < numNodes; i++ {
		node, err := network.NewNode(ctx, startPort+i)
		if err != nil {
			t.Fatalf("failed to start node %d: %s", i, err)
		}
		nodes[i] = node
	}

	defer func() {
		for _, n := range nodes {
			n.Close()
		}
	}()

	addr0 := nodes[0].Multiaddress()
	for i := 1; i < numNodes; i++ {
		if err := nodes[i].Connect(addr0); err != nil {
			t.Fatalf("node %d failed to connect to node 0: %s", i, err)
		}
	}

	log.Println("[TEST] Waiting for GossipSub overlay discovery...")
	time.Sleep(3 * time.Second)

	cfg := consensus.TestEngineConfig()
	engines := make([]*consensus.Engine, numNodes)
	for i := 0; i < numNodes; i++ {
		engines[i] = consensus.NewEngine(nodes[i], keyPairs[i], validators, cfg)
		engines[i].Start()
	}

	defer func() {
		for _, eng := range engines {
			eng.Stop()
		}
	}()

	var wg sync.WaitGroup
	const targetHeight int64 = 3
	commitErrors := make(chan error, numNodes)

	for idx, eng := range engines {
		wg.Add(1)
		go func(nodeIdx int, e *consensus.Engine) {
			defer wg.Done()
			for {
				select {
				case block, ok := <-e.CommitChan:
					if !ok {
						return
					}
					log.Printf("[TEST-MONITOR] Node %d committed block %s at height %d",
						nodeIdx, block.Hash()[:12], block.Height)

					if block.Height >= targetHeight {
						log.Printf("[TEST-MONITOR] Node %d reached target height %d",
							nodeIdx, targetHeight)
						return
					}
				case <-time.After(120 * time.Second):
					commitErrors <- fmt.Errorf("timeout waiting for node %d to reach height %d", nodeIdx, targetHeight)
					return
				}
			}
		}(idx, eng)
	}

	wg.Wait()

	select {
	case err := <-commitErrors:
		t.Fatal(err)
	default:
		log.Println("[TEST] Success! 4-node PoW cluster committed blocks to target height 3.")
	}
}
