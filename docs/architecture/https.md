# HTTPS for previews

With a preview domain, each preview gets a public address,
`<name>-<namespace>-<hash>.<domain>`. People open it over the Internet, so
it must be served over HTTPS: browsers flag plain HTTP, and `Secure` cookies
and service workers need HTTPS. This page explains why Vesper never touches a
certificate.

## The problem

- **The ingress controller terminates TLS**: it holds the certificate and its
  private key, decrypts the traffic and passes it to the preview.
- **An Ingress names a certificate only through a Secret in its own
  namespace**, and each preview has a namespace of its own
  ([isolation](isolation.md)).
- **Previews come and go many times a day**, and certificate authorities
  limit how many certificates a domain gets.
- **One certificate can cover every preview**: a wildcard for `*.<domain>`,
  since the host of a preview is a single label of the preview domain. Let's
  Encrypt issues wildcards through the DNS-01 challenge, which cert-manager
  answers with the API of the DNS provider.

## The decision

The operator flag `--preview-tls` serves previews over HTTPS with **the
default certificate of the ingress controller**. An administrator configures
a wildcard certificate for `*.<domain>` once, as that default; the operator
adds to each Ingress a TLS section that names the host and no Secret, and
writes `https://` to `status.url`. Vesper never reads or copies a
certificate.

## The alternatives

**Copy the wildcard Secret into each preview namespace.** It works with every
ingress controller, but the operator would read and write Secrets for it,
and the private key of the whole preview domain would sit in every preview
namespace, next to code from any pull request. A leak would expose every
preview.

**One certificate per preview**, issued by cert-manager with the HTTP-01
challenge. No wildcard and no DNS API, but Let's Encrypt allows 50
certificates per domain per week, which ephemeral previews would exhaust;
each preview would wait for its certificate; and the solver pod would run in
the preview namespace, against its network policy and its quota.

**The Gateway API**, with the wildcard certificate on one listener of a
shared Gateway. The long-term model, but it needs a controller that supports
it, and a different object per preview. The flag can keep its meaning then.

## The consequences

- No private key in a preview namespace, and no new right for the operator.
- The ingress controller must serve a default certificate for hosts whose TLS
  section names no Secret. With Traefik, set the `default` TLS store and
  enable TLS on the `websecure` entrypoint, as k3s does
  ([development](../project/development.md)); other controllers have an
  equivalent setting.
- The renewal of the certificate is the job of cert-manager, or of whoever
  issued it, not of Vesper. The [server guide](../get-started/try-on-a-server.md)
  sets up cert-manager with DNS-01.
- With a CDN or a proxy in front of the cluster, such as Cloudflare, the
  records of the preview domain must stay "DNS only": the free certificate of
  Cloudflare covers one level of subdomain, not `*.preview.<domain>`.

## Decision log

| Date | Change | Reference |
| --- | --- | --- |
| 2026-11-08 | HTTPS with the default certificate of the ingress controller (ADR-0006) | #100, #119 |
