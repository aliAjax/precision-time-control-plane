# Design and operational envelope

## Domain model

`TimeDomain` is the isolation boundary. A `Clock` belongs to one domain and exposes one or more `ClockPort` values. A `Source` supplies PTP, NTP, or GPS observations. `Quality` captures offset, path delay, frequency error, jitter, holdover, and leap state. An `Intent` is an immutable desired configuration version controlled by a lease and monotonically unique fencing token. `Ack` records a node's disposition. `AuditEvent` links to the previous hash.

BMCA compares the IEEE priority vector in order: priority1, class, accuracy, variance, priority2, steps removed, receiver port, and stable clock identity. Recovery requires consecutive announces. Hold-down avoids oscillation but does not retain an unhealthy source.

The servo applies a bounded PI correction. Non-finite input fails closed. Integrator windup is limited, and quality classification separately considers offset, jitter, and holdover duration. A control agent is responsible for enforcing platform-specific slew and step limits.

## Data dictionary

| Field | Unit | Meaning |
|---|---:|---|
| offset_ns | ns | Estimated local clock minus selected source |
| path_delay_ns | ns | Estimated one-way network delay |
| frequency_ppb | ppb | Servo-requested oscillator correction |
| jitter_ns | ns | Smoothed absolute offset delta |
| clock_class | integer | IEEE clock quality class |
| accuracy | integer | IEEE clock accuracy enumeration |
| variance | integer | Scaled log variance |
| fencing_token | uint64 | Rejects writers from an older lease epoch |
| lease_until | RFC3339 | Last instant publication or acknowledgement is valid |

Times are UTC. Wire timestamps retain protocol epoch semantics until conversion. PTP correction fields remain signed fixed point. Nanoseconds use signed 64-bit values and are checked before dangerous conversion.

## Capacity estimate

For 100,000 clocks reporting every ten seconds, ingress averages 10,000 observations/s. A compact 160-byte normalized observation is about 1.6 MB/s before indexes. Seven days of raw data is roughly 968 GB; production should retain five-minute aggregates and move raw diagnostic windows to object storage. API replicas are stateless once durable repositories and leases are injected. Partition domains by domain ID, cap per-clock label cardinality, and export fleet buckets rather than clock IDs in global metrics.

The memory adapter is intended for development and deterministic tests. It does not satisfy production durability or multi-instance coordination.

## SLO

- Control API availability: 99.95% monthly.
- P99 mutation latency: under 300 ms excluding agent convergence.
- Healthy-source change to published canary: under 5 seconds at P99.
- Audit durability: zero acknowledged event loss.
- BMCA deterministic convergence: within three announce intervals after partition recovery.
- Recovery point objective: 60 seconds; recovery time objective: 30 minutes.

Alert on readiness failure, audit verification failure, expired rollout leases, failed job exhaustion, a domain without an eligible source, excessive master switches, or a fleet quality downgrade.

## Threat model

Assets are accurate time, rollout integrity, source identity, audit continuity, and availability. Threats include forged Announce messages, NTP amplification, stale intent replay, fencing bypass, clock rollback, malicious TLV lengths, credential leakage, and high-cardinality metric exhaustion.

Controls include strict packet lengths, recognized message types, bounded extensions, authentication ports, per-source rate limits, tenant/domain isolation, short leases, fencing tokens, idempotent acknowledgements, hash-chain audit, secrets by reference, read-only containers, non-root execution, and request timeouts. Deploy network policy so only enrolled agents reach protocol and control ports. Terminate mTLS at an authenticated ingress until native transport authentication is configured.

## Disaster recovery

Continuously replicate the primary relational database and export signed audit checkpoints. Restore database and audit records to an isolated environment, verify every chain link, compare the most recent fencing epoch, then start API replicas read-only. Elect a new rollout leader, increment fencing generation, enable observations, and finally enable publication in one canary domain. Agents must reject restored intents with tokens older than their durable local token.

## Failure exercises

1. Isolate the active grandmaster and verify three missed announces trigger selection and one rollout.
2. Restore the old source with better priority and verify recovery threshold plus hold-down prevent oscillation.
3. Inject a negative 50 ms step and verify rollback protection marks the source unhealthy.
4. Expire an intent lease during a canary and verify subsequent acknowledgements are rejected.
5. Replay a duplicate acknowledgement and verify state and audit sequence do not regress.
6. Corrupt an audit payload and verify chain validation identifies the exact sequence.
7. Inject leap insertion and GPS unlock together; verify holdover is used without stepping backward.

## API and storage evolution

REST paths are major-versioned. New optional fields are additive. Enum values are open to future recognized values but unknown commands fail explicitly. SQL migrations are forward-only in automation, with a separately tested operator rollback. Optimistic versions protect aggregates; unique domain names, identities, fencing tokens, and acknowledgement keys provide storage invariants.
