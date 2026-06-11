package consensus

import (
	"context"
	"encoding/json"
	"fmt"
	"log"
	"sync"
	"time"

	"github.com/yebtimothy/p2p-consensus/network"
	"github.com/yebtimothy/pq-consensus-pow/keys"
)

// MsgType wraps BFT consensus network payloads.
type MsgType string

const (
	MsgProposal MsgType = "PROPOSAL"
	MsgVote     MsgType = "VOTE"
)

// ConsensusMessage is the wrapper for all GossipSub messages.
type ConsensusMessage struct {
	Type    MsgType `json:"type"`
	Payload []byte  `json:"payload"`
}

// proposalCacheRetainHeights is how many heights of cached proposals to keep
// after a commit (current + one prior for late-round lookups).
const proposalCacheRetainHeights int64 = 2

// Engine drives BFT consensus with PQ-authenticated (PoW) block proposals.
type Engine struct {
	mu sync.Mutex

	Node       *network.Node
	State      *ConsensusState
	KeyPair    *keys.KeyPair
	LastBlock  *Block
	CommitChan chan *Block

	PowDifficulty uint
	PowMaxIters   uint64
	PowThreads    uint

	timeoutPropose   time.Duration
	timeoutPrevote   time.Duration
	timeoutPrecommit time.Duration

	proposeTimer   *time.Timer
	prevoteTimer   *time.Timer
	precommitTimer *time.Timer

	proposals map[int64]map[int32]map[string]*PowProposal

	ctx    context.Context
	cancel context.CancelFunc
	wg     sync.WaitGroup
}

// EngineConfig tunes PoW proposal mining and BFT timeouts.
type EngineConfig struct {
	PowDifficulty uint
	PowMaxIters   uint64
	PowThreads    uint
	ProposeTO     time.Duration
	PrevoteTO     time.Duration
	PrecommitTO   time.Duration
}

// DefaultEngineConfig returns production-ish defaults (D=10 may take seconds to mine).
func DefaultEngineConfig() EngineConfig {
	return EngineConfig{
		PowDifficulty: 10,
		PowMaxIters:   1 << 24,
		PowThreads:    0,
		ProposeTO:     30 * time.Second,
		PrevoteTO:     2 * time.Second,
		PrecommitTO:   2 * time.Second,
	}
}

// TestEngineConfig returns fast-test defaults.
func TestEngineConfig() EngineConfig {
	return EngineConfig{
		PowDifficulty: 6,
		PowMaxIters:   1 << 22,
		PowThreads:    2,
		ProposeTO:     60 * time.Second,
		PrevoteTO:     2 * time.Second,
		PrecommitTO:   2 * time.Second,
	}
}

// NewEngine constructs a PoW-gated BFT engine.
func NewEngine(node *network.Node, keyPair *keys.KeyPair, validators []string, cfg EngineConfig) *Engine {
	ctx, cancel := context.WithCancel(context.Background())
	return &Engine{
		Node:             node,
		State:            NewConsensusState(validators),
		KeyPair:          keyPair,
		CommitChan:       make(chan *Block, 100),
		PowDifficulty:    cfg.PowDifficulty,
		PowMaxIters:      cfg.PowMaxIters,
		PowThreads:       cfg.PowThreads,
		timeoutPropose:   cfg.ProposeTO,
		timeoutPrevote:   cfg.PrevoteTO,
		timeoutPrecommit: cfg.PrecommitTO,
		proposals:        make(map[int64]map[int32]map[string]*PowProposal),
		ctx:              ctx,
		cancel:           cancel,
	}
}

// Start spawns the BFT background consensus loop.
func (e *Engine) Start() {
	e.wg.Add(1)
	go e.run()
	log.Printf("[POW-ENGINE] started validator %s", shortAddr(e.KeyPair.Address()))
}

// Stop halts the consensus engine background loops.
func (e *Engine) Stop() {
	e.cancel()
	e.wg.Wait()
	close(e.CommitChan)
	log.Printf("[POW-ENGINE] stopped validator %s", shortAddr(e.KeyPair.Address()))
}

func (e *Engine) run() {
	defer e.wg.Done()
	e.enterNewRound(0)
	for {
		select {
		case <-e.ctx.Done():
			return
		case data, ok := <-e.Node.Incoming:
			if !ok {
				return
			}
			e.handleIncomingBytes(data)
		}
	}
}

func (e *Engine) stopPhaseTimers() {
	if e.proposeTimer != nil {
		e.proposeTimer.Stop()
		e.proposeTimer = nil
	}
	if e.prevoteTimer != nil {
		e.prevoteTimer.Stop()
		e.prevoteTimer = nil
	}
	if e.precommitTimer != nil {
		e.precommitTimer.Stop()
		e.precommitTimer = nil
	}
}

func (e *Engine) startPrevoteTimer(height int64, round int32) {
	if e.prevoteTimer != nil {
		e.prevoteTimer.Stop()
	}
	e.prevoteTimer = time.AfterFunc(e.timeoutPrevote, func() {
		e.handlePrevoteTimeout(height, round)
	})
}

func (e *Engine) startPrecommitTimer(height int64, round int32) {
	if e.precommitTimer != nil {
		e.precommitTimer.Stop()
	}
	e.precommitTimer = time.AfterFunc(e.timeoutPrecommit, func() {
		e.handlePrecommitTimeout(height, round)
	})
}

func (e *Engine) enterNewRound(round int32) {
	e.mu.Lock()
	defer e.mu.Unlock()

	e.stopPhaseTimers()
	e.State.ResetRound(round)
	h := e.State.Height
	r := e.State.Round
	proposer := e.State.GetProposer(h, r)

	log.Printf("[POW-ENGINE] [%s] height=%d round=%d proposer=%s",
		shortAddr(e.KeyPair.Address()), h, r, shortAddr(proposer))

	if proposer == e.KeyPair.Address() {
		go e.proposeBlock(h, r)
	} else {
		e.proposeTimer = time.AfterFunc(e.timeoutPropose, func() {
			e.handleProposeTimeout(h, r)
		})
	}
}

func (e *Engine) buildProposeBlock(height int64, round int32, addr, prevHash string) Block {
	if e.State.ValidBlock != nil && e.State.ValidRound >= 0 && round > e.State.ValidRound {
		block := *e.State.ValidBlock
		block.Height = height
		block.Round = round
		block.Proposer = addr
		block.PrevBlockHash = prevHash
		return block
	}
	if e.State.LockedBlock != nil && e.State.LockedRound >= 0 && round > e.State.LockedRound {
		block := *e.State.LockedBlock
		block.Height = height
		block.Round = round
		block.Proposer = addr
		block.PrevBlockHash = prevHash
		return block
	}
	return Block{
		Height:        height,
		Round:         round,
		Txs:           []string{fmt.Sprintf("tx-h%d-r%d-%d", height, round, time.Now().UnixNano())},
		PrevBlockHash: prevHash,
		Proposer:      addr,
	}
}

func (e *Engine) proposeBlock(height int64, round int32) {
	e.mu.Lock()
	var prevHash string
	if e.LastBlock != nil {
		prevHash = e.LastBlock.Hash()
	}
	difficulty := e.PowDifficulty
	maxIters := e.PowMaxIters
	threads := e.PowThreads
	kp := e.KeyPair
	addr := kp.Address()
	block := e.buildProposeBlock(height, round, addr, prevHash)
	e.mu.Unlock()

	prop := PowProposal{
		Height: height,
		Round:  round,
		Block:  block,
	}

	log.Printf("[POW-ENGINE] [%s] mining PoW proposal D=%d at height %d round %d",
		shortAddr(addr), difficulty, height, round)

	if err := prop.SignPow(kp, difficulty, maxIters, threads); err != nil {
		log.Printf("[POW-ENGINE] [%s] PoW mining failed: %v", shortAddr(addr), err)
		return
	}

	e.mu.Lock()
	defer e.mu.Unlock()

	if e.State.Height != height || e.State.Round != round || e.State.GetCurrentStep() != StepPropose {
		log.Printf("[POW-ENGINE] [%s] discarding stale PoW proposal mined for h=%d r=%d (now h=%d r=%d step=%s)",
			shortAddr(addr), height, round, e.State.Height, e.State.Round, e.State.GetCurrentStep())
		return
	}
	if e.State.GetProposer(height, round) != addr {
		log.Printf("[POW-ENGINE] [%s] discarding PoW proposal: no longer proposer for h=%d r=%d",
			shortAddr(addr), height, round)
		return
	}

	e.broadcastMsg(MsgProposal, prop)
	log.Printf("[POW-ENGINE] [%s] PROPOSED block %s height=%d round=%d",
		shortAddr(addr), shortHash(block.Hash()), height, round)

	go e.handleProposal(&prop)
}

func (e *Engine) handleIncomingBytes(data []byte) {
	var msg ConsensusMessage
	if err := json.Unmarshal(data, &msg); err != nil {
		log.Printf("[POW-ENGINE] decode envelope: %v", err)
		return
	}

	switch msg.Type {
	case MsgProposal:
		var prop PowProposal
		if err := json.Unmarshal(msg.Payload, &prop); err != nil {
			log.Printf("[POW-ENGINE] decode proposal: %v", err)
			return
		}
		e.handleProposal(&prop)
	case MsgVote:
		var vote Vote
		if err := json.Unmarshal(msg.Payload, &vote); err != nil {
			log.Printf("[POW-ENGINE] decode vote: %v", err)
			return
		}
		e.handleVote(&vote)
	}
}

func (e *Engine) handleProposal(prop *PowProposal) {
	e.mu.Lock()
	defer e.mu.Unlock()

	if prop.Height != e.State.Height || prop.Round != e.State.Round || e.State.GetCurrentStep() != StepPropose {
		return
	}

	expected := e.State.GetProposer(prop.Height, prop.Round)
	if prop.Proposer != expected {
		log.Printf("[POW-ENGINE] [%s] wrong proposer: want %s got %s",
			shortAddr(e.KeyPair.Address()), shortAddr(expected), shortAddr(prop.Proposer))
		return
	}

	var expectedPrevHash string
	if e.LastBlock != nil {
		expectedPrevHash = e.LastBlock.Hash()
	}
	if err := prop.ValidateStructure(expectedPrevHash); err != nil {
		log.Printf("[POW-ENGINE] [%s] invalid proposal structure at height %d: %v",
			shortAddr(e.KeyPair.Address()), prop.Height, err)
		return
	}

	if e.State.proposalConflictsWithLock(prop) {
		log.Printf("[POW-ENGINE] [%s] reject proposal %s: conflicts with lock at round %d",
			shortAddr(e.KeyPair.Address()), shortHash(prop.Block.Hash()), e.State.LockedRound)
		return
	}

	valid, err := prop.VerifyPow(e.PowDifficulty)
	if err != nil || !valid {
		log.Printf("[POW-ENGINE] [%s] invalid PoW proposal at height %d: %v",
			shortAddr(e.KeyPair.Address()), prop.Height, err)
		return
	}

	if e.proposeTimer != nil {
		e.proposeTimer.Stop()
	}

	e.cacheProposal(prop)
	blockHash := prop.Block.Hash()
	log.Printf("[POW-ENGINE] [%s] accepted PoW proposal block %s from %s",
		shortAddr(e.KeyPair.Address()), shortHash(blockHash), shortAddr(prop.Proposer))

	e.State.ValidBlock = &prop.Block
	e.State.ValidRound = prop.Round
	e.emitVote(VotePrevote, blockHash)
}

func (e *Engine) handleProposeTimeout(height int64, round int32) {
	e.mu.Lock()
	defer e.mu.Unlock()

	if e.State.Height != height || e.State.Round != round || e.State.GetCurrentStep() != StepPropose {
		return
	}
	target := e.State.prevoteTargetOnProposeTimeout()
	if target == "" {
		log.Printf("[POW-ENGINE] [%s] propose timeout h=%d r=%d, prevoting nil",
			shortAddr(e.KeyPair.Address()), height, round)
	} else {
		log.Printf("[POW-ENGINE] [%s] propose timeout h=%d r=%d, prevoting locked/valid block %s",
			shortAddr(e.KeyPair.Address()), height, round, shortHash(target))
	}
	e.emitVote(VotePrevote, target)
}

func (e *Engine) handlePrevoteTimeout(height int64, round int32) {
	e.mu.Lock()
	defer e.mu.Unlock()

	if e.State.Height != height || e.State.Round != round || e.State.GetCurrentStep() != StepPropose {
		return
	}
	target := e.State.precommitTargetOnPrevoteTimeout()
	if target == "" {
		log.Printf("[POW-ENGINE] [%s] prevote timeout h=%d r=%d, precommitting nil",
			shortAddr(e.KeyPair.Address()), height, round)
	} else {
		log.Printf("[POW-ENGINE] [%s] prevote timeout h=%d r=%d, precommitting locked block %s",
			shortAddr(e.KeyPair.Address()), height, round, shortHash(target))
	}
	e.State.SetStep(StepPrevote)
	e.executePrecommitPhase(target)
}

func (e *Engine) handlePrecommitTimeout(height int64, round int32) {
	e.mu.Lock()
	defer e.mu.Unlock()

	if e.State.Height != height || e.State.Round != round || e.State.GetCurrentStep() != StepPrevote {
		return
	}
	log.Printf("[POW-ENGINE] [%s] precommit timeout h=%d r=%d, advancing round",
		shortAddr(e.KeyPair.Address()), height, round)
	e.State.SetStep(StepPrecommit)
	go e.enterNewRound(round + 1)
}

func (e *Engine) handleVote(vote *Vote) {
	if vote.Height != e.State.Height {
		return
	}

	valid, err := vote.Verify()
	if err != nil || !valid {
		log.Printf("[POW-ENGINE] [%s] invalid vote from %s", shortAddr(e.KeyPair.Address()), shortAddr(vote.Validator))
		return
	}

	quorum, blockHash, err := e.State.AddVote(vote)
	if err != nil {
		log.Printf("[POW-ENGINE] [%s] add vote: %v", shortAddr(e.KeyPair.Address()), err)
		return
	}
	if !quorum {
		return
	}

	e.mu.Lock()
	defer e.mu.Unlock()

	if vote.Round != e.State.Round {
		return
	}

	if vote.Type == VotePrevote && e.State.GetCurrentStep() == StepPropose {
		if e.prevoteTimer != nil {
			e.prevoteTimer.Stop()
			e.prevoteTimer = nil
		}
		e.State.SetStep(StepPrevote)
		e.executePrecommitPhase(blockHash)
	} else if vote.Type == VotePrecommit && e.State.GetCurrentStep() == StepPrevote {
		if e.precommitTimer != nil {
			e.precommitTimer.Stop()
			e.precommitTimer = nil
		}
		e.State.SetStep(StepPrecommit)
		e.executeCommitPhase(blockHash)
	}
}

func (e *Engine) executePrecommitPhase(blockHash string) {
	if blockHash != "" {
		p := e.lookupCachedProposal(e.State.Height, e.State.Round, blockHash)
		if p != nil {
			e.State.LockedBlock = &p.Block
			e.State.LockedRound = e.State.Round
		}
		e.emitVote(VotePrecommit, blockHash)
	} else {
		e.emitVote(VotePrecommit, "")
	}
}

func (e *Engine) executeCommitPhase(blockHash string) {
	if blockHash != "" {
		p := e.lookupCachedProposal(e.State.Height, e.State.Round, blockHash)
		if p != nil {
			committedBlock := p.Block
			e.LastBlock = &committedBlock
			log.Printf("[POW-ENGINE] [%s] COMMITTED block %s height=%d",
				shortAddr(e.KeyPair.Address()), shortHash(committedBlock.Hash()), committedBlock.Height)
			select {
			case e.CommitChan <- &committedBlock:
			default:
				log.Printf("[POW-ENGINE] commit channel full, dropped block %d", committedBlock.Height)
			}
			nextH := e.State.Height + 1
			e.State.NextHeight(nextH)
			e.pruneProposalCache(nextH - proposalCacheRetainHeights + 1)
			go e.enterNewRound(0)
		} else {
			go e.enterNewRound(e.State.Round + 1)
		}
	} else {
		go e.enterNewRound(e.State.Round + 1)
	}
}

func (e *Engine) emitVote(vType VoteType, blockHash string) {
	vote := Vote{
		Type:      vType,
		Height:    e.State.Height,
		Round:     e.State.Round,
		BlockHash: blockHash,
		Validator: e.KeyPair.Address(),
	}
	if err := vote.Sign(e.KeyPair); err != nil {
		log.Printf("[POW-ENGINE] [%s] sign vote: %v", shortAddr(e.KeyPair.Address()), err)
		return
	}
	e.broadcastMsg(MsgVote, vote)

	height := e.State.Height
	round := e.State.Round
	switch vType {
	case VotePrevote:
		e.startPrevoteTimer(height, round)
	case VotePrecommit:
		e.startPrecommitTimer(height, round)
	}
}

func (e *Engine) broadcastMsg(mType MsgType, payload interface{}) {
	payloadBytes, err := json.Marshal(payload)
	if err != nil {
		log.Printf("[POW-ENGINE] marshal payload: %v", err)
		return
	}
	envelope := ConsensusMessage{Type: mType, Payload: payloadBytes}
	envBytes, err := json.Marshal(envelope)
	if err != nil {
		log.Printf("[POW-ENGINE] marshal envelope: %v", err)
		return
	}
	if err := e.Node.Broadcast(envBytes); err != nil {
		log.Printf("[POW-ENGINE] broadcast: %v", err)
	}
}

// pruneProposalCache drops cached proposals below keepFromHeight.
func (e *Engine) pruneProposalCache(keepFromHeight int64) {
	for h := range e.proposals {
		if h < keepFromHeight {
			delete(e.proposals, h)
		}
	}
}

func (e *Engine) cacheProposal(prop *PowProposal) {
	h, r, hash := prop.Height, prop.Round, prop.Block.Hash()
	if _, ok := e.proposals[h]; !ok {
		e.proposals[h] = make(map[int32]map[string]*PowProposal)
	}
	if _, ok := e.proposals[h][r]; !ok {
		e.proposals[h][r] = make(map[string]*PowProposal)
	}
	e.proposals[h][r][hash] = prop
}

func (e *Engine) getCachedProposal(h int64, r int32, hash string) *PowProposal {
	if _, ok := e.proposals[h]; !ok {
		return nil
	}
	if _, ok := e.proposals[h][r]; !ok {
		return nil
	}
	return e.proposals[h][r][hash]
}

// lookupCachedProposal finds a proposal by hash at the current height, searching
// earlier rounds when a locked/valid block is re-proposed.
func (e *Engine) lookupCachedProposal(h int64, round int32, hash string) *PowProposal {
	if p := e.getCachedProposal(h, round, hash); p != nil {
		return p
	}
	rounds, ok := e.proposals[h]
	if !ok {
		return nil
	}
	for r, byHash := range rounds {
		if r == round {
			continue
		}
		if p, ok := byHash[hash]; ok {
			return p
		}
	}
	return nil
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
