# Cheat sheet

The everyday commands, by task. `vesperctl` creates and reads previews;
`kubectl` does the rest until `vesperctl` covers it. Replace `demo` with the
name of your preview. For every option of `vesperctl`, see the
[vesperctl reference](cli.md).

## Words

| Word | Meaning |
| --- | --- |
| preview | a `PreviewEnvironment`: the object you create. Short name for kubectl: `pe` |
| preview namespace | the namespace Vesper creates for each preview, such as `vesper-default-demo-02c8c86b`. Your application runs there |
| operator | the program that watches previews and creates what they need. Locally, `make run` |
| `-n <namespace>` | the namespace to work in, for both tools. Without it: the namespace of your context, usually `default` |
| `-A` | every namespace |

## Set up (local cluster)

```sh
make kind-up    # create the local cluster vesper-dev (once)
make install    # install or update the PreviewEnvironment API in the cluster
make build      # build bin/vesperctl and bin/manager
make run        # run the operator; it keeps this terminal, stop it with Ctrl-C
```

Run `make install` and `make build` again after each `git pull`. Options of
the operator, for example a public domain or a smaller quota, go after
`go run ./cmd`:

```sh
go run ./cmd --preview-domain=preview.localtest.me --quota-pods=1
```

## Create

```sh
./bin/vesperctl create demo --image nginxinc/nginx-unprivileged:1.27 --port 8080
```

- `demo`: the name of the preview.
- `--image`: the image to run, with a tag other than `latest`. It must run
  as a non-root user (`nginx` does not, `nginxinc/nginx-unprivileged` does).
- `--port`: the port the application listens on inside its container. 8080 by
  default.

Optional: `--ttl 2h` (lifetime, 24h by default, 168h at most), `--replicas 2`,
`--env KEY=VALUE` (repeat it), `--dry-run` (print the YAML, create nothing).

A stack of several components, a frontend, an API and a database, comes from
a file that holds the `spec` of the preview
([Run a stack in a preview](../guides/multi-service.md)):

```sh
./bin/vesperctl create demo -f stack.yaml
```

## Follow

```sh
./bin/vesperctl list          # the previews of the namespace; -A for all
./bin/vesperctl get demo      # one preview: phase, expiry, conditions
kubectl get pe -w             # watch the phases change; Ctrl-C to stop
kubectl describe pe demo      # conditions, and at the bottom the events
```

## Find the preview namespace

```sh
./bin/vesperctl get demo       # the line "Runs in:"
kubectl get pe demo -o wide    # the column RUNS IN
```

To keep it in a shell variable, for the commands below:

```sh
NS=$(kubectl get pe demo -o jsonpath='{.status.namespace}')
```

`-o jsonpath='{.status.namespace}'` prints only that field of the preview.
It is empty until the operator has created the namespace.

## Look inside

```sh
kubectl get all -n $NS        # the Deployment, its pods and the Service
kubectl logs -n $NS deploy/app -f   # the logs of the application; -f follows them
kubectl events -n $NS         # what happened in the namespace, oldest first
kubectl get limitrange,resourcequota,networkpolicy -n $NS   # the limits and the isolation
```

## Open the application

```sh
kubectl port-forward -n $NS svc/app 8080:80
```

Then open <http://localhost:8080>. `8080:80` means: port 8080 on your machine
goes to port 80 of the Service `app`. Ctrl-C closes it. With a preview domain,
the `URL` column of `vesperctl list` gives a public address instead.

## Extend

```sh
./bin/vesperctl extend demo --by 2h
```

- `--by 2h`: how much longer the preview lives. It raises the ttl: a preview
  of 24h becomes 26h, counted from its creation.
- A preview lives 168h (7 days) at most, extensions included. Beyond that,
  vesperctl refuses and says by how much it can still be extended.

## Delete

```sh
./bin/vesperctl delete demo
```

vesperctl asks for a confirmation: type `y`. `--yes` (or `-y`) deletes without
asking, for scripts. The operator then deletes the preview namespace and
everything in it, then the preview goes; it takes a few seconds.

## When something is wrong

`vesperctl get demo` gives the phase and the reason of the `Ready`
condition:

| Phase, reason | What it means | What to do |
| --- | --- | --- |
| `Pending`, `Provisioning` | the pods are starting | wait; if it lasts, `kubectl get pods -n $NS` |
| `Failed`, `PodsRejected` | the API server refuses the pods, often because the quota is full | read the message; lower `--replicas`, or start the operator with a larger quota |
| `Failed`, `ImagePullFailed` | the image cannot be pulled | read the message: a wrong tag, a private image, an unreachable registry |
| `Failed`, `ImagePullSecretInvalid` | the pull Secret cannot be copied | `kubectl label secret <name> -n <ns> vesper.eventide.dev/image-pull=true` |
| `Failed`, `CrashLooping` | the application keeps exiting | `kubectl logs -n $NS deploy/app --previous` |
| `Failed`, `RolloutStuck` | no progress for 10 minutes | `kubectl get pods -n $NS`: `CreateContainerConfigError` is an image that runs as root |
| `Failed`, `NamespaceConflict` | the preview namespace exists and is not Vesper's | delete that namespace, or choose another name |
| `Failed`, `ReconcileError` | the operator failed | read the message, and the logs of the operator |
| `Expired` | the ttl has passed | the preview is being deleted; create it again |

Nothing happens at all? Check that the operator runs (`make run`). This table
covers the common cases; [Troubleshooting](../guides/troubleshooting.md) goes through
every phase and reason of the API, with the commands that show the cause and
the fix.

## Clean up

```sh
make kind-down   # delete the local cluster and everything in it
```
