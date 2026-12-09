---
title: Filter download history after client IP resolution
date: 2026-12-09
category: architecture-patterns
module: home storage downloads
problem_type: architecture_pattern
component: service_layer
severity: medium
applies_when:
  - "Download history should omit local traffic behind NAT or a reverse proxy"
tags:
  - "download-history"
  - "client-ip"
  - "trusted-proxies"
  - "nat"
---

# Filter download history after client IP resolution

## Context

A home download was recorded with the router's address rather than the laptop's.
The requested change was to omit local downloads, not to recover the laptop's
identity. The router address alone does not establish whether source NAT or
proxy configuration masked the laptop; the deployed network path was not inspected.

## Guidance

Keep client-address resolution and retention policy separate. The HTTP handler
supplies Gin's resolved client IP; the storage service applies the configured
CIDR exclusions before calling persistence. Do not read a raw forwarded header
in the exclusion code, and do not broaden proxy trust to make an exclusion match.

## Why This Matters

Trusting an entire home subnet is not equivalent to excluding it from history.
Trust controls which peers may assert another client's address. Exclusion controls
which resolved addresses are retained. Mixing them could allow forged forwarding
headers to hide requests or misattribute downloads.

An address lost through source NAT cannot be recovered by granting the router
proxy trust. Exclusions may also suppress external clients if those clients are
masked with the same router address. Establish the proxy's observed source and
the app's resolved address before treating the remaining history as external-only.

## When to Apply

Use this separation when suppressing internal traffic in request-derived history.
This is a retention preference, not an access-control rule or proof of client identity.

## Examples

`STORAGE_DOWNLOAD_EXCLUDED_CIDRS=192.168.1.0/24` omits new entries resolved to
that subnet. The integration test checks that a trusted proxy's external client
is retained and that an untrusted caller cannot hide itself with an internal
`X-Forwarded-For` value. Service tests check IPv4/IPv6 matching and preservation
of existing history when an excluded download arrives.

## Related

- [Configuration and proxy semantics](../../api.md#storage)
- [Download history service](../../../backend/internal/service/storage_downloads.go)
- [Subnet and history tests](../../../backend/internal/service/storage_downloads_test.go)
- [Resolved-IP integration tests](../../../backend/internal/server/storage_downloads_test.go)
