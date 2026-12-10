# Multi-service previews

Most applications need more than one service to be tested end to end: an API
behind the frontend, a database with test data, sometimes a cache or a
worker. Vesper describes a preview as a **list of components** that it runs
itself, with the same guarantees as a preview of one image. This page
explains why it runs them itself, rather than rendering a Helm chart, and
what follows from that.

## The problem

- **The code of a preview is not reviewed**, and may come from a fork.
  Whatever describes a stack must not let that code leave the namespace of
  the preview: no cluster-wide object, no host access, no new public
  endpoint. That is what Vesper promises, and it must hold with several
  services ([isolation](isolation.md)).
- **Vesper never builds code.** The CI of a project builds and pushes the
  images; Vesper runs them.
- **The namespace enforces the `restricted` Pod Security profile**, and many
  database images start as root.
- **Previews are short-lived and cheap**: they live hours or days, many times
  a day.
- **A preview may not reach a private service of the cluster**, so it cannot
  borrow a shared database: it needs its own.

## The decision

`spec.components` lists the services of a preview, in a `PreviewEnvironment`
and in the defaults of a `PreviewSource`. Vesper renders each component into
objects it controls: one Deployment and one Service per component, named
after it, at most 10 components.

```yaml
spec:
  ttl: 48h
  generatedSecrets: [postgres-password]
  components:
    - name: web
      image: ghcr.io/acme/web:pr-42-1a2b3c4
      port: 3000
      expose: true
    - name: api
      image: ghcr.io/acme/api:pr-42-1a2b3c4
      port: 8080
      env:
        - name: DATABASE_PASSWORD
          valueFrom: {generatedSecret: postgres-password}
    - name: postgres
      image: postgres:17.2
      port: 5432
      runAsUser: 999
      volumes: [{path: /var/lib/postgresql/data, sizeLimit: 1Gi}]
      env:
        - name: POSTGRES_PASSWORD
          valueFrom: {generatedSecret: postgres-password}
```

- **Discovery by name.** A component reaches another by the name of its
  Service: `http://api:8080`, `postgres:5432`. No configuration, no service
  mesh.
- **One public entry.** Exactly one component has `expose: true`: it gets the
  Ingress and the URL, and only its pods can be reached from outside the
  preview. Inside the preview, every pod reaches every port of the others.
- **Databases run as components.** `runAsUser` starts an image as its own
  user, such as 999 for the official `postgres` image, so it runs under the
  `restricted` profile; it can never be 0. `volumes` gives it an `emptyDir`,
  a directory created empty with the pod and deleted with it, bounded by
  `sizeLimit`, with at most 5Gi per preview.
- **Seed data comes in an image.** The CI builds an image `FROM postgres` with
  its SQL files, as it builds the application. Vesper adds no seeding
  mechanism.
- **Secrets are generated, never written.** `generatedSecrets` names values
  that the operator generates once per preview, 32 random letters and digits,
  and keeps in a Secret of the preview namespace. Components read them with
  `valueFrom.generatedSecret`. No value appears in the spec, in Git, in the
  pull request or its comment, and it dies with the preview. A
  `PreviewSource` declares them too.
- **Readiness.** A preview is `Ready` when every component is available.
  `status.components` reports each one with its state and the reason when it
  is not ready (image not found, crash loop, rollout stuck). `vesperctl get`
  and the comment on the pull request show the same list.
- **From pull requests**, each component of a `PreviewSource` has its own
  image template. A template with `{{sha}}` follows the commits of the pull
  request; one without it is a fixed image, such as a database. The build
  workflow pushes every image of a commit before it succeeds, and the preview
  moves all its `{{sha}}` components to the new commit together, so the
  frontend never runs against the API of another commit.
- **One image stays one field.** `image`, `port`, `replicas` and `env` still
  work and mean one exposed component named `app`; existing previews keep
  their object names. A CEL rule of the CRD rejects a spec that mixes both.

## The alternatives

**Render a Helm chart or a kustomize directory per preview**, as Argo CD and
Flux do. Teams would reuse their charts. But a chart can create any object: a
`ClusterRole`, a pod with `hostPath` or `privileged`, a `LoadBalancer` that
opens a public address and costs money, a `CronJob` that outlives the
preview. Vesper would need the rights to create all of them, on behalf of a
chart that the pull request itself can change. It would lose the one thing
that sets it apart. Teams that want Helm per pull request are well served by
Argo CD and Flux ([comparison](../compare/argo-cd-and-flux.md)).

Charts stay possible later as an opt-in mode, with layers so that no single
one has to hold: the chart read from the reviewed default branch or a signed
OCI artifact, rendered by Vesper without cluster access, filtered by a closed
list of kinds, applied with a ServiceAccount limited to the preview
namespace, and checked again at admission by a `ValidatingAdmissionPolicy`.

**A separate `PreviewTemplate` resource**, shared by the previews of a
repository. The defaults of a `PreviewSource` already play that role for pull
requests; a second resource would add a lookup, a lifecycle and RBAC for
little gain.

**A database operator such as CloudNativePG**, or a StatefulSet with a
persistent volume. Data would survive a restart, but Vesper would require an
operator and its rights, and a volume per preview costs money and must be
cleaned up. For an environment that lives hours, an `emptyDir` is enough.

**Seed data from a ConfigMap** copied by Vesper. A ConfigMap holds at most
1 MiB, the operator would read ConfigMaps in other namespaces, and an image
already does it.

**No generated secrets**: a fixed password in `env`, or a database that
trusts every connection. Passwords would end up in specs, in Git and in the
configuration copied to staging.

## The consequences

- One pull request can be tried end to end, with its own database, and
  nothing it runs reaches another preview or the cluster
  ([Run a stack in a preview](../guides/multi-service.md)).
- **The operator writes Secrets.** It has `get`, `create`, `update` and
  `delete` on Secrets in every namespace, because a ClusterRole cannot be
  limited to the namespaces it labels. It never lists or watches them, so no
  Secret of the cluster enters its cache, and it only names Secrets in the
  namespaces of its previews. It is the largest right Vesper holds besides
  creating namespaces ([security model](../security/README.md)).
- **Data does not survive a restart of its pod**: the database starts again
  from its image. Persistent volumes per component belong to the cost
  milestone, with the sleep and wake of previews.
- **There is no start order.** A component that starts before the database
  must retry its connections, as on any Kubernetes cluster.
- Images that must start as root, or write outside their volumes, cannot run;
  `runAsUser` and `volumes` cover PostgreSQL, MySQL and Redis.
- A stack uses more of the quota of its preview (10 pods, 4 CPUs and 4 GiB by
  default). Administrators may need to raise it.

## Decision log

| Date | Change | Reference |
| --- | --- | --- |
| 2026-11-23 | A preview is a list of components that Vesper runs itself (ADR-0008) | #218 |
| 2026-11-23 | `spec.components`, with the single-image fields as a shorthand | #230 |
| 2026-11-25 | A Deployment and a Service per component | #231 |
| 2026-12-01 | Only the exposed component is reachable from outside | #232 |
| 2026-12-08 | `runAsUser` and `emptyDir` volumes for databases | #237 |
| 2026-12-09 | Generated secrets, in previews and in sources | #243, #249 |
| 2026-12-09 | The state of each component in the status and the comment | #246 |
| 2026-12-09 | An image template per component in a `PreviewSource` | #242 |
| 2026-12-09 | `vesperctl create -f` and the components in `get` and `list` | #248 |
