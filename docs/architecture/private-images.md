# Private images

Most teams keep their images in a private registry: a private package of the
GitHub Container registry, Docker Hub, Harbor, GitLab, or the registry of a
cloud. A preview of such an image must be able to pull it, without giving
the credentials to the code of the pull request it runs. This page explains
how Vesper does it.

The implementation is tracked in
[#130](https://github.com/eventide-oss/vesper/issues/130).

## The problem

- **The kubelet pulls images, not the container.** It finds credentials in
  two places: on the node (the `registries.yaml` of k3s, or the identity of
  the node in a cloud), or in a Secret of type `kubernetes.io/dockerconfigjson`
  that the pod names in `imagePullSecrets`.
- **That Secret must be in the namespace of the pod**, and each preview has a
  namespace of its own ([isolation](isolation.md)), created and deleted many
  times a day.
- **A preview runs code nobody reviewed yet.** The credentials must not reach
  it: no mounted file, no environment variable, no way to read them through
  the API.
- **Registry credentials are long-lived.** The Container registry of GitHub
  accepts a personal access token (classic), or `GITHUB_TOKEN` inside GitHub
  Actions, and nothing shorter. Docker Hub, Harbor and GitLab issue tokens
  that last until someone revokes them.
- **Naming a Secret must not be enough to copy it.** Whoever creates a
  preview could otherwise name a Secret they cannot read, and have Vesper
  copy it for them.

## The decision

A preview names a pull Secret, and the operator copies it into the preview
namespace.

```yaml
apiVersion: vesper.eventide.dev/v1alpha1
kind: PreviewSource
metadata:
  name: acme-app
spec:
  repository: acme/app
  namespace: previews-acme
  defaults:
    imagePullSecret: registry-acme # a Secret in previews-acme
    image: ghcr.io/acme/app:pr-{{number}}-{{sha}}
    port: 8080
```

```yaml
apiVersion: v1
kind: Secret
metadata:
  name: registry-acme
  namespace: previews-acme
  labels:
    vesper.eventide.dev/image-pull: "true" # the opt-in
type: kubernetes.io/dockerconfigjson
data:
  .dockerconfigjson: ... # read-only credentials of a machine account
```

- **Where it comes from.** `spec.imagePullSecret` of a `PreviewEnvironment`
  names a Secret **in the namespace of the `PreviewEnvironment`**. A
  `PreviewSource` sets it for its previews with `defaults.imagePullSecret`,
  resolved in its `spec.namespace`. `vesperctl create --image-pull-secret`
  sets it too. One Secret covers every component of the preview, and every
  registry it lists.
- **The opt-in.** The operator copies the Secret only if it carries the
  label `vesper.eventide.dev/image-pull: "true"` and is of type
  `kubernetes.io/dockerconfigjson`. The label is set by someone allowed to
  write Secrets in that namespace: naming a Secret in a preview does not
  make it available to Vesper.
- **The copy.** The operator reads the Secret by its name, and writes it as
  the Secret `image-pull` of the preview namespace, with the labels of the
  preview, as it does for `generated-secrets`. Every pod of the preview
  names it in `imagePullSecrets`. It is never mounted, and the pods of a
  preview have no token for the API.
- **In step with its source.** The operator has no `watch` on Secrets, and
  keeps none in its cache. It reads the source again at each reconciliation
  of the preview, and reconciles a preview with a pull Secret at least every
  10 minutes: a rotated credential reaches running previews within that
  delay. It writes the copy only when the data changes.
- **Failures are explicit.** A missing Secret, a Secret without the label, or
  of another type fails the preview with the reason `ImagePullSecretInvalid`,
  before any Deployment is created. The message names the Secret, never its
  content.
- **Gone with the preview.** The copy lives in the preview namespace, and is
  deleted with it. Removing `imagePullSecret` from the spec deletes it.

The credentials should belong to a machine account, with read access to the
images of the previews only: a GitHub machine user with a token limited to
`read:packages`, a Harbor robot account, a Docker Hub access token with the
scope "Read-only".

## The alternatives

**Credentials on the nodes.** k3s reads `registries.yaml`; EKS, GKE and AKS
pull from their own registry with the identity of the node. No Secret in any
preview namespace, and no code in Vesper. Every pod of the cluster can then
pull those images, which suits a cluster dedicated to previews. It stays
documented as the first choice when it fits, and needs nothing from Vesper.

**Installation tokens of the GitHub App.** The first plan: tokens of one
hour, for one repository, refreshed by Vesper. The Container registry of
GitHub does not document them, and GitHub Apps have no Packages permission.
Dropped.

**Short-lived tokens of each cloud.** ECR issues tokens of 12 hours, and
Artifact Registry tokens of one hour, from an identity. Truly ephemeral, but
one implementation per cloud, which the identity of the node already covers
in most clusters. Left for later, if users ask for it.

**The default ServiceAccount of the preview namespace**, with the pull
Secret in its `imagePullSecrets`, as Kubernetes suggests. The same copy,
plus a right to update ServiceAccounts for the operator. Naming the Secret
in each pod needs no new right.

**Copying any Secret named by a preview.** Simpler, but a user allowed to
create previews and not to read Secrets would get the credentials of their
namespace used for them. The label closes that.

**Watching the source Secrets** to copy a rotation at once. The operator
would need `list` and `watch` on Secrets in every namespace, and would hold
them in memory. The 10-minute delay is the price of not doing it.

## The consequences

- The operator gains no right: it already gets, creates, updates and deletes
  Secrets by name for [generated secrets](multi-service.md), and still
  cannot list or watch them. It now names two Secrets in a preview
  namespace, `generated-secrets` and `image-pull`, and reads the sources by
  their name.
- `vesper-github` gains no right: it writes the name of the Secret in the
  `PreviewEnvironment`, never the Secret.
- The credentials are long-lived and sit in every preview namespace that
  uses them, readable by the kubelet and by anyone allowed to read Secrets
  there. They must be read-only, and limited to the images of the previews.
  The [security model](../security/README.md) says so once it ships.
- The author of a pull request cannot choose the Secret, nor the registry:
  both come from the `PreviewSource`, which an administrator writes.
- A rotated credential reaches running previews within 10 minutes: revoke
  the old one only after that, or a pod that starts in between cannot pull
  its image.
- A cluster whose nodes can pull the images needs none of this.

## Decision log

| Date | Change | Reference |
| --- | --- | --- |
| 2026-12-10 | A pull Secret per source, copied into each preview with an opt-in label; tokens of the GitHub App dropped | #130 |
