# GitHub integration

Vesper gives each pull request its preview by itself: when it opens, when a
commit is pushed, and until it closes. This page explains the two pieces
that do it, a GitHub App and the `vesper-github` component, why the
description of a preview lives in the cluster rather than in the repository,
and how pull requests from forks are kept out until someone approves them.
The [guide](../guides/github-integration.md) sets it up step by step.

## The problem

- **Vesper never builds code.** The CI of each project builds the images of a
  pull request; Vesper runs them, once they exist.
- **The code may live elsewhere**, in another organization than the cluster,
  and may be private.
- **The API server of the cluster stays closed to the Internet.**
- **The operator has narrow rights.** Whatever faces the Internet must not
  widen them.
- **A pull request is untrusted input**: its branch, its title and its code
  come from its author, who may be a stranger when it comes from a fork.

## The decision

### A GitHub App for the identity, `vesper-github` for the work

```mermaid
flowchart LR
    gh([GitHub]) -->|webhook, signed| ing[Ingress<br/>hooks.domain]
    ing --> vg[vesper-github]
    vg -->|PreviewEnvironment| op[operator]
    vg -->|comment, Deployment status| gh
```

- **The GitHub App** ("Vesper Preview", for example) is an identity
  registered on GitHub: a name, permissions, a private key, and the address
  where GitHub sends its webhooks. It runs no code. The owner of a repository
  installs it on chosen repositories; Vesper then gets **installation
  tokens** that last one hour and cover those repositories only.

  | Permission | Access | Why |
  | --- | --- | --- |
  | Metadata | read | required by GitHub for every App |
  | Pull requests | write | read pull requests and their labels; write the comment |
  | Deployments | write | show "View deployment" on the pull request |
  | Actions | read | know when the image of a commit is built (`workflow_run`) |

- **`vesper-github`** is the program that does the work, run as its own
  Deployment in `vesper-system`, from the same image and release as the
  operator. It is **the only part of Vesper that faces the Internet**. It
  checks the signature of every webhook (HMAC SHA-256, compared in constant
  time) before parsing it, turns a pull request into a `PreviewEnvironment`,
  reports the state of the preview back to the pull request, and every 10
  minutes resyncs the open pull requests of each repository, to fix what a
  lost webhook missed.

  Its rights are the smallest that do this: create, update and delete
  `PreviewEnvironment` objects, and read `PreviewSource` objects. It creates
  no namespace and touches no Deployment; the operator does that, with every
  check of a preview, and knows nothing of GitHub. The private key and the
  webhook secret are mounted as files in its pod, and it has no right to read
  Secrets through the API.

A release of Vesper changes `vesper-github`, a new image; the App on GitHub
stays the same.

### The description of a preview lives in the cluster

A repository gets previews only once an administrator of the cluster allows
it with a **`PreviewSource`**: which repository, which images (as templates
with `{{number}}` and `{{sha}}`), which build workflow to wait for, which
namespace, and the defaults of its previews, including a whole stack
([multi-service previews](multi-service.md)).

The `PreviewSource` is a right, not only a configuration, so it lives in the
cluster and not in the repository. The repository is written by the authors
of pull requests; if the stack were described there, any pull request could
change it: add an image, expose the database, read a generated password from
another component. A pull request controls one thing, the code of its images,
and Vesper runs them in a frame the administrator set.

Adding a service to a stack takes two steps: the team adds its code and its
build to the repository, and asks the administrator to update the
`PreviewSource`, usually as a pull request on the repository of the cluster
configuration, applied by Argo CD or Flux.

### From events to previews

| Event | Effect |
| --- | --- |
| a pull request opens, reopens, or is ready for review | create the preview once the images of the head commit are built |
| a new commit is pushed | wait for its images, then move the preview to them |
| the build workflow succeeds on the head commit | create or update the preview with those images |
| a label `preview` or `no-preview` changes | start or stop the preview |
| the pull request closes, merged or not | delete the preview |

- **Nothing is deployed before it is built.** With a `buildWorkflow`, Vesper
  waits for its successful run on the head commit; a failed run is reported
  on the pull request and changes nothing.
- **Every pull request gets a preview by default** (`trigger: All`); the
  label `no-preview` stops one. With `trigger: Label`, only pull requests
  with the label `preview` get one.
- **The TTL follows the activity**: each new commit resets it, so a forgotten
  pull request loses its preview even if it stays open
  ([lifecycle](lifecycle.md)).
- **Names come from the administrator**: a preview is named
  `<source>-pr-<number>`. A branch name or a title never goes into a name, a
  label, an image or a command.

### Reporting on the pull request

- **A GitHub Deployment** per head commit: in progress while Pending, success
  with the URL when Ready, failure with the reason, inactive when deleted.
  GitHub shows "View deployment" on the pull request.
- **One comment**, written once and then edited: a heading with the state
  and its phase pill, the URL on its own line, the commit and the expiry, the
  state of each component of a stack with the message of a failure folded
  under it, and how to stop the preview with a label. The pills are SVG images
  served by the docs site (`site/public/badges`), in the light and the dark
  theme of GitHub; their alternative text names the state, so the comment
  reads without them. Text from the cluster is escaped.

### Pull requests from forks

A pull request from a fork runs code from anyone. With `forkPullRequests:
Deny`, the default, it gets no preview. With `RequireLabel`, it gets one only
once someone with write access to the repository adds the label `preview`:

- who added the label is read from the API, not from the payload of the
  event, and their permission is checked;
- the label approves only the commits pushed before it. A later commit waits,
  while the preview stays on the approved one, until the label is added
  again; otherwise an author could push new code once a maintainer approved
  the old one.

### Threats and answers

| Threat | Answer |
| --- | --- |
| A forged webhook creates or deletes previews | signature checked in constant time before parsing; handling is idempotent, so a replayed delivery changes nothing |
| The public endpoint is flooded | size limit and timeouts; rejected requests are cheap; the endpoint has no right beyond previews |
| A stranger runs code through a fork | forks denied by default; with `RequireLabel`, only someone with write access approves, and only the commits pushed before |
| Any installation of the App runs code on the cluster | only repositories with a `PreviewSource` get previews |
| Pull request data is crafted | never used in names, labels, images or commands |
| A token leaks | installation tokens last one hour and cover the installed repositories only; the key and the secret are mounted in one pod, never logged |
| `vesper-github` is compromised | it can only change previews, each still bound by the checks of the operator |

### Scale targets

At least 50 repositories and 500 open pull requests on one cluster; a preview
created within 10 seconds of the event that makes its images ready; less than
10% of the API quota of an installation, mostly the resync, which makes one
request per repository.

## The alternatives

**The operator receives the webhooks itself.** One component less, but the
only part of Vesper on the Internet would hold every right of the operator,
and the operator would have to know GitHub, then GitLab.

**A personal access token or an OAuth App.** Simpler for one person, but a
personal token acts as its owner, on every repository they can reach, until
someone revokes it. An App has its own identity, chosen permissions, tokens
of one hour, and installations per repository.

**Polling the GitHub API instead of webhooks**, as the pull request
generators of Argo CD and Flux do by default. No public endpoint, but a
preview waits for the next poll, and polling many repositories spends the
quota. Vesper polls only to resync, every 10 minutes.

**The CI of each project calls Vesper** with a kubeconfig or a token. No App
to install, but every repository would hold credentials of the cluster, and
fork pull requests would need them too.

**Deploy as soon as the pull request event arrives**, and let the kubelet
retry until the image exists. A preview would sit in `ImagePullBackOff`, or
run the previous commit, while CI builds.

**A hosted relay outside the cluster.** No public endpoint in the cluster,
but Vesper would depend on a third party that sees every event of every
repository.

**The stack described in the repository**, as a file read on each pull
request. Convenient, but the pull request could change its own frame, as
described above.

## The consequences

- Vesper has a second program, `vesper-github`, with its Deployment, Ingress,
  RBAC and metrics, and a cluster-scoped resource, `PreviewSource`. An
  installation without the integration runs as before.
- An administrator creates the App once, stores its key and webhook secret in
  a Secret, and exposes a webhook host through the ingress controller.
- The webhook endpoint parses data from the Internet: it has tests with
  forged and signed payloads, and metrics of received, rejected and handled
  deliveries.
- GitHub holds the history of each preview (its Deployments); the cluster
  keeps no state of its own about pull requests.
- GitLab would add a second translator; the operator would not change.

## Decision log

| Date | Change | Reference |
| --- | --- | --- |
| 2026-11-12 | A GitHub App and a separate `vesper-github` component (ADR-0007) | #173 |
| 2026-11-12 | `PreviewSource` allows a repository and sets its defaults | #174 |
| 2026-11-12 | Webhook deliveries authenticated by signature | #175 |
| 2026-11-13 | Pull requests turned into previews; a new commit resets the TTL | #178, #179 |
| 2026-11-13 | The Deployment and the comment of a preview | #180, #181 |
| 2026-11-13 | A running build is checked again every 30 seconds | #185 |
| 2026-11-15 | Forks need the label `preview` from someone with write access | #190 |
| 2026-12-09 | An image template per component, and generated secrets in a source | #242, #249 |
| 2026-12-10 | A comment led by the state of the preview, with a phase pill | #261 |
