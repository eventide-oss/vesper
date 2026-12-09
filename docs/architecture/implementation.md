# Implementation

Vesper is written in Go, with Kubebuilder and controller-runtime: the
standard way to build a Kubernetes operator. This page explains that choice
and the conventions that follow from it.

## The problem

- **The CRD is the public surface.** Its schema, its validation and the RBAC
  of the operator must stay consistent with the Go types, which is easy to
  get wrong by hand.
- **Contributors should find their way quickly**, in a layout they may
  already know from other operators.
- **The operator must be testable** against a real API server, without a
  cluster.

## The decision

The operator is built with **Kubebuilder** and written against
**controller-runtime**. The CRD manifests, the RBAC rules and the deep-copy
code are generated from the Go types and their `+kubebuilder:` markers; CI
fails when a generated file is out of date (`make verify-generated`). The
reference of the API is generated from the same types
([CRD reference](../reference/crd.md)).

| Piece | Where |
| --- | --- |
| The API types and their validation | `api/v1alpha1/` |
| The reconciliation | `internal/controller/` |
| The GitHub integration | `internal/github/`, `cmd/vesper-github/` |
| The CLI | `cmd/vesperctl/` |
| The manifests | `config/` |

Tests run at three levels: unit tests, envtest (a real API server and etcd,
without nodes) for the controllers and the CEL rules of the CRDs, and
end-to-end tests in a kind cluster, with the isolation checked on Calico and
Cilium.

## The alternatives

**Operator SDK** (its Go plugin). It scaffolds with Kubebuilder, so the code
would be close; it adds the Operator Lifecycle Manager, bundles and a
scorecard, which Vesper does not need. Both share controller-runtime, so the
OLM parts can be adopted later without rewriting the controllers.

**Plain client-go** (informers, work queues). Full control, but Vesper would
write and maintain what controller-runtime provides: caches, rate-limited
queues, leader election, metrics and health endpoints, envtest helpers.

**A generic or Helm-based operator.** Faster to start, but the reconciliation
would live outside Go code that Vesper controls and tests, against the need
to validate input, check ownership and test the controller.

## The consequences

- The layout and the Makefile targets follow Kubebuilder (`api/`,
  `internal/controller/`, `config/`).
- Vesper follows the release cadence of controller-runtime; upgrades are
  routine dependency updates.
- Every change of the API regenerates the CRDs, the RBAC, the deep copy and
  the reference.
- Distribution through OLM, if needed, is a small step to Operator SDK.

## Decision log

| Date | Change | Reference |
| --- | --- | --- |
| 2026-11-04 | Kubebuilder and controller-runtime (ADR-0001) | #17, #66 |
| 2026-11-05 | The operator scaffolded | #78 |
