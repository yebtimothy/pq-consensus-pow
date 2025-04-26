# pq-consensus-pow

BFT consensus with **post-quantum authenticated proposals**: block proposers must attach a valid [`pq-pow-dilithium`](../pq-pow-dilithium) fused PoW signature before validators prevote.

Votes (prevote/precommit) use standard ML-DSA-65 signatures via the same [`pq-dilithium-c`](../pq-dilithium-c) keys. Networking reuses [`p2p-consensus`](../p2p-consensus) libp2p + GossipSub.

## Architecture

```
p2p-consensus (libp2p)  →  pq-consensus-pow/engine  →  powbridge (CGO)
                                                      →  pq-pow-dilithium
                                                      →  pq-dilithium-c
```

| Layer | Role |
|-------|------|
| **Proposal** | `pow_prove_fused_mt` — miner searches until `c̃` meets difficulty |
| **Verify** | `pow_verify_fused` — one ML-DSA verify + difficulty check |
| **Votes** | `pqc_dilithium_sign` / `verify` on prevote/precommit payloads |

Challenge bound into PoW: `height:round:blockHash` (same binding as `p2p-consensus` sign payload).

## Prerequisites

- Go 1.25+ with **CGO_ENABLED=1**
- Clang (Xcode CLI tools)
- Sibling repos built automatically by `make`:

```text
GitUser/
├── pq-dilithium-c/
├── pq-pow-dilithium/
├── p2p-consensus/
└── pq-consensus-pow/    ← this repo
```

## Build & test

```bash
make libs          # build pq-dilithium-c + pq-pow-dilithium static libs
make test          # CGO unit tests (powbridge + proposal round-trip)
make test-pow      # PoW-focused tests only
```

PoW mining in tests uses **D=6** for speed. Production proposers default to **D=10** (`DefaultEngineConfig`).

## Engine usage

```go
cfg := consensus.TestEngineConfig() // or DefaultEngineConfig()
eng := consensus.NewEngine(node, keyPair, validatorAddresses, cfg)
eng.Start()
```

When a validator is the round proposer, the engine mines a fused PoW signature before broadcasting `PowProposal`. All validators reject proposals that fail `VerifyPow`.

## Limitations

- Prototype integration — not audited.
- Proposer mining is CPU-heavy; tune `PowDifficulty`, `PowMaxIters`, `PowThreads`.
- Inherits [`pq-pow-dilithium`](../pq-pow-dilithium) semantics: key-bound work, not permissionless mining.

## License

MIT — see [LICENSE.md](LICENSE.md).
