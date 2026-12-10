# Documentation

Vesper gives each pull request its own preview on Kubernetes: a running copy
of the application, with its own URL, isolated from the rest of the cluster,
and deleted when its time to live ends. The docs follow the path of a reader,
from a first preview to the design of the operator.

## Get started

- [Quickstart](get-started/quickstart.md): run Vesper on kind in ten minutes,
  from a release.
- [Try Vesper on a server](get-started/try-on-a-server.md): k3s on a VPS, a
  wildcard DNS record and HTTPS with cert-manager, step by step.

## Guides

- [Previews from pull requests](guides/github-integration.md): the GitHub
  integration, from the GitHub App to a preview on each pull request, with
  [an example workflow](../examples/github-actions/preview.yml).
- [Run a stack in a preview](guides/multi-service.md): a frontend, an API
  and a database in one preview, from the build workflow to the pull
  request, as in vesper-demo.
- [Databases in a preview](guides/databases.md): run a database as a
  component, with its user, a volume and seed data from its image.
- [Pull private images](guides/private-images.md): a read-only pull Secret
  that the operator copies into each preview, out of reach of its code.
- [Install with Flux or Argo CD](guides/gitops.md): keep Vesper and its
  `PreviewSource` objects in Git, and get each release as a pull request
  from Renovate.
- [Troubleshooting](guides/troubleshooting.md): what each phase and reason
  means, the commands that show the cause, and the usual fix.

## Security

- [Security model](security/README.md): the risks of running unreviewed
  code, what Vesper enforces against each, what it protects against, its
  known limits, and a hardening checklist.

## Architecture

- [Architecture](architecture/README.md): the pieces of Vesper, a
  reconciliation step by step, and the life of a preview.
- Design pages, one per theme, each with the problem, the decision, the
  alternatives, the consequences and a decision log:
  [isolation](architecture/isolation.md),
  [lifecycle and TTL](architecture/lifecycle.md),
  [multi-service previews](architecture/multi-service.md),
  [GitHub integration](architecture/github-integration.md),
  [HTTPS for previews](architecture/https.md),
  [private images](architecture/private-images.md) and
  [implementation](architecture/implementation.md).

## Compare

- [Vesper, Argo CD and Flux](compare/argo-cd-and-flux.md): how Vesper compares
  with the pull request previews of GitOps tools, and when to choose which.

## Reference

- [vesperctl](reference/cli.md): commands, output formats, exit codes and
  error messages.
- [Cheat sheet](reference/cheatsheet.md): the everyday commands, by task,
  with what each flag does.
- [CRD reference](reference/crd.md): every field of `PreviewEnvironment` and
  `PreviewSource`, generated from the Go types (`make docs-reference`).
- [Allow a repository](reference/preview-sources.md): the `PreviewSource` of
  a repository, and the stack it describes.
- [Metrics](reference/metrics.md): the Prometheus metrics of the operator,
  and how to read them.

## Project

- [Development](project/development.md): tools, the local kind cluster, and
  the documentation site.
- [Releasing](project/release.md): how to cut a release, and how to verify
  one.
- [Brand](project/brand.md): the logo, the colors, the colors of the phases
  and the rules of use.
- [Archive](project/archive/): the acceptance run of v0.1 and the learning
  journal, kept on GitHub.
