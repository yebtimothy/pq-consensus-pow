package consensus

import (
	"fmt"
	"sync"
)

// ConsensusStep represents the current step in the three-phase BFT cycle.
type ConsensusStep string

const (
	StepPropose   ConsensusStep = "propose"
	StepPrevote   ConsensusStep = "prevote"
	StepPrecommit ConsensusStep = "precommit"
	StepCommit    ConsensusStep = "commit"
)

// ConsensusState manages the BFT voting state machine for validators.
type ConsensusState struct {
	mu sync.RWMutex

	Height     int64
	Round      int32
	Step       ConsensusStep
	Validators []string

	prevotes   map[int32]map[string]*Vote
	precommits map[int32]map[string]*Vote

	LockedBlock *Block
	LockedRound int32

	ValidBlock *Block
	ValidRound int32
}

// NewConsensusState creates a new consensus state manager.
func NewConsensusState(validators []string) *ConsensusState {
	return &ConsensusState{
		Height:      1,
		Round:       0,
		Step:        StepPropose,
		Validators:  validators,
		prevotes:    make(map[int32]map[string]*Vote),
		precommits:  make(map[int32]map[string]*Vote),
		LockedRound: -1,
		ValidRound:  -1,
	}
}

// GetProposer returns the deterministic proposer address for a given height and round.
func (cs *ConsensusState) GetProposer(height int64, round int32) string {
	cs.mu.RLock()
	defer cs.mu.RUnlock()
	if len(cs.Validators) == 0 {
		return ""
	}
	idx := int((height + int64(round)) % int64(len(cs.Validators)))
	return cs.Validators[idx]
}

// AddVote adds a vote and returns whether quorum was reached for a block hash.
func (cs *ConsensusState) AddVote(vote *Vote) (bool, string, error) {
	cs.mu.Lock()
	defer cs.mu.Unlock()

	if vote.Height != cs.Height {
		return false, "", fmt.Errorf("vote height %d does not match state height %d", vote.Height, cs.Height)
	}

	if vote.Type == VotePrevote {
		if _, ok := cs.prevotes[vote.Round]; !ok {
			cs.prevotes[vote.Round] = make(map[string]*Vote)
		}
		if existing, ok := cs.prevotes[vote.Round][vote.Validator]; ok {
			if existing.BlockHash != vote.BlockHash {
				return false, "", fmt.Errorf("validator %s double voted in prevote round %d", vote.Validator, vote.Round)
			}
			return false, "", nil
		}
		cs.prevotes[vote.Round][vote.Validator] = vote
	} else if vote.Type == VotePrecommit {
		if _, ok := cs.precommits[vote.Round]; !ok {
			cs.precommits[vote.Round] = make(map[string]*Vote)
		}
		if existing, ok := cs.precommits[vote.Round][vote.Validator]; ok {
			if existing.BlockHash != vote.BlockHash {
				return false, "", fmt.Errorf("validator %s double voted in precommit round %d", vote.Validator, vote.Round)
			}
			return false, "", nil
		}
		cs.precommits[vote.Round][vote.Validator] = vote
	}

	var targetVotes map[string]*Vote
	if vote.Type == VotePrevote {
		targetVotes = cs.prevotes[vote.Round]
	} else {
		targetVotes = cs.precommits[vote.Round]
	}

	counts := make(map[string]int)
	for _, v := range targetVotes {
		counts[v.BlockHash]++
	}

	quorum := (len(cs.Validators) * 2) / 3 + 1
	for hash, count := range counts {
		if count >= quorum {
			return true, hash, nil
		}
	}
	return false, "", nil
}

// ResetRound resets votes and sets the state machine to a new BFT round.
func (cs *ConsensusState) ResetRound(round int32) {
	cs.mu.Lock()
	defer cs.mu.Unlock()
	cs.Round = round
	cs.Step = StepPropose
}

// NextHeight resets locked states and increments the block height.
func (cs *ConsensusState) NextHeight(newHeight int64) {
	cs.mu.Lock()
	defer cs.mu.Unlock()
	cs.Height = newHeight
	cs.Round = 0
	cs.Step = StepPropose
	cs.prevotes = make(map[int32]map[string]*Vote)
	cs.precommits = make(map[int32]map[string]*Vote)
	cs.LockedBlock = nil
	cs.LockedRound = -1
	cs.ValidBlock = nil
	cs.ValidRound = -1
}

// SetStep updates the consensus step safely.
func (cs *ConsensusState) SetStep(step ConsensusStep) {
	cs.mu.Lock()
	defer cs.mu.Unlock()
	cs.Step = step
}

// GetCurrentStep returns the current step.
func (cs *ConsensusState) GetCurrentStep() ConsensusStep {
	cs.mu.RLock()
	defer cs.mu.RUnlock()
	return cs.Step
}

// lockedBlockHash returns the hash of the locked block, or "" if unlocked.
func (cs *ConsensusState) lockedBlockHash() string {
	if cs.LockedBlock == nil || cs.LockedRound < 0 {
		return ""
	}
	return cs.LockedBlock.Hash()
}

// validBlockHash returns the hash of the valid block seen earlier this height, or "".
func (cs *ConsensusState) validBlockHash() string {
	if cs.ValidBlock == nil || cs.ValidRound < 0 {
		return ""
	}
	return cs.ValidBlock.Hash()
}

// proposalConflictsWithLock reports whether prop must be rejected while locked.
func (cs *ConsensusState) proposalConflictsWithLock(prop *PowProposal) bool {
	if cs.LockedBlock == nil || cs.LockedRound < 0 {
		return false
	}
	return prop.Block.Hash() != cs.LockedBlock.Hash() && prop.Round <= cs.LockedRound
}

// prevoteTargetOnProposeTimeout picks the block hash to prevote when the proposer
// is silent: locked block, then valid block, otherwise nil.
func (cs *ConsensusState) prevoteTargetOnProposeTimeout() string {
	if h := cs.lockedBlockHash(); h != "" {
		return h
	}
	if h := cs.validBlockHash(); h != "" {
		return h
	}
	return ""
}

// precommitTargetOnPrevoteTimeout picks the block hash to precommit when prevote
// quorum is not reached in time.
func (cs *ConsensusState) precommitTargetOnPrevoteTimeout() string {
	return cs.lockedBlockHash()
}
