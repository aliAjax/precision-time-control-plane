# Operations runbook

## Startup

Validate environment, bind the HTTP port, check `/healthz`, then `/readyz`. Confirm JSON startup log includes the expected address. In production also verify repository connectivity, lease ownership, and audit head before accepting publication traffic.

## No eligible master

List sources and compare last-seen, lock, failures, and quality. Confirm the failure is confined to one domain. Check recent partition, GPS unlock, and leap events. Do not lower recovery thresholds during an incident. If the oscillator is within its qualified holdover window, keep agents in holdover; otherwise fence publication and escalate to site operations.

## Excessive switching

Inspect BMCA inputs for alternating variance or priority, packet loss by interface, and source recovery counters. Confirm the hold-down policy. Isolate a demonstrably unstable source and record the reason in audit. Never force two masters in one domain.

## Time rollback

Stop step commands, isolate the source that produced the negative discontinuity, and preserve packet/replay evidence. Confirm agents enforce their last accepted fencing token. Select a healthy source and use slew when the correction fits policy. A backward step requires an approved maintenance window.

## Rollout stuck

Check lease expiry, failed nodes, attempt counts, and agent token. A stale controller must not renew a lease. Roll back the affected batch using a higher fencing token; do not reuse the failed token. Agent restart must retain the largest accepted token and its last applied intent digest.

## Audit verification failure

Disable mutations and intent publication immediately. Preserve database and logs read-only. Compare the audit head with the last external checkpoint. Restore to a separate environment and locate the first mismatching sequence. Resume only after incident approval and a new externally recorded chain head.

## Shutdown

Remove the replica from readiness, stop accepting publication, wait for active handlers, and send SIGTERM. The binary grants ten seconds for HTTP shutdown. UDP listeners and workers using the supplied context stop on cancellation. Confirm the port is closed and no container remains.
