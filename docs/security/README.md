# Security model

Vesper runs code from pull requests, written by anyone allowed to open one,
inside a cluster you care about. This page says what Vesper protects against,
what it does not, and how to install it safely. To report a vulnerability, see
[SECURITY.md](../../SECURITY.md).

**A namespace is a soft boundary.** Vesper puts several layers between a
preview and the rest of the cluster, but they all rest on the Linux kernel and
on Kubernetes: a vulnerability there can break them. Vesper does not provide
hard multi-tenant isolation. Do not run previews of untrusted code on a cluster
that also runs sensitive workloads.

## Vesper against untrusted code

The code of a pull request has not been reviewed yet, and may come from a
fork: Vesper treats it as hostile. Argo CD and Flux trust what they are given,
which is right for reviewed manifests in production; for a preview, what
protects the cluster is whatever the team wrote into its template. Vesper
enforces the same frame on every preview, without configuration:

| Risk, with unreviewed code | What Vesper enforces | A preview from Argo CD or Flux, by default |
| --- | --- | --- |
| A root or privileged container escapes to the node | the `restricted` Pod Security profile on the namespace: no root, no privileged container, no `hostPath`, every capability dropped | nothing |
| The preview calls the other applications of the cluster, or a production database | a NetworkPolicy that denies everything, with explicit exceptions: the exposed component reachable from outside the previews (the ingress controller), DNS, the components of the preview between themselves | to write yourself |
| The code calls the Kubernetes API or the kubelet to take over the cluster | the policy also denies the API server and the addresses of the nodes, an often missed path; no ServiceAccount token is mounted | open |
| A pull request starts 50 pods or fills the disk (mining, a loop) | a ResourceQuota and a LimitRange per preview; volumes capped at 5Gi | to write yourself |
| A pull request changes its own deployment | the stack is described in a `PreviewSource`, outside the repository, by an administrator; the pull request only brings its images | the chart often lives in the repository of the pull request |
| A pull request from a fork deploys malicious code | denied by default; with `forkPullRequests: RequireLabel`, a maintainer must add a label, which approves only the commits pushed before it | to filter yourself |
| Passwords written in the configuration | `generatedSecrets`: a value generated per preview, never in Git, in the pull request or in its comment | to manage yourself |
| A preview stays up while its pull request is forgotten | a TTL, reset by each commit, at most 7 days | until the pull request closes |

The CI of Vesper checks the network isolation on every change with kindnet,
Calico and Cilium (the Isolation workflow). The rest of this page gives, for
each guarantee, the code that enforces it and the test that checks it.

The limit stays the same: a namespace is a soft boundary. Vesper reduces the
risk a lot; it does not replace a virtual machine or a cluster per preview.
[Vesper, Argo CD and Flux](../compare/argo-cd-and-flux.md) compares the tools
beyond security.

## Threat model

| Who | What they control | What Vesper must prevent |
| --- | --- | --- |
| The code of a pull request | everything inside the containers of its preview | reaching other previews, the API server, the nodes, the services of the cluster; running as root or with privileges; using more than its share of the cluster; staying after its TTL |
| The author of a pull request, with the GitHub integration | the code of the images, the branch, the title, the labels they may set | changing the stack of the preview; getting a preview from a fork without the approval of a maintainer; injecting a branch name or a title into a name, a label or a command |
| A user who creates previews | the spec of a `PreviewEnvironment`: its components (image, port, replicas, env, `runAsUser`, volumes), its generated secrets, its TTL | running unpinned images, unbounded previews, or objects outside the preview namespace; taking over a namespace or an object Vesper did not create |
| Someone on the Internet | requests to the public address of previews | reaching anything but the application of a preview through the ingress controller |
| The operator, if compromised | its own rights | as little as possible: no listing or watching of Secrets, no pod creation, no write outside what previews need |

## Guarantees

Each guarantee names the code that enforces it and the test that checks it.

### A preview runs without privileges

The preview namespace enforces the Pod Security Standard `restricted`
(label `pod-security.kubernetes.io/enforce: restricted`), and the Deployment of
the preview meets it: non-root, no privilege escalation, every capability
dropped, the `RuntimeDefault` seccomp profile, no ServiceAccount token
mounted. The API server rejects any pod of the namespace that breaks the
standard, even one created by hand.

- Code: [`deployment.go`](../../internal/controller/deployment.go) (`mutateDeployment`),
  [`previewenvironment_controller.go`](../../internal/controller/previewenvironment_controller.go) (namespace labels).
- Tests: `TestReconcileCreatesDeployment`, `TestReconcileRestoresNamespaceLabels`,
  `TestEnvtestRejectsPrivilegedPod`.

### A preview has bounded resources

Each preview namespace gets a LimitRange, which gives every container a
default request and limit, and a ResourceQuota: by default 4 CPU, 4 GiB of
memory, 10 pods, and no NodePort or LoadBalancer Service, so a preview cannot
open a port on the nodes. The API server refuses more than 5 replicas.

- Code: [`quota.go`](../../internal/controller/quota.go), the `Maximum=5` marker in
  [`previewenvironment_types.go`](../../api/v1alpha1/previewenvironment_types.go).
- Tests: `TestReconcileCreatesDefaultLimits`, `TestReconcileCreatesLimitsBeforeDeployment`,
  `TestEnvtestCreatesLimits`, `TestEnvtestAPIValidation`. On a real server, a
  pod over the quota was refused ([try on a server](../get-started/try-on-a-server.md#6-check-the-isolation-of-previews)).

### A preview is isolated on the network

Two NetworkPolicies in each preview namespace ([isolation](../architecture/isolation.md)) control who reaches a
preview. Inside the preview, every pod reaches every port of the others, so
that its components call each other. From namespaces that are not previews
(the ingress controller), only the pods of the exposed component are reached,
on the port of the application; the other components, such as a database,
are not. Other previews reach nothing. The policies let out only
the pods of the preview, DNS, and the public internet: not the private,
link-local and shared address ranges, nor the public addresses of the nodes
and of the API server, which the operator reads and keeps up to date.

- Code: [`networkpolicy.go`](../../internal/controller/networkpolicy.go),
  [`hostaddresses.go`](../../internal/controller/hostaddresses.go).
- Tests: `TestReconcileCreatesNetworkPolicy`, `TestReconcileExposesOneComponent`,
  `TestReconcileRestoresChangedNetworkPolicy`, `TestReconcileDeniesHostAddresses`,
  `TestEnvtestDeniesNewNodeAddress`, and the e2e tests `TestPreviewNetworkIsolation`,
  which probes the isolation from inside a preview on kind: another preview,
  the API server through its Service and through the address of its endpoint,
  and the kubelet through the address of the node are blocked; the internet is
  reached; and `TestPreviewNetworkIsolationComponents`: only the exposed
  component is reached from outside, and components reach each other on any
  port. Both run with kindnet, Calico and Cilium.
- Verified with these CNI plugins, in their default configuration:

  | CNI | Version | Checked by |
  | --- | --- | --- |
  | kindnet | the one of kind v0.33.0 | the `e2e` job of CI, on every pull request |
  | Calico | v3.33.1 | the `Isolation` workflow, on changes to the isolation, every week, and on demand |
  | Cilium | 1.20.4 | the `Isolation` workflow, as above |
  | kube-router | the one of k3s v1.37.2+k3s1 | by hand, on a server ([#96](https://github.com/eventide-oss/vesper/issues/96)) |

  Cilium matches traffic to the nodes by identity rather than by address; the
  policy holds there too.
- The public addresses of the nodes were first missed:
  [GHSA-m437-fj8p-6x8h](https://github.com/eventide-oss/vesper/security/advisories/GHSA-m437-fj8p-6x8h),
  fixed in v0.1.0-rc.2.

### The objects of a preview exist before it runs, and are restored

The operator creates the quota, the LimitRange and the NetworkPolicy before
the Deployment: no pod of a preview runs without them. If one is changed or
deleted by hand, the operator puts it back. If it cannot write the
NetworkPolicy, or read the addresses it needs, it does not create the
Deployment.

- Code: [`previewenvironment_controller.go`](../../internal/controller/previewenvironment_controller.go) (`Reconcile`).
- Tests: `TestReconcileCreatesLimitsBeforeDeployment`, `TestReconcileRestoresChangedQuota`,
  `TestReconcileLeavesForeignNetworkPolicyUntouched` (no Deployment without the
  policy), `TestEnvtestRestoresDeletedObjects`.

### The input is validated before the operator sees it

The CRD schema rejects, on the write path of the API server, even when the
operator does not run: an image that is not pinned with a tag other than
`latest` or a digest, a TTL outside 1 minute to 7 days, replicas outside 1 to
5, a port outside 1 to 65535, environment variable names that are not
identifiers, and names over 63 characters.

- Code: the markers of [`previewenvironment_types.go`](../../api/v1alpha1/previewenvironment_types.go).
- Tests: `TestEnvtestAPIValidation`, `TestEnvtestAPIDefaults`.

### Vesper only touches what it created

Preview namespaces are named from the namespace and name of the preview with a
hash, so two previews cannot share one. The operator changes or deletes an
object only if it carries the labels of its preview; it leaves any other
object alone and reports a conflict. Deletions carry a precondition on the UID
of the object, so an object deleted and created again in between is not
removed by mistake.

- Code: [`naming.go`](../../internal/controller/naming.go), [`labels.go`](../../internal/controller/labels.go),
  [`finalizer.go`](../../internal/controller/finalizer.go).
- Tests: `TestNamespaceNameAvoidsCollisions`, `TestReconcileLeavesForeignNamespaceUntouched`,
  `TestReconcileLeavesForeignDeploymentUntouched` and the other `...Foreign...`
  tests, `TestDeletionKeepsForeignNamespace`, `TestEnvtestNamespaceConflict`,
  `TestDeleteSendsUID` (vesperctl).

### A preview does not outlive its TTL

A preview is deleted when its TTL passes, and deleting a preview deletes its
namespace and everything in it, through a finalizer.

- Code: [`ttl.go`](../../internal/controller/ttl.go), [`finalizer.go`](../../internal/controller/finalizer.go).
- Tests: `TestDeletionDeletesNamespaceThenPreview`, `TestEnvtestExpiresAtFollowsTTL`, the e2e test `TestCLIExpiry`.

### The operator has narrow rights

The ClusterRole of the operator lists only what the code uses. It cannot list
or watch Secrets, nor read ConfigMaps, nor create pods; it reads nodes and
EndpointSlices without writing them. Its own pod meets the `restricted` standard, with a
read-only root filesystem, in a namespace that enforces it.

- Code: the `+kubebuilder:rbac` markers in
  [`previewenvironment_controller.go`](../../internal/controller/previewenvironment_controller.go),
  generated into [`config/rbac/role.yaml`](../../config/rbac/role.yaml);
  [`config/manager/manager.yaml`](../../config/manager/manager.yaml).
- Check: `make manifests` regenerates the role, and CI fails if it drifts
  (`generated` job). The list and the reason for each right are in
  [Development](../project/development.md#operator-permissions).

### HTTPS without private keys in previews

With `--preview-tls`, previews are served over HTTPS with the default
certificate of the ingress controller ([HTTPS design](../architecture/https.md)):
no certificate or key is ever written to a preview namespace.

- Code: [`ingress.go`](../../internal/controller/ingress.go).
- Tests: `TestReconcileServesHTTPS`, `TestEnvtestAcceptsTLSIngress`; on a real
  server, the preview namespace held no Secret
  ([try on a server](../get-started/try-on-a-server.md#7-serve-previews-over-https)).

### Generated secrets stay out of the spec

A preview gets its credentials, such as a database password, from
`spec.generatedSecrets` ([multi-service design](../architecture/multi-service.md)): the
operator generates each value once, 32 letters and digits from
`crypto/rand`, and keeps it in the Secret `generated-secrets` of the preview
namespace, which is deleted with the preview. A container reads it with
`valueFrom.generatedSecret`, which becomes a `secretKeyRef`. No value is
written in the spec, the status, the events or the logs.

This needs the largest right the operator has: `get`, `create`, `update` and
`delete` on Secrets, in every namespace, because a ClusterRole cannot be
limited to the namespaces of previews. What bounds it:

- The operator has no `list` or `watch` on Secrets, and its client reads
  Secrets from the API server, without a cache: no Secret of the cluster is
  ever held in its memory.
- In the namespace of a preview, it only ever names two Secrets,
  `generated-secrets` and `image-pull` (below); it changes or deletes them
  only if they carry the labels of the preview, and deletes them with a
  precondition on their UID. A Secret of those names it did not create is
  left untouched, and the preview fails.
- A compromised operator could still read or overwrite any Secret whose
  namespace and name it knows. Watch its ServiceAccount
  `vesper-controller-manager` in the audit log of the API server.

- Code: [`secrets.go`](../../internal/controller/secrets.go), the cache options in
  [`cmd/main.go`](../../cmd/main.go).
- Tests: `TestReconcileKeepsGeneratedSecrets`,
  `TestGeneratedSecretsAreNotDisclosed`, `TestReconcileLeavesForeignSecret`,
  `TestSecretsAreNotCached`, `TestEnvtestGeneratedSecrets`.

### Registry credentials reach the kubelet, not the containers

A preview pulls private images with `spec.imagePullSecret`, the name of a
Secret in its own namespace ([private images design](../architecture/private-images.md)).
The operator copies that Secret into the Secret `image-pull` of the preview
namespace, and every pod names it in `imagePullSecrets`: the kubelet reads it
to pull the images, and no container mounts it or gets it in a variable.

- **Opt-in.** The operator copies a Secret only if it is of type
  `kubernetes.io/dockerconfigjson` and carries the label
  `vesper.eventide.dev/image-pull: "true"`. Naming another Secret of the
  namespace, such as a database password, fails the preview with
  `ImagePullSecretInvalid` and copies nothing: the right to create a preview
  does not become the right to read every Secret of its namespace.
- **Same namespace only.** The name holds no namespace, and the API server
  rejects one with a `/`: a preview cannot reach the Secrets of another team.
- **Only the credentials.** The copy holds `.dockerconfigjson` and the labels
  of the preview, never the other keys, labels or annotations of the source.
- **Rotation and revocation.** The operator reads the source again at least
  every 10 minutes: new credentials reach the copy, and a source that loses
  its label has its copies deleted.
- **`vesper-github` never reads it.** A `PreviewSource` holds only the name,
  in `spec.defaults.imagePullSecret`, and the GitHub integration gains no
  right on Secrets.

- Code: [`pullsecret.go`](../../internal/controller/pullsecret.go).
- Tests: `TestReconcileCopiesImagePullSecret`, `TestReconcileRefusesImagePullSecret`,
  `TestReconcileRevokesImagePullSecret`, `TestReconcileLeavesForeignImagePullSecret`,
  `TestImagePullSecretIsNotDisclosed`, `TestEnvtestImagePullSecret`.

### The webhook endpoint authenticates every delivery

`vesper-github`, the GitHub integration, is the only part of Vesper that
faces the Internet ([GitHub integration design](../architecture/github-integration.md)). It reads a
delivery with a limit of 5 MiB and checks its HMAC SHA-256 signature, in
constant time, before anything looks at it; it never logs the secret or the
payload. It has no right on Secrets: the secret of the GitHub App is mounted
in its pod. Its other rights are previews and sources only, so that a flaw in
it reaches no namespace, no Deployment and no Secret.

- Code: [`webhook.go`](../../internal/github/webhook.go), [`role.yaml`](../../config/github/role.yaml).
- Tests: `TestReceiver`, `TestReceiverLogsNoSecret`, `TestRBACIsMinimal`.

### Metrics require authentication

With `config/default`, the metrics endpoint is served over HTTPS and checks
the token of each request with the API server; only a caller allowed by the
ClusterRole `vesper-metrics-reader` reads it. No label holds the name of a
preview.

- Code: [`cmd/main.go`](../../cmd/main.go) (`filters.WithAuthenticationAndAuthorization`),
  [`metrics.go`](../../internal/controller/metrics.go).
- Check: by hand, as [Metrics](../reference/metrics.md#in-a-cluster) describes (401 without
  a token); no automated test covers the authentication.

### The release can be verified

Release assets come with SHA-256 checksums and provenance attestations signed
by the release workflow; `install.yaml` pins the operator image by digest; the
image is distroless and runs as a non-root user. Base images and actions are
pinned by digest or commit SHA.

- Code: [`.github/workflows/release.yml`](../../.github/workflows/release.yml),
  [`.goreleaser.yaml`](../../.goreleaser.yaml), [`Dockerfile`](../../Dockerfile).
- Check: [Releasing](../project/release.md#verify-a-release).

## Known limits

- **A namespace is a soft boundary**, as above. A container escape through a
  kernel or runtime vulnerability is out of reach of every layer here.
  Stronger isolation (gVisor, Kata Containers, one cluster per tenant) is not
  supported yet.
- **The network isolation depends on the CNI.** kindnet, k3s, Calico and
  Cilium enforce NetworkPolicies, and are verified as listed above; flannel
  alone does not, and the policy is then ignored without an error. Another
  CNI, or a configuration other than the default, is not verified.
- **A preview reaches the internet.** It can call external APIs, and so it can
  also send data out or download code.
- **DNS is open to any address**, on port 53, because the DNS server of the
  cluster has a private address. Data can leave through DNS queries.
- **Preview URLs are public.** Anyone who has the URL opens the application;
  restricting access is planned (#132).
- **Images are not verified.** Vesper checks that an image is pinned, not who
  built it: there is no signature check of preview images.
- **Environment variables are plain text** in the spec of the preview, readable
  by anyone who can read `PreviewEnvironment` objects. Do not put secrets
  there: use `generatedSecrets`. `vesperctl` hides them in its JSON and YAML output
  (`TestJSONOutputIsValidAndHidesEnv`), but `kubectl` does not.
- **A pulled image stays on the node.** Once the kubelet has pulled a private
  image with the credentials of a preview, another pod on that node that
  names the same image may start from its cache without credentials, unless
  the cluster enables the `AlwaysPullImages` admission plugin or the kubelet
  checks the credentials of cached images. Give pull Secrets read-only
  credentials of a machine account.
- **Creating a preview means running any image.** The right to create
  `PreviewEnvironment` objects in a namespace is the right to run code in the
  cluster, within the limits above: grant it as such.
- **A preview cannot call a service of the cluster**, nor a public URL served
  by the same cluster: that is the price of the isolation.

## Hardening checklist

For whoever installs Vesper:

1. **Run previews of untrusted code on a cluster of their own**, not next to
   production workloads.
2. **Use a CNI that enforces NetworkPolicies**, and check it: the e2e test
   `TestPreviewNetworkIsolation` shows how, and runs with Calico or Cilium
   with `E2E_CNI` ([Development](../project/development.md#end-to-end-test)).
   **Keep it up to date**: a flaw in the network plugin is outside what
   Vesper controls, and a namespace is a soft boundary. Calico before 3.32.4
   and 3.33.1, for example, let a pod creator take over its node through a
   driver of the Tigera Operator. Preview pods are not exposed to it, since
   the code of a pull request never creates pods and the `restricted` profile
   refuses `flexVolume`, but the other pods of the cluster may be.
3. **Do not expose the API server or the kubelet** to the Internet. On a server,
   allow only 22, 80 and 443, with a final rule that drops the rest
   ([try on a server](../get-started/try-on-a-server.md#1-install-k3s)).
4. **Grant `create` on `PreviewEnvironment` carefully**: the ClusterRoles
   `vesper-previewenvironment-editor-role` and
   `vesper-previewenvironment-admin-role` give it;
   `vesper-previewenvironment-viewer-role` reads only.
5. **Install a release by digest and verify it** (`gh attestation verify`),
   rather than building or pulling by tag.
6. **Give the metrics endpoint a real certificate** (the `CERTMANAGER`
   sections of `config/default`), and bind `vesper-metrics-reader` only to
   Prometheus.
7. **Keep the preview domain separate** from domains that carry cookies or
   sessions of other applications: a preview serves arbitrary content under it.
8. **Upgrade** when a release fixes a vulnerability: advisories are published
   under [Security advisories](https://github.com/eventide-oss/vesper/security/advisories).
