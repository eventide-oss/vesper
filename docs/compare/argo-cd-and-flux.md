# Vesper, Argo CD and Flux

Argo CD and Flux, the two GitOps tools of the CNCF, can already create an
environment for each pull request. People who run one of them ask why Vesper
exists. This page answers it: what each tool does for pull requests, what
Vesper does differently, what it does not do, and when to choose which.

In short: Argo CD and Flux deploy what your manifests describe, for each pull
request, and trust it. Vesper treats the code of a pull request as hostile,
and gives each preview an isolated, bounded and expiring environment by
default. They work together: Argo CD or Flux can install and upgrade Vesper.

## Argo CD

An [ApplicationSet with the Pull Request generator](https://argo-cd.readthedocs.io/en/stable/operator-manual/applicationset/Generators-Pull-Request/)
asks the API of the forge (GitHub, GitLab, Gitea, Bitbucket, Azure DevOps)
for the open pull requests of a repository, and generates an Argo CD
Application for each, from a template. The template receives the number of
the pull request, its branch and its head commit, among others.

- It polls the forge every 30 minutes by default (`requeueAfterSeconds`), or
  reacts to the webhooks of the forge, sent to the ApplicationSet controller.
- Filters select the pull requests: by labels, by branch, by title.
- When a pull request no longer matches the filters, its Application is
  removed; with the resources finalizer, which Argo CD adds by default,
  [deleting the Application deletes what it deployed](https://argo-cd.readthedocs.io/en/stable/operator-manual/applicationset/Application-Deletion/).
- The Application deploys anything Argo CD can: manifests, Helm charts,
  kustomize, from any repository, and keeps them in sync with Git.

## Flux

The [Flux Operator](https://fluxoperator.dev/docs/resourcesets/github-pull-requests/),
an extension of Flux, adds two resources. A `ResourceSetInputProvider` of type
`GitHubPullRequest` lists the open pull requests of a repository, and a
`ResourceSet` renders a set of resources for each, typically a `GitRepository`
and a `HelmRelease`, from the number, the branch and the head commit of the
pull request.

- It polls GitHub on an interval, or reacts to a webhook through a Flux
  `Receiver`.
- Labels select the pull requests (`filter.labels`), and can pause one
  (`skip.labels`). Previews are often opt-in: a team adds a label to the pull
  requests that need one.
- The ResourceSet [deletes the resources it no longer renders](https://fluxoperator.dev/docs/crd/resourceset/):
  when a pull request is merged, closed or loses its label, its environment
  goes.
- Like Argo CD, it deploys anything Flux can, and keeps it in sync with Git.

## What Vesper does differently

Argo CD and Flux deploy what the template describes: isolation, limits and
cleanup are what the team writes into it. Vesper starts from the other end:
a preview runs unreviewed code, and its safety does not depend on each
template.

- **Isolated by default.** Each preview gets a namespace of its own with the
  `restricted` Pod Security profile, a ResourceQuota, a LimitRange and a
  default-deny NetworkPolicy, which also blocks the API server and the
  kubelets through the addresses of the nodes, a path that hand-written
  policies often miss. It is verified with kindnet, Calico and Cilium. The
  [security model](../security/README.md#vesper-against-untrusted-code) puts
  each risk next to what Argo CD and Flux do by default.
- **The pull request does not choose what runs.** The stack of a preview is
  described in a `PreviewSource`, by an administrator of the cluster; a pull
  request only brings the images its CI built. With a chart in the repository
  of the pull request, the pull request can change its own deployment.
- **Forks behind a maintainer.** A pull request from a fork gets no preview,
  or one only once someone with write access adds a label, which approves the
  commits pushed before it and no later one.
- **Gone on time.** Each commit resets the TTL of a preview, at most 7 days:
  an active pull request keeps its preview, a forgotten one loses it even if
  it stays open. Neither the Pull Request generator of Argo CD nor the
  ResourceSet of Flux has a time to live of its own.
- **A whole stack, without a chart.** A preview runs up to 10 components,
  such as a frontend, an API and its own PostgreSQL, with passwords generated
  per preview and never written in Git
  ([multi-service previews](../architecture/multi-service.md)).
- **No polling to scale.** Webhooks drive each preview on its own, with a
  resync every 10 minutes as a safety net; there is no repository of manifests
  to sync per pull request.
- **No GitOps setup to start.** `vesperctl create` runs a preview from an
  image, or from a file for a stack.

## What Vesper does not do

- **Any manifest.** A preview runs Deployments and Services that Vesper
  renders itself. Argo CD and Flux deploy a whole application, with its Helm
  chart, its operators and its cloud resources. A Helm mode would mean
  trusting the chart of a pull request; [multi-service previews](../architecture/multi-service.md#the-alternatives)
  explains the layers it would need.
- **Persistent data.** A database of a preview starts again from its image
  when its pod restarts.
- **Continuous sync from Git.** Argo CD and Flux keep the cluster in line with
  Git and detect drift. Vesper restores the objects of a preview that someone
  changes, but there is no Git behind them.
- **Forges other than GitHub**, today.
- **Hard isolation.** A namespace is a soft boundary. A virtual machine or a
  cluster per preview remains the answer for code you cannot afford to trust
  even within these limits.

## What teams report

The first feedback on Vesper came from teams that run previews with these
tools. As experience, not as a benchmark:

- A team on the Argo CD Pull Request generator gets the isolation of its
  production manifests, a separate database through the generator, and
  cleanup when the pull request closes. What it misses is a TTL for pull
  requests that stay open; charging teams for their resources makes them
  close them.
- Another team dropped Argo CD for ephemeral environments, because of the
  sync and of the management of many repositories at scale, and keeps it for
  production and staging.
- A team on Flux uses the ResourceSet with the GitHub pull request provider,
  with previews opt-in by label, and is happy with it.

## When to choose which

- **Your pull requests come from people you trust, and your application is a
  Helm chart with operators or cloud resources:** the pull request generators
  of Argo CD or Flux are probably the right tool. Write the isolation and the
  limits into the template, and plan for pull requests that stay open.
- **Pull requests may come from people you do not know, or you want
  isolation, limits and expiry without writing them into each template:**
  Vesper.
- **Both:** let Argo CD or Flux install and upgrade Vesper itself, and keep
  the `PreviewSource` objects in the same repository
  ([Install with Flux or Argo CD](../guides/gitops.md)). Vesper runs the
  previews; Argo CD or Flux run production.

## At a glance

| | Argo CD | Flux | Vesper |
| --- | --- | --- | --- |
| Environment per pull request | yes, ApplicationSet | yes, Flux Operator ResourceSet | yes, GitHub App |
| Opt-in or opt-out by label | yes | yes | yes |
| Cleanup when the pull request closes | yes | yes | yes |
| Time to live | no | no | yes, reset by each commit, at most 7 days |
| Isolation by default | what the template says | what the template says | namespace, Pod Security, quota, NetworkPolicy |
| Pull requests from forks | to filter yourself | to filter yourself | denied, or approved by a maintainer's label |
| What it runs | any manifests, Helm, kustomize | any manifests, Helm | up to 10 components per preview |
| Who describes the deployment | the template, often in the repository | the template, often in the repository | an administrator, in a `PreviewSource` |
| Needs a GitOps repository | yes | yes | no |
| Continuous sync from Git | yes | yes | no |

The facts on Argo CD and Flux come from their documentation, linked above, in
December 2026. If one is out of date, open an issue.
