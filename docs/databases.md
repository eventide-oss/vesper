# Databases in a preview

A preview can run its own database, next to the application, as one more
component ([ADR-0008](adr/0008-multi-service-previews.md)). The other
components reach it by its name, `postgres:5432` in the example below. Its
data starts from the image and lives as long as its pod.

```yaml
apiVersion: vesper.eventide.dev/v1alpha1
kind: PreviewEnvironment
metadata:
  name: pr-42
spec:
  components:
    - name: web
      image: ghcr.io/acme/web:pr-42
      port: 3000
      expose: true
      env:
        - name: DATABASE_URL
          value: postgres://postgres@postgres:5432/postgres
    - name: postgres
      image: ghcr.io/acme/db-seed:pr-42 # FROM postgres:17.2, see below
      port: 5432
      runAsUser: 999
      volumes:
        - path: /var/lib/postgresql/data
          sizeLimit: 1Gi
      env:
        - name: PGDATA
          value: /var/lib/postgresql/data/pgdata
        - name: POSTGRES_HOST_AUTH_METHOD # no password: see Passwords
          value: trust
```

## Run the image as its own user

Preview namespaces enforce the `restricted` Pod Security profile, which
refuses containers that start as root. The official `postgres` image starts
as root, then switches to its user, `999`. `runAsUser: 999` starts it as that
user directly, and the profile accepts it. `runAsUser` is at least 1: root is
never allowed.

Other images have their own user: `999` for `mysql` and `mongo`, `1001` for
the Bitnami images. Their documentation, or `docker inspect`, gives it.

## Give it a volume

Each entry of `volumes` is an empty directory (an `emptyDir`), mounted at
`path`. Kubernetes creates it empty when the pod starts and deletes it with
the pod:

- the data survives a crash of the database, which restarts in the same pod;
- the data is lost when the pod is deleted or moves to another node: a new
  rollout, a change of the spec of the component, or a node drained. The
  database then starts again from its image.

`sizeLimit`, in `Mi` or `Gi`, bounds each volume: past it, the pod is
evicted. A component has at most 5 volumes, and the operator bounds the sum
of the volumes of a preview, times the replicas of their components, to 5Gi
by default (`--max-volumes-size`). A preview over it fails with
[`VolumesTooLarge`](troubleshooting.md#failed-volumestoolarge) before anything
is created.

The volume belongs to root, and `postgres` cannot change the permissions of
its data directory when it is the mount point itself: point `PGDATA` at a
directory below it, which `postgres` creates as its own user.

## Seed the data in the image

Vesper has no seeding mechanism: the data comes in the image. The CI of the
pull request builds an image `FROM postgres` with its SQL files, as it builds
the application, and gives its tag to the preview.

```dockerfile
FROM postgres:17.2
COPY seed/*.sql /docker-entrypoint-initdb.d/
```

On its first start, in an empty data directory, `postgres` runs the files of
`/docker-entrypoint-initdb.d` in order. A pull request that changes the seed
or the schema builds a new image, and its preview starts from it.

## Passwords

Do not write a password in `env`: the spec of a preview is readable by anyone
who can read the object. Until Vesper generates passwords and keeps them in a
Secret of the preview namespace (#225), the example lets every connection in
without one (`POSTGRES_HOST_AUTH_METHOD=trust`). Only the pods of the preview
can reach the database: the network policy of the preview keeps everything
else out ([security model](security.md#a-preview-is-isolated-on-the-network)).
