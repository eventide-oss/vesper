# Run a stack in a preview

A pull request often changes more than one service: the frontend and the API
it calls, or the API and the schema of its database. A preview can run all of
them side by side, as components, in the namespace of the preview, so the
change is tried as it will run.

This guide builds the stack of [vesper-demo](https://github.com/eventide-oss/vesper-demo),
which runs on every pull request of that repository:

- `web`: nginx serves the page and passes `/api/` to `api`. It is the only
  component with a URL.
- `api`: a small Go service. It reads `postgres` with a password Vesper
  generates for each preview.
- `postgres`: the official `postgres:17.2` image, not built by the
  repository.

It starts where [Previews from pull requests](github-integration.md) ends: the
GitHub App is installed, and `vesper-github` receives its events. The design
behind it is in [multi-service previews](../architecture/multi-service.md).

## 1. Build an image per component

Vesper never builds code. The build workflow of the repository pushes one
image per component it builds, for each commit, and Vesper deploys them once
the workflow succeeds. Components with a fixed image, such as `postgres`,
need no build.

Start from the [example workflow](../../examples/github-actions/preview.yml)
and list the images in its matrix, one entry per component:

```yaml
matrix:
  include:
    - image: ghcr.io/acme/shop-web
      context: web
    - image: ghcr.io/acme/shop-api
      context: api
```

Each image gets the tag `pr-<number>-<head commit>`. The run succeeds only
once every image is pushed: only then does the preview move to the new
commit, with all its built components together, so the frontend never runs
against the API of another commit.

vesper-demo pushes both images to one package, `ghcr.io/eventide-oss/vesper-demo`,
with the tags `web-pr-<number>-<head commit>` and
`api-pr-<number>-<head commit>`: a new GHCR package starts private, and one
package is made public once. Any tag works, as long as the `PreviewSource`
expects it.

## 2. Describe the stack in the PreviewSource

Give `defaults.components` instead of `image`. This is the source of
vesper-demo:

```yaml
apiVersion: vesper.eventide.dev/v1alpha1
kind: PreviewSource
metadata:
  name: vesper-demo # the previews are named vesper-demo-pr-<number>
spec:
  repository: eventide-oss/vesper-demo
  buildWorkflow: preview.yml
  namespace: previews-demo
  trigger: All
  defaults:
    ttl: 24h
    generatedSecrets:
      - postgres-password
    components:
      - name: web
        image: ghcr.io/eventide-oss/vesper-demo:web-pr-{{number}}-{{sha}}
        port: 8080
        expose: true
      - name: api
        image: ghcr.io/eventide-oss/vesper-demo:api-pr-{{number}}-{{sha}}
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
        runAsUser: 999
        volumes:
          - path: /var/lib/postgresql/data
            sizeLimit: 1Gi
        env:
          - name: PGDATA
            value: /var/lib/postgresql/data/pgdata
          - name: POSTGRES_PASSWORD
            valueFrom:
              generatedSecret: postgres-password
```

- `web` and `api` contain `{{sha}}`: they follow the commits of the pull
  request. `postgres` does not: it is a fixed image, pinned with a tag other
  than `latest`.
- Exactly one component has `expose: true`. It gets the Ingress and the URL
  of the preview.
- `port` is the port the container listens on. Set `port`, `replicas` and
  `env` in each component, not in `defaults`.
- A preview has at most 10 components.

Every field is in the [PreviewSource reference](../reference/preview-sources.md#several-services).

## 3. Let the components find each other

Each component gets a Service named after it, in the namespace of the
preview. A component reaches another by that name and its port, as `api`
reaches `postgres:5432` here, with no address to configure. The frontend of
vesper-demo passes `/api/` to the API the same way:

```nginx
location /api/ {
    proxy_pass http://api:8080;
}
```

Inside the preview, every pod reaches every port of the others. From
outside, only the exposed component can be reached, through its URL. The
network policy of the preview keeps everything else out, other previews
included ([security model](../security/README.md#a-preview-is-isolated-on-the-network)).

## 4. Give the database its password

No one writes the password. `defaults.generatedSecrets` names
`postgres-password`: the operator generates a value for each preview, 32
letters and digits, and keeps it in a Secret of the preview namespace. Both
`api` and `postgres` read it with `valueFrom.generatedSecret`. The value is
never in the source, the pull request or its comment, and a new commit keeps
it.

`runAsUser: 999`, the volume and `PGDATA` let the official image run under
the `restricted` profile of preview namespaces. [Databases in a
preview](databases.md) explains each one, and how to seed test data from an
image.

## 5. Open a pull request

Apply the source, then open a pull request on the repository:

1. The build workflow pushes the images of `web` and `api`.
2. Once it succeeds, the preview starts its three components.
3. The comment on the pull request shows the URL of `web`, and one row per
   component with its state: `Starting` while its pods start, then
   `Ready`, or `Failed` with the reason.
4. Each push builds new images, and the preview moves to them once the
   workflow succeeds. `postgres` keeps running, with its data.

`vesperctl get` shows the same rows, with the reason of a component that is
not ready:

```sh
vesperctl get vesper-demo-pr-4 -n previews-demo
```

```text
Components:
  NAME       IMAGE                                                PORT   EXPOSED   READY   REASON   MESSAGE
  web        ghcr.io/eventide-oss/vesper-demo:web-pr-4-<commit>   8080   yes       yes     <none>   <none>
  api        ghcr.io/eventide-oss/vesper-demo:api-pr-4-<commit>   8080   no        yes     <none>   <none>
  postgres   postgres:17.2                                        5432   no        yes     <none>   <none>
```

A preview is `Ready` when every component is. [Troubleshooting](troubleshooting.md)
lists what each reason means.

## Try a stack without GitHub

`vesperctl create -f` takes the same components from a file, with fixed
images instead of templates, on any cluster where Vesper runs:

```sh
vesperctl create pr-42 -f stack.yaml
```

The file holds the `spec` only: its components, its `ttl` and its
`generatedSecrets` ([CLI reference](../reference/cli.md#from-a-file)).

## What a stack does not do

- **No start order.** The components start together. A component that needs
  another must retry until it answers, as on any Kubernetes cluster: the API
  of vesper-demo connects to the database on the first request, not at
  start.
- **No data that outlives its pod.** The volume of `postgres` is deleted
  with its pod; a new pod starts again from the image.
- **One URL per preview.** Only the exposed component has one. The others
  are reached through it, or inside the preview.
- **One quota per preview.** The components share the quota of the preview
  namespace, 10 pods, 4 CPUs and 4 GiB by default. A large stack may need an
  administrator to raise it.
