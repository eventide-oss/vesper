# Architecture

Vesper is a Kubernetes operator and a CLI. This page shows how the pieces fit
and what happens to a preview from its creation to its deletion. The fields of
the API are in the [CRD reference](../reference/crd.md); the reasons behind the
choices are in the design pages below.

## The pieces

```mermaid
flowchart LR
    user([User or CI]) -->|vesperctl or kubectl| api[API server]
    subgraph cluster [Cluster]
        api -->|stores, after validating against the CRD schema| pe[(PreviewEnvironment)]
        op[Vesper operator<br/>vesper-system] -->|watches| pe
        op -->|creates and restores| objs[Preview namespace:<br/>quota, limits, NetworkPolicies,<br/>Deployments, Services, Ingress]
        ic[Ingress controller<br/>Traefik, HAProxy...] -->|routes to| objs
    end
    browser([Browser]) -->|https://name-ns-hash.preview.example.com| ic
```

- **The CRD** (`config/crd/bases`) adds the `PreviewEnvironment` kind to the
  API server. Its schema validates every write, even when the operator does
  not run: an image pinned by tag or digest, a TTL between 1 minute and 7
  days, at most 5 replicas.
- **The operator** (`cmd/main.go`, `internal/controller`) watches previews
  and the objects it created for them, and makes the cluster match each
  preview. It writes the status of the preview.
- **`vesperctl`** (`cmd/vesperctl`) talks to the API server, like `kubectl`:
  it creates, reads, extends and deletes previews. It never talks to the
  operator.
- **The ingress controller** of the cluster serves the public address of
  each preview, when the operator runs with `--preview-domain`.

Previews live in the namespaces of their users; each one runs in a namespace
of its own ([isolation](isolation.md)), named after the
namespace and name of the preview with a hash, for example
`vesper-team-a-pr-42-3f9c2a1b`. The operator tracks the objects of a preview by
labels, since an owner reference cannot point to another namespace.

## A reconciliation

The operator reconciles a preview when its spec changes, when an object it
created for it changes or is deleted, when its TTL passes, and when the
addresses of the nodes or of the API server change. Each reconciliation runs
the same steps, from the top, and is safe to repeat:

```mermaid
flowchart TD
    start([Reconcile a preview]) --> deleting{Being deleted?}
    deleting -->|yes| cleanup[Delete its namespace,<br/>wait until it is gone,<br/>remove the finalizer]
    deleting -->|no| fin[Add the finalizer]
    fin --> expired{TTL passed?}
    expired -->|yes| expire[Phase Expired,<br/>delete the preview]
    expired -->|no| ns[Namespace, labelled<br/>Pod Security restricted]
    ns --> conflict{Namespace or object<br/>not created by Vesper?}
    conflict -->|yes| failed[Phase Failed,<br/>reason NamespaceConflict]
    conflict -->|no| limits[ResourceQuota and LimitRange]
    limits --> np[NetworkPolicies: the exposed component,<br/>then every pod, with the public<br/>addresses of the cluster denied]
    np --> deploy[Deployment and Service<br/>of each component]
    deploy --> svc[Delete the objects of<br/>removed components]
    svc --> ing[Ingress to the exposed component,<br/>if a preview domain is set]
    ing --> status[Status: phase, conditions, URL,<br/>expiresAt, events]
    status --> requeue([Come back when the TTL passes])
```

- **Order matters for security.** The quota, the LimitRange and the
  NetworkPolicies exist before the Deployments, so no pod of a preview runs
  without them; if one of them fails, no Deployment is created
  ([security model](../security/README.md)).
- **Restore, do not trust.** Every step compares the object with what it
  should be, and writes it back if it was changed by hand. An object that
  already matches is not written, so a reconciliation that changes nothing
  writes nothing.
- **Errors stop the run.** The first step that fails ends the
  reconciliation: the status says why (`ReconcileError`), and
  controller-runtime retries with a growing delay.
- **No polling for the TTL.** The operator asks to be called back when the
  TTL passes ([lifecycle](lifecycle.md)); changing the TTL
  reconciles the preview and sets a new delay.

## The life of a preview

```mermaid
stateDiagram-v2
    [*] --> Pending: created
    Pending --> Ready: the Deployment is available
    Pending --> Failed: pods rejected, rollout stuck, conflict
    Ready --> Pending: new image rolling out
    Failed --> Pending: spec fixed
    Ready --> Expired: TTL passed
    Pending --> Expired: TTL passed
    Failed --> Expired: TTL passed
    Expired --> [*]: namespace deleted, then the preview
    Ready --> [*]: deleted by a user
```

The phase sums the state up; the conditions `Ready`, `Available` and
`Expired` hold the details, with a reason and a message, and the operator
records an event at each change. `vesperctl get` shows them.

**Deletion goes through a finalizer** (`vesper.eventide.dev/cleanup`). When a
preview is deleted, by a user or because its TTL passed, the API server keeps
it until the operator removes the finalizer: the operator first deletes the
preview namespace, which deletes everything in it, and waits until it is
gone. A preview is never removed while its namespace remains.

## Design pages

Each theme has a page that says what Vesper does, why, what was rejected, and
what follows from it, with a log of the decisions that shaped it. A change
to one of these choices updates its page in the same pull request.

| Page | The question it answers |
| --- | --- |
| [Isolation](isolation.md) | How is the code of an unreviewed pull request confined? |
| [Lifecycle and TTL](lifecycle.md) | When does a preview expire, and what happens then? |
| [Multi-service previews](multi-service.md) | How does a preview run a whole stack without Helm? |
| [GitHub integration](github-integration.md) | How does a pull request get its preview, and who decides what runs? |
| [HTTPS for previews](https.md) | How are previews served over HTTPS without a key in their namespace? |
| [Private images](private-images.md) | How does a preview pull a private image without giving the credentials to its code? |
| [Implementation](implementation.md) | How is the operator built and tested? |

## Where to read the code

| Concern | File |
| --- | --- |
| The API types and their validation | `api/v1alpha1/previewenvironment_types.go` |
| The reconciliation, the watches | `internal/controller/previewenvironment_controller.go` |
| Names of namespaces and hosts | `internal/controller/naming.go` |
| Quota and limits | `internal/controller/quota.go` |
| Network isolation | `internal/controller/networkpolicy.go`, `hostaddresses.go` |
| Deployment, Service, Ingress | `deployment.go`, `service.go`, `ingress.go` |
| TTL and deletion | `ttl.go`, `finalizer.go` |
| Status, conditions and events | `status.go` |
| Metrics | `metrics.go` |
| The operator flags | `cmd/main.go` |
| The CLI | `cmd/vesperctl` |
