// Command validator runs a single PQ PoW-gated BFT validator node.
package main

import (
	"context"
	"flag"
	"log"
	"os"
	"os/signal"
	"strings"
	"syscall"
	"time"

	"github.com/yebtimothy/p2p-consensus/network"
	"github.com/yebtimothy/pq-consensus-pow/consensus"
	"github.com/yebtimothy/pq-consensus-pow/keys"
)

func main() {
	port := flag.Int("port", 9400, "libp2p TCP listen port")
	bootstrap := flag.String("bootstrap", "", "multiaddr of a peer to dial (optional)")
	validatorsFlag := flag.String("validators", "", "comma-separated validator addresses (hex ML-DSA pubkeys); defaults to this node only")
	powDifficulty := flag.Uint("pow-difficulty", 0, "fused PoW difficulty (0 = production default D=10)")
	powThreads := flag.Uint("pow-threads", 0, "mining threads for fused PoW (0 = auto)")
	flag.Parse()

	keyPair, err := keys.GenerateKeyPair()
	if err != nil {
		log.Fatalf("keygen: %v", err)
	}

	validators := parseValidators(*validatorsFlag)
	if len(validators) == 0 {
		validators = []string{keyPair.Address()}
	} else if !contains(validators, keyPair.Address()) {
		log.Printf("[validator] warning: local address %s is not in -validators list", shortAddr(keyPair.Address()))
	}

	cfg := consensus.DefaultEngineConfig()
	if *powDifficulty > 0 {
		cfg.PowDifficulty = uint(*powDifficulty)
	}
	if *powThreads > 0 {
		cfg.PowThreads = uint(*powThreads)
	}

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	node, err := network.NewNode(ctx, *port)
	if err != nil {
		log.Fatalf("network: %v", err)
	}

	if *bootstrap != "" {
		if err := node.Connect(*bootstrap); err != nil {
			node.Close()
			log.Fatalf("bootstrap: %v", err)
		}
		log.Println("[validator] waiting for gossip mesh...")
		time.Sleep(2 * time.Second)
	}

	engine := consensus.NewEngine(node, keyPair, validators, cfg)
	engine.Start()

	log.Printf("[validator] id=%s multiaddr=%s validators=%d pow-D=%d",
		shortAddr(keyPair.Address()), node.Multiaddress(), len(validators), cfg.PowDifficulty)

	go func() {
		for block := range engine.CommitChan {
			log.Printf("[validator] committed height=%d hash=%s txs=%d proposer=%s",
				block.Height, shortHash(block.Hash()), len(block.Txs), shortAddr(block.Proposer))
		}
	}()

	sigCh := make(chan os.Signal, 1)
	signal.Notify(sigCh, syscall.SIGINT, syscall.SIGTERM)
	<-sigCh

	log.Println("[validator] shutting down...")
	engine.Stop()
	node.Close()
}

func parseValidators(raw string) []string {
	if strings.TrimSpace(raw) == "" {
		return nil
	}
	parts := strings.Split(raw, ",")
	out := make([]string, 0, len(parts))
	for _, p := range parts {
		p = strings.TrimSpace(p)
		if p != "" {
			out = append(out, p)
		}
	}
	return out
}

func contains(list []string, target string) bool {
	for _, v := range list {
		if v == target {
			return true
		}
	}
	return false
}

func shortAddr(addr string) string {
	if len(addr) <= 12 {
		return addr
	}
	return addr[:12]
}

func shortHash(hash string) string {
	if len(hash) <= 12 {
		return hash
	}
	return hash[:12]
}
