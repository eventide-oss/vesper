# Isolation

A preview runs the code of a pull request that nobody has reviewed yet. It
may come from a fork, written by a stranger. Vesper treats that code as
hostile, and confines it: it must not see or break the other previews, nor
the other workloads of the cluster, nor the cluster itself.

This page explains the three choices that make that confinement: a
namespace per preview, a namespaced API, and a network that denies
everything by default. The [security model](../security/README.md) lists
the resulting guarantees and their limits.

## The problem

- **Many previews share one cluster.** Different teams create them, and
  every preview of an application has the same objects (`app`, its Service,
  its Ingress). Two previews must never collide, and one must not reach
  another.
- **Each preview must disappear completely** when it is deleted or expires,
  without leaving orphans and without touching anything else.
- **The network of a cluster is flat.** Every pod can open a connection to
  every other pod, in any namespace: a preview could call the databases of
  the real applications, the API server, the kubelet, or the metadata
  service of the cloud (`169.254.169.254`), which hands out the credentials
  of the node on many providers.
- **Teams must manage their own previews**, and only theirs, with the access
  model they already know.

## The decision

### A namespace per preview

Each preview runs in **a namespace of its own**, created by the operator and
named `vesper-<preview namespace>-<preview name>-<hash>`: at most 63
characters, with an 8-character hash of `<namespace>/<name>`, so two previews
never share it. Everything a preview runs lives there.

The namespace is the unit that Kubernetes isolates best, and every guard
applies to it with standard objects:

- **Pod Security `restricted`**, a label of the namespace: no root, no
  privileged container, no host access, every capability dropped.
- **A ResourceQuota and a LimitRange**: the preview cannot exhaust the
  cluster.
- **The NetworkPolicies** below.
- **Cleanup**: deleting the namespace deletes everything in it.

The objects of a preview are tied to it by **three labels**, not by owner
references: `app.kubernetes.io/managed-by=vesper`,
`vesper.eventide.dev/preview-namespace` and
`vesper.eventide.dev/preview-name`. An owner reference cannot point to
another namespace, and the preview namespace, which is cluster-scoped, cannot
have a namespaced owner. The operator checks these labels before it modifies
an object, and fails with `NamespaceConflict` on a namespace it did not
create. Deletion goes through a finalizer, which deletes the namespace before
it lets the preview go ([lifecycle](lifecycle.md)).

### A namespaced API

`PreviewEnvironment` is a **namespaced** resource (short name `pe`). A team
creates its previews in its own namespace, and is given access to them with a
standard Role and RoleBinding: `kubectl -n team-a`, `vesperctl -n team-a`.
Two teams can both have a `pr-42`. The operator watches the previews of every
namespace.

`PreviewSource`, which an administrator writes to allow a repository, is
cluster-scoped on purpose: it grants a right over the cluster
([GitHub integration](github-integration.md)).

### A network that denies everything by default

Each preview namespace gets a NetworkPolicy, `preview`, that selects every
pod and denies all traffic in both directions, with explicit exceptions:

- **In, from inside the preview**: every pod reaches every port of the other
  pods of the same preview, so the components of a stack talk to each other
  ([multi-service previews](multi-service.md)).
- **In, from outside**: a second policy, `preview-expose`, lets the
  namespaces that are not previews (without the label
  `app.kubernetes.io/managed-by=vesper`) reach the pods of the exposed
  component only, on its port. The ingress controller is in one of those
  namespaces, wherever it is installed, so nothing needs to be configured.
  Previews cannot call each other.
- **Out**: the pods of the preview; DNS (port 53); and the public internet,
  that is every address except the private ranges (`10.0.0.0/8`,
  `172.16.0.0/12`, `192.168.0.0/16`, `fc00::/7`), the link-local ranges
  (`169.254.0.0/16`, `fe80::/10`) and the shared address space
  (`100.64.0.0/10`), where the pods, the Services and the nodes live.
- **The public addresses of the cluster** are denied too: when the nodes or
  the API server have public addresses, as on a VPS, the operator reads them
  from the nodes and from the EndpointSlices of the `kubernetes` Service, and
  keeps the policy of every preview up to date. Without this, a preview could
  reach the API server and the kubelet through them.

The operator creates the policies, the quota and the limits **before** the
Deployments, so no pod of a preview runs without them, and restores them
when someone changes them by hand.

## The alternatives

**All previews in one shared namespace.** Fewer namespaces, and no right to
create them. But every name needs a prefix, a ResourceQuota cannot be scoped
to one preview, one Pod Security level applies to all, and a preview reaches
the others by default. A mistake in a label selector would affect every
preview at once.

**Each preview in the namespace of its `PreviewEnvironment`.** The simplest
model: owner references and garbage collection work. But the preview would
mix with the other workloads of the team, and enforcing `restricted`, a quota
or a default-deny policy would change the whole namespace of the team, which
Vesper must not do.

**A virtual cluster or a cluster per preview** (vcluster, kind in the
cluster). The strongest isolation, but each preview becomes much heavier and
slower to start, and the operator would manage clusters instead of a few
objects. It remains the answer for previews that need hard isolation.

**A cluster-scoped `PreviewEnvironment`**, with or without a team field.
One list of previews for the whole cluster, but RBAC cannot restrict a
cluster-scoped type per team: a CI that can create previews could delete
those of every other team. A team field checked by a webhook would
reimplement RBAC, with a webhook to run and secure.

**Restrict ingress only.** Previews could not call each other, but the code
of a pull request could still reach the rest of the cluster and the metadata
service of the cloud.

**Allow only the namespace of the ingress controller in**, set by a flag.
Tighter, but every installation would have to configure it, and a wrong value
makes every preview unreachable.

**Deny all egress except DNS.** Safest, but most applications call external
APIs (payments, maps, authentication), and their previews would fail.

## The consequences

- **A namespace is a soft boundary.** Previews share the nodes, the kernel
  and the cluster DNS. Vesper reduces the risk of untrusted code a lot; it
  does not replace a virtual machine or a cluster per preview. The docs never
  promise hard multi-tenant isolation.
- **The isolation depends on the CNI**, the network plugin that enforces
  NetworkPolicies. kindnet, k3s, Calico and Cilium do; flannel alone does
  not, and accepts the policies without enforcing them. CI checks the
  isolation with kindnet, Calico and Cilium on every change (the Isolation
  workflow).
- **The operator needs a ClusterRole that creates namespaces**, a powerful
  right. It only ever modifies namespaces that carry the labels of a
  preview, and never deletes one without them.
- **Without owner references, the operator cleans up itself.** An operator
  that is stopped while a preview is deleted leaves its namespace until it
  runs again.
- **A preview cannot reach a private service of the cluster**, such as a
  shared database, nor a public URL served by the same cluster. A flag to
  allow chosen destinations would be a later change.
- **An ingress controller on the host network** connects with the address of
  the node, not from a namespace; whether the policy lets it in depends on
  the CNI.
- **Preview names are at most 63 characters**, the limit of a label value.

## Decision log

| Date | Change | Reference |
| --- | --- | --- |
| 2026-11-06 | A namespace per preview, tracked by labels (ADR-0002) | #88 |
| 2026-11-06 | `PreviewEnvironment` is namespaced (ADR-0003) | #37 |
| 2026-11-06 | A default-deny NetworkPolicy per preview (ADR-0005) | #105 |
| 2026-11-09 | The public addresses of the nodes and the API server are denied (security advisory) | 0fd3627 |
| 2026-11-12 | CI checks the isolation with Calico and Cilium | #169 |
| 2026-12-01 | Every port open inside a preview; only the exposed component reachable from outside | #232 |
