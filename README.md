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

### Sibling repos (CGO + local dev)

C static libraries **must** live as siblings. Go networking deps are fetched
from GitHub via `go.mod` (no committed `replace`).

```text
GitUser/
├── pq-dilithium-c/      ← tag v0.1.0 (see below)
├── pq-pow-dilithium/
├── p2p-consensus/       ← optional: for go.work local override
└── pq-consensus-pow/    ← this repo
```

| Dependency | Role | Pin |
|------------|------|-----|
| [`pq-dilithium-c`](https://github.com/yebtimothy/pq-dilithium-c) | ML-DSA-65 sign/verify (CGO) | **`v0.1.0`** |
| [`pq-pow-dilithium`](https://github.com/yebtimothy/pq-pow-dilithium) | fused PoW miner/verifier (CGO) | sibling / `main` |
| [`p2p-consensus`](https://github.com/yebtimothy/p2p-consensus) | libp2p + GossipSub node (Go) | **`v0.0.0-20250828154000-2dad75797867`** |

### Go module consumption

**Clone from GitHub** (CI or another machine):

```bash
git clone https://github.com/yebtimothy/pq-consensus-pow.git
cd pq-consensus-pow
# also clone pq-dilithium-c + pq-pow-dilithium siblings for CGO
make libs && make build
```

`go get github.com/yebtimothy/pq-consensus-pow/...` resolves
[`p2p-consensus`](https://github.com/yebtimothy/p2p-consensus) from the module proxy.
CGO cannot be vendored through the proxy — keep the C siblings checked out locally.

**Local multi-repo dev** (edit `p2p-consensus` alongside this repo):

```bash
cp go.work.example go.work   # gitignored; points at ../p2p-consensus
make libs
make test-unit               # fast unit tests only
```

Or one-off replace (do not commit):

```bash
go mod edit -replace=github.com/yebtimothy/p2p-consensus=../p2p-consensus
```

Pin the C library before building:

```bash
cd ../pq-dilithium-c
git fetch --tags
git checkout v0.1.0
cd ../pq-consensus-pow
```

Always build static libs before `go test`, `go build`, or `./bin/validator`:

```bash
make libs    # required once per pq-dilithium-c / pq-pow-dilithium rebuild
```

## Build & test

```bash
make libs               # build pq-dilithium-c + pq-pow-dilithium static libs
make build              # compile bin/validator demo binary
make test-unit          # fast CGO unit tests (recommended)
make test-pow           # PoW-focused unit tests only
make test-integration   # 4-node cluster (heavy; libp2p + PoW mining)
make test               # test-unit + test-integration
```

## Run a validator (demo)

Terminal 1 — bootstrap node:

```bash
make build
./bin/validator -port 9401 -pow-difficulty 6
```

Note the printed `multiaddr` and `id` (hex pubkey). Repeat on ports 9402–9404, passing the same validator set once all four IDs are known:

```bash
./bin/validator -port 9402 -bootstrap '<node-1-multiaddr>' \
  -validators 'PUBKEY1,PUBKEY2,PUBKEY3,PUBKEY4' -pow-difficulty 6
```

Committed blocks are logged as `[validator] committed height=...`.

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
