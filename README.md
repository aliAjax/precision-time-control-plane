# Precision Time Control Plane

A pure-Go control-plane service for managing IEEE 1588 PTP and NTP time sources, selecting deterministic masters, evaluating clock quality, and publishing fenced synchronization intents. The service is vendor-neutral: hardware agents consume intentions, while this process owns policy, quality, rollout, and immutable audit decisions.

## Capabilities

- Versioned REST API for time domains, clocks, ports, sources, leap events, quality snapshots, anomalies, intents, acknowledgements, and audit events.
- Safe PTPv2 header and body codecs for Sync, Follow_Up, Delay_Req, Delay_Resp, and Announce, including bounds-checked TLVs, correction fields, sequence wrap detection, and malformed packet rejection.
- NTPv4 packet codec, four-timestamp offset/delay calculation, era resolution, extension validation, HMAC authentication helper, and Kiss-o'-Death policy.
- Deterministic BMCA priority-vector comparison with recovery samples, announce timeout, partition isolation, and switch hold-down.
- PI servo, jitter filtering, holdover classification, source warmup/isolation/recovery, and explainable quality scoring.
- Leased, versioned rollout plans with batching, bounded retries, duplicate acknowledgement safety, rollback port, and fencing tokens.
- Deterministic virtual clocks and links with delay, jitter, loss, duplication, reordering, GPS unlock, leap, clock step, and frequency fault injection.
- JSON logs, health/readiness probes, SQL schema, OpenAPI/protobuf contracts, hardened container and Kubernetes deployment.

## Quick start

Requirements: Go 1.23+, `curl`, and an available TCP port 8096.

```sh
make test
make build
./build/time-control-plane
```

In another shell:

```sh
make smoke
```

Configuration is loaded from environment variables. See `.env.example`; `configs/config.yaml` documents the complete intended production configuration shape. The standard-library build deliberately avoids silently claiming YAML parsing or database persistence. The current adapter is in-memory; the SQL migration is the stable persistence contract for a production adapter.

## Architecture

```mermaid
flowchart LR
  Agents[Clock agents] -->|PTP/NTP reports| Wire[UDP adapters]
  Operators[Operators] -->|REST/gRPC| API[Transport]
  API --> App[Application services]
  Wire --> App
  App --> Domain[Clock domain]
  App --> BMCA[BMCA and source health]
  App --> Servo[Servo and quality]
  App --> Rollout[Intent rollout]
  App --> Replay[Diagnostics simulator]
  App --> Ports[Repository ports]
  Ports --> Memory[Memory adapter]
  Rollout -->|fenced intent| Agents
  Domain --> Audit[Hash-chain audit]
```

The domain packages have no HTTP, storage, or vendor SDK dependency. `internal/api` translates HTTP, `internal/application` coordinates use cases, `internal/repository` is the in-memory adapter, `internal/transport` contains UDP ingress, `internal/worker` implements recoverable jobs, and `internal/observability` provides structured logging.

## Core flows

```mermaid
sequenceDiagram
  participant S as PTP source
  participant C as Control plane
  participant A as Clock agent
  S->>C: Announce and quality samples
  C->>C: Validate packet and BMCA vector
  C->>C: Filter offset and score quality
  C->>C: Compile leased intent + fencing token
  C->>A: Publish canary batch
  A-->>C: Idempotent acknowledgement
  C->>A: Publish remaining batches
  A-->>C: Completion acknowledgement
```

Port state transitions are `INITIALIZING -> LISTENING -> MASTER|SLAVE`; any active state can enter `FAULTY`, and only reset/initialize recovers it. A slave that misses Announce messages returns to listening. Intent states are `DRAFT -> PUBLISHED -> COMPLETED`; lease expiry or a stale fencing token rejects further changes.

## REST examples

```sh
curl -s http://127.0.0.1:8096/healthz
curl -s -X POST http://127.0.0.1:8096/api/v1/time-domains \
  -H 'content-type: application/json' \
  -d '{"name":"tokyo-lab","profile":"IEEE1588-2008"}'
curl -s -X POST http://127.0.0.1:8096/api/v1/quality/snapshots \
  -H 'content-type: application/json' \
  -d '{"offset_ns":250,"delay_ns":32000}'
```

All errors use a JSON envelope with an HTTP status code, message, and timestamp. Unknown wire messages and algorithms are rejected rather than treated as successful. API evolution is additive within `/api/v1`; breaking representations require `/api/v2`.

## Verification

```sh
gofmt -w $(find . -name '*.go')
go vet ./...
go test ./...
go test -race ./...
go build ./...
```

Tests cover packet round trips, malformed TLV rejection, sequence wrap, NTP measurement math, deterministic BMCA selection, and non-finite servo rejection. The simulator digest is deterministic for a given seed and event order.

## Operations

- Liveness: `/healthz`; readiness: `/readyz`.
- Graceful shutdown begins on SIGINT/SIGTERM and is bounded to ten seconds.
- Run at least two replicas; use a transactional repository and leader lease before enabling a real agent rollout.
- UDP ports below 1024 require capabilities or host-level redirection. The HTTP control plane itself requires none.
- Never log raw NTP authentication material, certificate private keys, or vendor credentials.
- Back up the SQL database and audit chain together. Verify chain continuity after restore before allowing publication.

See `docs/runbook.md` for incident procedures and `docs/design.md` for capacity, SLO, threat model, disaster recovery, and data dictionary.

## Known scope

The checked-in executable uses the HTTP service and in-memory repository so it runs without infrastructure. UDP listener and gRPC contracts are provided, but privileged UDP listeners and generated gRPC bindings are intentionally not enabled by default. A production deployment must inject durable repository and distributed lease adapters. No response pretends that vendor hardware was programmed.
