<p align="center">
  <img src="docs/images/banner.png" width="100%" alt="Vesper: preview environments that set on time. One isolated namespace per pull request, deleted when its TTL ends.">
</p>

<p align="center">
  <a href="https://github.com/eventide-oss/vesper/actions/workflows/ci.yml"><img src="https://github.com/eventide-oss/vesper/actions/workflows/ci.yml/badge.svg?branch=main" alt="CI"></a>
  <a href="https://github.com/eventide-oss/vesper/releases/latest"><img src="https://img.shields.io/github/v/release/eventide-oss/vesper?sort=semver" alt="Latest release"></a>
  <a href="LICENSE"><img src="https://img.shields.io/badge/license-Apache--2.0-blue" alt="License: Apache-2.0"></a>
  <a href="go.mod"><img src="https://img.shields.io/github/go-mod/go-version/eventide-oss/vesper" alt="Go version"></a>
</p>

Vesper gives each pull request its own preview environment on Kubernetes: a
running copy of your application at that version, with its own URL, isolated
from the others. The pull request drives it: the preview opens with it,
follows each push, and is deleted when it closes or when its time to live
(TTL) ends. A preview can run the whole stack, such as a frontend, an API and
a database seeded with test data, and a comment on the pull request gives its
URL and the state of each component.

<p align="center">
  <picture>
    <source media="(prefers-color-scheme: dark)" srcset="docs/images/pr-comment-dark.png">
    <img src="docs/images/pr-comment-light.png" width="100%" alt="The comment of Vesper on a pull request of vesper-demo: your preview is ready, with a Ready pill; the URL of the preview; commit 48dbef3, expiring 2026-12-11 09:45 UTC; and three components, web, api and postgres, each Ready.">
  </picture>
</p>

Vesper is an operator that runs in your cluster, a GitHub App, and a CLI,
`vesperctl`.

**[Quickstart](docs/get-started/quickstart.md)** · **[Documentation](https://vesperctl.dvmnthonyy.me/)** ·
**[Security model](docs/security/README.md)** · **[Contributing](CONTRIBUTING.md)**

## How it works

```text
pull request ──► your CI builds the images of the commit
     │                        │
     │ webhook                │ webhook: the run succeeded
     ▼                        ▼
               vesper-github (in your cluster)
     finds the PreviewSource of the repository, writes a PreviewEnvironment
                              │
                              ▼
     the operator runs the preview in a namespace of its own,
     and the pull request gets a deployment and a comment with the URL
```

Vesper does not build images: your CI builds them, and a `PreviewSource` says
which images make a preview of the repository. Each preview then lives as
below, whether a pull request or `vesperctl` created it:

<p align="center">
  <img src="docs/images/lifecycle.png" width="100%" alt="The life of a preview in four steps. 1, you ask for a preview: a PreviewEnvironment names an image, a port and a TTL; phase Pending. 2, Vesper runs it, isolated, in a namespace of its own with a Deployment, a Service, a quota and a default-deny NetworkPolicy; once the pods run, it is Ready with its URL. 3, its TTL runs out, 24 hours by default, from 1 minute to 7 days, and vesperctl extend buys time; phase Expired. 4, nothing is left: Vesper deletes the namespace and everything in it, and a finalizer makes sure the cleanup runs.">
</p>

The [architecture](docs/architecture/README.md) goes through it step by step.
[vesper-demo](https://github.com/eventide-oss/vesper-demo) shows it live: each
of its pull requests gets a web, an API and a PostgreSQL in one preview.

## Quickstart

On a local [kind](https://kind.sigs.k8s.io/) cluster, without GitHub:

```sh
kind create cluster --name vesper
kubectl apply -f https://github.com/eventide-oss/vesper/releases/latest/download/install.yaml
kubectl -n vesper-system rollout status deploy/vesper-controller-manager

# install vesperctl from the release: see the quickstart, step 3
vesperctl create demo --image nginxinc/nginx-unprivileged:1.27-alpine --port 8080 --ttl 2h
vesperctl get demo      # phase, URL, expiry, conditions and events
```

The [quickstart](docs/get-started/quickstart.md) walks through it, from installing
`vesperctl` to opening the preview in a browser, in about ten minutes. Then:

- [Try Vesper on a server](docs/get-started/try-on-a-server.md), with k3s, a
  domain and HTTPS;
- [Previews from pull requests](docs/guides/github-integration.md): connect
  the cluster to GitHub, and a repository to Vesper;
- [Run a stack in a preview](docs/guides/multi-service.md): several
  components and a database per pull request.

## Why Vesper

Before a pull request is merged, people want to see the change running. A
shared staging environment gets crowded, and running the branch on a laptop is
not open to everyone. A preview per pull request solves both, as long as it is
isolated and does not stay forever.

- **Driven by the pull request.** A preview opens with the pull request,
  moves to each new commit once its images are built, and closes with it. The
  label `no-preview` stops it. Pull requests from forks get no preview by
  default, or only once a maintainer approves them with a label.
- **The whole stack.** Up to 10 components per preview, which find each other
  by name. A database gets a password generated for each preview, never
  written in Git, and can be seeded with test data.
- **Isolated by default.** Each preview gets a namespace with the restricted
  Pod Security profile, a ResourceQuota, a LimitRange and a default-deny
  NetworkPolicy, tested with Calico and Cilium. A namespace is a soft
  boundary, though: the [security model](docs/security/README.md) says what
  Vesper protects against, and what it does not.
- **Gone on time.** A TTL from 1 minute to 7 days, reset by each new commit;
  when it ends, the namespace and everything in it is deleted. No orphans.
- **Easy to follow.** The comment on the pull request shows the state of each
  component. `vesperctl list` and `vesperctl get` show the phase, the URL, the
  expiry, the conditions and the events. Prometheus metrics included.
- **Verifiable.** Releases ship checksums and build provenance attestations;
  the image runs as a non-root user and is pinned by digest.

## Documentation

- [Quickstart](docs/get-started/quickstart.md), on kind, and [Try Vesper on a server](docs/get-started/try-on-a-server.md),
  with k3s, a domain and HTTPS
- [Previews from pull requests](docs/guides/github-integration.md) and
  [Run a stack in a preview](docs/guides/multi-service.md): a frontend, an
  API and a database per pull request
- [Cheat sheet](docs/reference/cheatsheet.md): the everyday commands
- [vesperctl reference](docs/reference/cli.md) and [CRD reference](docs/reference/crd.md)
- [Architecture](docs/architecture/README.md) and its [design pages](docs/architecture/README.md#design-pages)
- [Vesper, Argo CD and Flux](docs/compare/argo-cd-and-flux.md): how Vesper compares, and
  when to choose which
- [Security model](docs/security/README.md) and [metrics](docs/reference/metrics.md)
- [Development](docs/project/development.md): build and run Vesper from source

All the guides are listed in [docs/](docs/README.md), and published on the
[documentation site](https://vesperctl.dvmnthonyy.me/).

## Where we're going

Vesper does not try to deploy more than Argo CD or Flux. It aims to be the
best place to run code that nobody has reviewed yet: safe, complete, cheap,
and useful to the reviewer. Each milestone starts with a design page:

- **v0.4, cost of previews.** An idle preview sleeps and wakes on the first
  request, a repository has a bounded number of previews, and what each
  preview uses is reported by pull request.
  ([milestone](https://github.com/eventide-oss/vesper/milestone/9))
- **v0.5, forges and sources.** Merge requests of GitLab, previews deployed
  from a Helm chart or a kustomize directory, and the Gateway API.
  ([milestone](https://github.com/eventide-oss/vesper/milestone/10))
- **v0.6, tested previews.** Tests run against a preview once it is Ready and
  report on the pull request, and `vesperctl` reaches its logs and opens it.
  ([milestone](https://github.com/eventide-oss/vesper/milestone/11))
- **v0.7, stronger isolation.** Isolation beyond the namespace for code
  nobody reviewed: a sandboxed runtime, an allowlist of the hosts a preview
  may reach, and verified image signatures.
  ([milestone](https://github.com/eventide-oss/vesper/milestone/12))
- **v1.0, a stable API.** `v1beta1` with conversion, upgrades that keep
  running previews, and a Helm chart.
  ([milestone](https://github.com/eventide-oss/vesper/milestone/13))

These are plans, not promises: their order and content may change.

## Status

[v0.3.0](https://github.com/eventide-oss/vesper/releases/tag/v0.3.0) runs
previews of whole stacks from pull requests on GitHub. The API is `v1alpha1`
and may change before v1.0: read the notes of each release before you
upgrade. Every release is listed in [Releases](https://github.com/eventide-oss/vesper/releases).

## Contributing

Contributions are welcome. Read [CONTRIBUTING.md](CONTRIBUTING.md) first, and
pick one of the [good first issues](https://github.com/eventide-oss/vesper/labels/good%20first%20issue).
The project follows a [Code of Conduct](CODE_OF_CONDUCT.md) and a simple
[governance](GOVERNANCE.md). Every change starts from an issue and ends in a
small pull request that follows [the template](.github/PULL_REQUEST_TEMPLATE.md).
AI agents also read [AGENTS.md](AGENTS.md).

If Vesper is useful to you, a star helps others find it.

## License

[Apache-2.0](LICENSE). The name and the logo of Vesper are described in the
[brand guide](docs/project/brand.md).
