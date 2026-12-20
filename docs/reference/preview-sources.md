# Allow a repository

A `PreviewSource` allows a GitHub repository to have previews of its pull
requests, and says how to build them. It is the list of the GitHub
integration: a pull request of a repository without a `PreviewSource` gets no
preview, even if the GitHub App of Vesper is installed on it
([GitHub integration design](../architecture/github-integration.md)).

> `vesper-github`, the GitHub integration of v0.2, reads the sources.
> [Previews from pull requests](../guides/github-integration.md) sets it up, from the
> GitHub App to the first preview.

## Who creates it

An administrator of the cluster. A `PreviewSource` is **cluster-scoped**: it
belongs to no namespace, and creating one needs a right on the whole cluster,
not on a namespace. A team that can create previews in its namespace cannot
allow a repository by itself, since that lets the repository run code on the
cluster.

The install bundle has two ClusterRoles for it:
`vesper-previewsource-admin-role`, for the administrators of Vesper, and
`vesper-previewsource-viewer-role`, to read them. There is no editor role for
teams, on purpose.

## An example

```yaml
apiVersion: vesper.eventide.dev/v1alpha1
kind: PreviewSource
metadata:
  name: acme-app # the previews are named acme-app-pr-<number>
spec:
  repository: acme/app
  image: ghcr.io/acme/app:pr-{{number}}-{{sha}}
  buildWorkflow: preview.yml
  namespace: previews-acme
  trigger: All
  forkPullRequests: Deny
  defaults:
    port: 8080
    replicas: 1
    ttl: 24h
    env:
      - name: APP_ENV
        value: preview
```

```sh
kubectl apply -f config/samples/vesper_v1alpha1_previewsource.yaml
kubectl get previewsources
```

## The fields

| Field | Required | Meaning |
| --- | --- | --- |
| `metadata.name` | yes | at most 40 lowercase letters, digits and hyphens: the previews of the source are named `<name>-pr-<number>` |
| `repository` | yes | the repository, `<owner>/<name>`; GitHub compares it without case |
| `image` | one of the two | the image of a pull request, as a template: `{{number}}` is the number of the pull request, `{{sha}}` its head commit |
| `defaults.components` | one of the two | the services of each preview, each with its own image template, see [Several services](#several-services) |
| `buildWorkflow` | no | the file name of the GitHub Actions workflow that builds the images, such as `preview.yml` |
| `namespace` | yes | where the `PreviewEnvironment` objects of the source are created; each preview still runs in a namespace of its own |
| `trigger` | no | `All` (default) or `Label`, see below |
| `forkPullRequests` | no | `Deny` (default) or `RequireLabel`, see below |
| `defaults` | no | the port, replicas, TTL and environment of the previews, or their components and [generated secrets](#generated-secrets), with the bounds of a `PreviewEnvironment` |
| `defaults.imagePullSecret` | no | a Secret of `namespace` that holds the credentials of a private registry, labelled `vesper.eventide.dev/image-pull: "true"`; see [Pull private images](../guides/private-images.md) |

Every field is described in the [CRD reference](crd.md).

### The image

The CI of the repository builds an image for each commit of a pull request
and pushes it; Vesper never builds code. The template says where to find it.
It must:

- contain `{{sha}}`, so that each commit has an image of its own, and Vesper
  knows which one runs;
- give a valid image reference in lowercase, with a tag that is not `latest`,
  once `{{number}}` and `{{sha}}` are replaced. They are the only
  placeholders.

With `buildWorkflow`, a preview switches to the image of a commit once a run
of that workflow succeeds on the commit, so that it never runs an image that
is not built yet. Without it, Vesper uses the image as soon as the pull
request event arrives: use it only when the image is pushed before.

### Several services

A preview can run a stack instead of one image: a frontend, an API, a
database ([multi-service design](../architecture/multi-service.md)). Give
`defaults.components` instead of `image`, with the fields of the components
of a [`PreviewEnvironment`](crd.md), where `image` is a template:

```yaml
apiVersion: vesper.eventide.dev/v1alpha1
kind: PreviewSource
metadata:
  name: acme-shop
spec:
  repository: acme/shop
  buildWorkflow: preview.yml
  namespace: previews-acme
  defaults:
    ttl: 24h
    generatedSecrets:
      - postgres-password
    components:
      - name: web
        image: ghcr.io/acme/shop-web:pr-{{number}}-{{sha}}
        port: 3000
        expose: true
        env:
          - name: API_URL
            value: http://api:8080
      - name: api
        image: ghcr.io/acme/shop-api:pr-{{number}}-{{sha}}
        port: 8080
        env:
          - name: DATABASE_HOST
            value: postgres
          - name: DATABASE_PASSWORD
            valueFrom:
              generatedSecret: postgres-password
      - name: postgres
        image: postgres:17.2
        port: 5432
        env:
          - name: POSTGRES_PASSWORD
            valueFrom:
              generatedSecret: postgres-password
        runAsUser: 999
        volumes:
          - path: /var/lib/postgresql/data
            sizeLimit: 1Gi
```

- A template with `{{sha}}` follows the commits of the pull request: the CI
  builds it for each commit. Here, `web` and `api`.
- A template without it is a fixed image, such as a database, pinned with a
  tag other than `latest`. Here, `postgres`. A change of a fixed image in the
  source applies to the previews at once, with no build.
- At least one template contains `{{sha}}`, and exactly one component has
  `expose: true`: it gets the URL of the preview.
- Set `port`, `replicas` and `env` in each component, not in `defaults`.
- A source gives `image` or `defaults.components`, not both.

#### Generated secrets

In the example, the API reads the password of its database, and no one
writes it: `defaults.generatedSecrets` names `postgres-password`, and each
preview gets a value of its own, 32 random letters and digits, as with
`spec.generatedSecrets` of a `PreviewEnvironment` ([databases](../guides/databases.md)).

- The source holds only the name. The value is never in the source, the pull
  request, its comment or the `PreviewEnvironment`: the operator generates it
  in the Secret `generated-secrets` of the preview namespace.
- It is generated once per preview: a new commit keeps it, so the database
  keeps its data. It is deleted with the preview.
- The `env` of a component reads it with `valueFrom.generatedSecret`, which
  must name an entry of `defaults.generatedSecrets`. Names are unique keys
  of a Secret, such as `postgres-password`; at most 16.
- `valueFrom` works only in the `env` of components, not in `defaults.env`.

`buildWorkflow` builds **every** image of a commit before it succeeds: once a
run succeeds on a commit, every component with `{{sha}}` moves to that commit
together, so that the web never runs against the API of another commit. The
[example workflow](../../examples/github-actions/preview.yml) builds two images.

### Which pull requests get a preview

- `trigger: All`: every pull request. Add the label `no-preview` to a pull
  request to stop its preview, remove it to start it again.
- `trigger: Label`: only the pull requests with the label `preview`. Remove
  the label to stop the preview.

Drafts get a preview once they are ready for review.

### Pull requests from forks

Anyone can open a pull request from a fork of a public repository, and its
code is not reviewed.

- `forkPullRequests: Deny`, the default: they get no preview.
- `forkPullRequests: RequireLabel`: they get one once someone with write
  access to the repository adds the label `preview`, whatever the trigger.

**The risk.** The preview runs the code of a stranger on your cluster, with
the network access and the resources the isolation of Vesper gives a
preview ([security model](../security/README.md)). Adding the label means *I read this
code and I accept to run it*. Read it first, the workflow that builds it too.

How the label approves a commit:

- Only the label of someone with the permission write, maintain or admin
  counts. Vesper asks GitHub who added it last; triage can add labels, but
  approves nothing. A label added by someone else deletes the preview.
- The label approves the commits pushed **before** it, never the later ones:
  otherwise the author could push new code once a maintainer approved the
  old one. Vesper compares the time of the label with the creation of the
  run of `buildWorkflow` on the commit, which GitHub sets, unlike the date of
  a commit. When a new commit comes after the label, the preview stays on
  the approved commit, and the comment says so: remove the label and add it
  again to run the new one.
- Forks need `buildWorkflow`: without it, nothing tells when a commit was
  pushed, and no fork gets a preview.
- Do not make `buildWorkflow` run on the `labeled` event: its new run would
  look like a commit pushed after the label, and nothing would be approved.
  Reopening a pull request starts a new run too: add the label again then.

**The image.** On a pull request from a fork, GitHub gives the workflow a
read-only token, and no secrets: the workflow of the [GitHub
guide](../guides/github-integration.md) cannot push the image of a fork. Until Vesper
documents a safe way to build them
([#189](https://github.com/eventide-oss/vesper/issues/189)), use
`RequireLabel` only if your CI already pushes images of forks.

### The defaults

`defaults` sets the previews of the source, with the bounds of a
`PreviewEnvironment`: port 1 to 65535 (8080 by default), 1 to 5 replicas
(1), a TTL from 1m to 168h (24h), and at most 64 environment variables. Each
new commit resets the TTL of a preview, up to 7 days in all.

The environment variables are readable by anyone who can read the source: do
not put secrets in them. Take secrets from
[generated secrets](#generated-secrets) instead.

## One source per repository

Kubernetes cannot refuse two sources for the same repository, since the rule
would span two objects. The integration refuses both, and logs why, rather
than pick one: delete one of them. A repository without a source gets no
preview either, and the log of `vesper-github` says so.

The namespace of a source must exist: `vesper-github` has no right to create
namespaces, and logs the error until an administrator creates it.
