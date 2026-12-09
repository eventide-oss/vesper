# Install with Flux or Argo CD

Vesper runs previews; it does not have to be installed by hand. This guide
keeps the installation of Vesper in a Git repository, applied by Flux or by
Argo CD, and has Renovate propose each new release as a pull request. You
decide when an upgrade reaches the cluster, by merging it.

It assumes Vesper is installed with kustomize overlays, as in the
[quickstart](../get-started/quickstart.md#configure-the-operator) and the
[GitHub integration guide](github-integration.md#a5-install-vesper-github).

## The repository

A private repository, for example `acme/cluster-config`, holds what an
administrator of the cluster decides:

```
cluster-config/
├── vesper/
│   ├── operator/kustomization.yaml       # install.yaml of a release, with your flags
│   ├── github/kustomization.yaml         # install-github.yaml, with your webhook host
│   └── sources/                          # the PreviewSource of each repository
│       ├── kustomization.yaml
│       └── vesper-demo.yaml
└── renovate.json
```

`vesper/operator/kustomization.yaml` and `vesper/github/kustomization.yaml`
are the overlays of the guides above: each names a release in its URL, such
as `https://github.com/eventide-oss/vesper/releases/download/v0.3.0/install.yaml`.
The two must name the same version.

**Secrets stay out of Git.** The Secret `vesper-github` (the private key of the
GitHub App and the webhook secret) is created once with `kubectl`, as in the
guide, and none of these files names its values. If you want it in Git, encrypt
it first, with SOPS or Sealed Secrets.

**`PreviewSource` objects live here, not in the repositories they allow.** A
`PreviewSource` is a right over the cluster: which repository may run code,
which images, which stack. A team that adds a service to its stack builds its
image in its own repository, then opens a pull request on this one to change
its `PreviewSource`. A `CODEOWNERS` entry on `vesper/sources/` makes an
administrator review it ([why](../architecture/github-integration.md#the-description-of-a-preview-lives-in-the-cluster)).

## With Flux

[Bootstrap Flux](https://fluxcd.io/flux/installation/bootstrap/github/) on
the repository. It installs Flux in the cluster, with a read-only deploy key
on the repository, and writes its own configuration in `clusters/<name>/`:

```sh
flux check --pre
flux bootstrap github --owner=acme --repository=cluster-config \
  --private --path=clusters/production
```

Then add `clusters/production/vesper.yaml`, three Flux `Kustomization`
objects, applied in order:

```yaml
apiVersion: kustomize.toolkit.fluxcd.io/v1
kind: Kustomization
metadata:
  name: vesper-operator
  namespace: flux-system
spec:
  interval: 10m
  path: ./vesper/operator
  prune: true
  wait: true
  sourceRef:
    kind: GitRepository
    name: flux-system
---
apiVersion: kustomize.toolkit.fluxcd.io/v1
kind: Kustomization
metadata:
  name: vesper-github
  namespace: flux-system
spec:
  dependsOn:
    - name: vesper-operator
  interval: 10m
  path: ./vesper/github
  prune: true
  wait: true
  sourceRef:
    kind: GitRepository
    name: flux-system
---
apiVersion: kustomize.toolkit.fluxcd.io/v1
kind: Kustomization
metadata:
  name: vesper-sources
  namespace: flux-system
spec:
  dependsOn:
    - name: vesper-operator
  interval: 10m
  path: ./vesper/sources
  prune: true
  sourceRef:
    kind: GitRepository
    name: flux-system
```

- `dependsOn` applies the CRDs, which `install.yaml` holds, before the
  `PreviewSource` objects and `vesper-github` that use them.
- `wait` holds the next step until the Deployments are rolled out.
- The overlays fetch the bundle of a release from its URL, a remote resource.
  The kustomize controller of Flux allows it, unless it runs with
  `--no-remote-bases`; then copy `install.yaml` into the repository instead.

Each push to the default branch reaches the cluster within the interval, or
at once with `flux reconcile kustomization vesper-operator --with-source`.

## With Argo CD

One Application per directory, synced automatically. The sync waves apply the
operator, and its CRDs, first:

```yaml
apiVersion: argoproj.io/v1alpha1
kind: Application
metadata:
  name: vesper-operator
  namespace: argocd
  annotations:
    argocd.argoproj.io/sync-wave: "0"
spec:
  project: default
  source:
    repoURL: https://github.com/acme/cluster-config
    targetRevision: main
    path: vesper/operator
  destination:
    server: https://kubernetes.default.svc
  syncPolicy:
    automated:
      prune: true
      selfHeal: true
```

Make two more, `vesper-github` and `vesper-sources`, with their `path` and
`argocd.argoproj.io/sync-wave: "1"`, or group the three in an
[app of apps](https://argo-cd.readthedocs.io/en/stable/operator-manual/cluster-bootstrapping/)
so that the waves apply between them.

## Upgrades as pull requests, with Renovate

[Renovate](https://docs.renovatebot.com/) watches the releases of Vesper and
opens a pull request on the repository that raises the version in both
overlays. A regex manager finds the version in the URLs; save this as
`renovate.json`:

```json
{
  "$schema": "https://docs.renovatebot.com/renovate-schema.json",
  "extends": ["config:recommended"],
  "customManagers": [
    {
      "customType": "regex",
      "managerFilePatterns": ["/^vesper/.+/kustomization\\.yaml$/"],
      "matchStrings": [
        "https://github\\.com/eventide-oss/vesper/releases/download/(?<currentValue>v[^/]+)/"
      ],
      "depNameTemplate": "eventide-oss/vesper",
      "datasourceTemplate": "github-releases"
    }
  ],
  "packageRules": [
    {
      "matchDepNames": ["eventide-oss/vesper"],
      "groupName": "Vesper"
    }
  ]
}
```

- The group puts the operator and `vesper-github` in one pull request, so they
  stay on the same version.
- Renovate does not propose a release candidate (`v0.4.0-rc.1`) to a stable
  version: you choose to test one by writing it yourself.
- Read the [release notes](https://github.com/eventide-oss/vesper/releases)
  before merging: before 1.0, a minor version may change the API.

Do not merge these pull requests automatically. A release that breaks
something would reach the cluster with nobody to watch it; merging is the
moment you decide.

## Uninstall

`prune` deletes what leaves the repository. Removing `vesper/operator` deletes
the CRDs, and with them every `PreviewEnvironment` and `PreviewSource`; each
preview goes with its namespace only if the operator still runs to remove its
finalizer. Delete the previews first (`vesperctl list -A`, then
`vesperctl delete`), then `vesper-sources`, `vesper-github` and the operator,
in that order.
