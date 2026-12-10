# Pull private images

A preview runs the image of a pull request. When that image is private, the
cluster needs credentials to pull it. This guide gives a preview those
credentials without giving them to the code it runs
([private images design](../architecture/private-images.md)).

There are two ways:

- **Credentials on the nodes**, when every preview of the cluster may pull
  the same images: the cluster is yours, and its previews belong to one team.
  Nothing changes in Vesper. See [Credentials on the nodes](#credentials-on-the-nodes).
- **A pull Secret per namespace**, when the previews of several teams share a
  cluster, or the nodes are not yours to configure. The rest of this guide
  covers it.

## 1. Create a read-only machine account

The credentials go to every preview of a namespace, so they must be able to
read the images and nothing else. Never use your own account.

For the GitHub Container registry (`ghcr.io`):

1. Create a GitHub account for machines, such as `acme-registry-bot`, and give
   it **read** access to the package: on the package, **Package settings →
   Manage access → Add**, role **Read**. For a package of an organization,
   you can also add the account to a team with read access to it.
2. Signed in as that account, create a personal access token (classic) with
   the single scope `read:packages`, and an expiration date. The Container
   registry accepts no token of a GitHub App, and no fine-grained token.

Other registries have the same idea under other names: a robot account in
Harbor, a deploy token with `read_registry` in GitLab, an access token with
read-only permission in Docker Hub.

## 2. Create the Secret in the namespace of the previews

The Secret lives in the namespace where the previews are created: the
`spec.namespace` of the [`PreviewSource`](../reference/preview-sources.md),
or the namespace you give to `vesperctl create`. Read the token without
writing it in your shell history:

```sh
NS=previews-acme
read -rs TOKEN   # paste the token, then Enter
kubectl create secret docker-registry registry-acme -n "$NS" \
  --docker-server=ghcr.io \
  --docker-username=acme-registry-bot \
  --docker-password="$TOKEN"
unset TOKEN
```

Then allow Vesper to copy it into the previews:

```sh
kubectl label secret registry-acme -n "$NS" vesper.eventide.dev/image-pull=true
```

Without that label, a preview that names the Secret fails with
`ImagePullSecretInvalid`: naming a Secret is not enough to have it copied.
Only someone who can write Secrets in the namespace can set the label.

## 3. Name the Secret in the previews

With the GitHub integration, in the `PreviewSource` of the repository:

```yaml
apiVersion: vesper.eventide.dev/v1alpha1
kind: PreviewSource
metadata:
  name: acme-app
spec:
  repository: acme/app
  namespace: previews-acme
  image: ghcr.io/acme/app:pr-{{number}}-{{sha}}
  defaults:
    imagePullSecret: registry-acme
```

`vesper-github` writes the name into each preview it creates; it never reads
the Secret.

With `vesperctl`:

```sh
vesperctl create pr-42 -n previews-acme \
  --image ghcr.io/acme/app:pr-42 --image-pull-secret registry-acme
```

In a file given to `vesperctl create -f`, or in a `PreviewEnvironment`, it is
`imagePullSecret: registry-acme` at the top of the spec. One Secret serves
every component of the preview, and every registry it lists.

## 4. Check the preview

```sh
vesperctl get pr-42 -n previews-acme
```

The details show `Pull with: Secret registry-acme`. The operator copies the
Secret into the namespace of the preview as `image-pull`, and each pod names
it in `imagePullSecrets`: the kubelet reads it to pull the images, and no
container can read it.

## Rotate or revoke the credentials

- **Rotate.** Update the Secret in the namespace, for example with
  `kubectl create secret docker-registry ... --dry-run=client -o yaml | kubectl apply -f -`.
  The operator reads it again at least every 10 minutes, and updates the
  copies. Running pods keep their images; new pods pull with the new
  credentials.
- **Revoke.** Remove the label, or delete the Secret: within 10 minutes the
  copies are deleted, and the previews that name it fail with
  `ImagePullSecretInvalid`. Revoke the token at the registry too: an image
  already pulled on a node stays in its cache.

## When it fails

- **`ImagePullSecretInvalid`**: the operator will not copy the Secret. The
  message says why: missing, not of type `kubernetes.io/dockerconfigjson`, or
  without the label. See [troubleshooting](troubleshooting.md#failed-imagepullsecretinvalid).
- **`ImagePullFailed` with `unauthorized` or `denied`**: the Secret was
  copied, but the registry refuses its credentials. Check that the token has
  not expired, that it has `read:packages`, that the account can read the
  package, and that `--docker-server` is the host of the image (`ghcr.io`,
  not `https://ghcr.io/acme`). See
  [troubleshooting](troubleshooting.md#failed-imagepullfailed).

## Credentials on the nodes

When every preview of the cluster may pull the same images, the simplest
place for the credentials is the node: no Secret, nothing to copy, and no
field in the previews. On k3s, write `/etc/rancher/k3s/registries.yaml` on
each node and restart k3s:

```yaml
configs:
  ghcr.io:
    auth:
      username: acme-registry-bot
      password: <the token>
```

On a managed cluster, give the identity of the nodes read access to the
registry of the cloud instead. Any pod of the cluster can then pull those
images, so keep this for a cluster whose previews all belong to one team.

## Security

The credentials reach the kubelet, not the containers, and Vesper copies a
Secret only once someone allowed to write Secrets in the namespace has
labelled it. The bounds and the known limits are in the
[security model](../security/README.md#registry-credentials-reach-the-kubelet-not-the-containers).
