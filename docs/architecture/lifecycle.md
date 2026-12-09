# Lifecycle and TTL

A preview is ephemeral: it lives for a time to live (TTL), then Vesper
deletes it with everything it ran. This page explains how that time is
counted, how it is extended, and why an expired preview is deleted rather
than stopped.

## The problem

- **From when does the TTL count**, and how does someone extend a preview?
- **Whose clock decides**, and what happens if the operator is not running
  at the expiry?
- **What does "expired" do**: delete the preview, or only stop it?
- **The operator keeps no state outside the cluster** and may restart at any
  time; the API stays declarative, so applying the same object twice gives
  the same result; and an expiry must be testable without waiting hours.

## The decision

- **The TTL counts from the creation of the preview.** The expiry is
  `metadata.creationTimestamp + spec.ttl`. Both values are in the object, so
  the operator computes the expiry at every reconciliation and keeps no
  state; it writes it to `status.expiresAt` for people and tools.
- **Extending a preview raises `spec.ttl`**, and the expiry moves with it:
  `vesperctl extend --by 2h` does exactly that. The maximum TTL, 168 hours
  (7 days), therefore bounds the whole life of a preview, extensions
  included. Lowering the TTL brings the expiry closer, and may expire the
  preview at once.
- **The TTL is between 1 minute and 168 hours, 24 hours by default.** The
  API server enforces the bounds, so `kubectl` and `vesperctl` get the same
  answer. The minimum is low so that an expiry can be watched in a test or a
  demo.
- **An expiry can be late, never early.** The operator asks to be called back
  at the expiry instead of polling. If it is stopped at that time, it lists
  every preview when it starts again and deletes the ones that expired. The
  operator compares its own clock with the creation time set by the API
  server; a skew of a few seconds does not matter for TTLs in minutes or
  hours.
- **An expired preview is deleted.** The operator marks it `Expired` (the
  phase, and the `Ready` condition with the reason `Expired`), then deletes
  it.
- **Deletion goes through a finalizer** (`vesper.eventide.dev/cleanup`). When
  a preview is deleted, by a user or by its TTL, the API server keeps it
  until the operator has deleted its namespace and seen it gone. A preview is
  never removed while its namespace remains.
- **A preview from a pull request follows its activity**: each new commit
  resets its TTL, so an active pull request keeps its preview and a forgotten
  one loses it, within the same 7-day bound
  ([GitHub integration](github-integration.md)).

```mermaid
stateDiagram-v2
    [*] --> Pending: created
    Pending --> Ready: every component is available
    Pending --> Failed: pods rejected, rollout stuck, conflict
    Ready --> Pending: new image rolling out
    Failed --> Pending: spec fixed
    Ready --> Expired: TTL passed
    Pending --> Expired: TTL passed
    Failed --> Expired: TTL passed
    Expired --> [*]: namespace deleted, then the preview
    Ready --> [*]: deleted by a user
```

## The alternatives

**Count the TTL from the last change of the preview.** Every `kubectl apply`
would extend it, often without the user meaning to, and a preview could live
forever if something kept updating it. The operator would also need to store
the time of the last change, which the object does not record reliably.

**An absolute expiry in the spec** (`spec.expiresAt`). Explicit, but the user
computes an absolute time, a manifest applied again later carries a stale
date, and the API server cannot bound it with a simple rule: the maximum
lifetime would need a webhook.

**Stop the preview at expiry instead of deleting it** (scale to zero, keep
the namespace). It could be brought back, but the namespace, the Service and
the address would stay, and nobody would clean them up: the very cost Vesper
exists to remove. A new preview can be created from the same manifest.

## The consequences

- No state outside the cluster: a restarted operator computes the same
  expiries, and rewrites a status that was lost.
- A preview cannot live more than 7 days. Raising that limit is one
  validation rule, and an entry in this log.
- Expiry deletes everything: a preview cannot be recovered after its TTL.
  Its data, if it ran a database, is gone with it.
- Tests inject a fake clock into the reconciler, and the end-to-end test
  uses a TTL of one minute.

## Decision log

| Date | Change | Reference |
| --- | --- | --- |
| 2026-11-06 | Deletion through a finalizer that deletes the preview namespace first | #97 |
| 2026-11-06 | The TTL counts from the creation, 1 minute to 168 hours, deleted at expiry (ADR-0004) | #98 |
| 2026-11-13 | A preview from a pull request: each new commit resets its TTL | #178 |
