---
title: Publish semver tags so What's Up Docker can roll out releases
date: 2026-12-12
category: architecture-patterns
module: home delivery pipeline
problem_type: architecture_pattern
component: infrastructure
severity: medium
applies_when:
  - "CI publishes images and a registry watcher on the host, not CI, updates the running container"
tags:
  - "github-actions"
  - "docker-compose"
  - "deployment"
  - "whats-up-docker"
---

# Publish semver tags so What's Up Docker can roll out releases

## Context

home used to deploy from CI. After pushing `rogierlommers/home:sha-<full-commit-SHA>`,
a final workflow job joined the tailnet, used SSH to reach the server and
recreated the `home` service with Docker Compose. That job needed Tailscale OAuth
and SSH secrets in the repository. It also coupled every merge to a working
connection into production.

Deployment now belongs to [What's Up Docker](https://getwud.github.io/wud/) (WUD),
which runs on the server and watches Docker Hub. CI only builds, tests and
publishes. The deployment job and its secrets (`TS_OAUTH_CLIENT_ID`,
`TS_OAUTH_SECRET`, `SSH_USER`, `SSH_PRIVATE_KEY`) were removed. bram-engels uses
the same setup.

## Guidance

WUD finds a new release by comparing tags. A commit SHA has no order, so WUD
cannot tell whether one SHA is newer than another. Each push to `main` therefore
publishes:

- `rogierlommers/home:1.0.<run number>`: a semver tag that only goes up, because
  `github.run_number` increases with every run of the workflow
- `rogierlommers/home:latest`

The image also carries OCI labels (`org.opencontainers.image.version`,
`.revision`, `.source`), so you can trace a running container to the exact
commit without a SHA tag.

On the server, pin the service to a `1.0.x` tag rather than `latest`. WUD then
has a version to compare against. Restrict WUD to that tag pattern, for example
with the container label `wud.tag.include=^1\.0\.\d+$`, so `latest` is ignored.

### Compose image selection still needs checking

`compose.yaml` keeps `image: ${HOME_IMAGE:-home:local}`. Exporting `HOME_IMAGE`
has no effect if the production Compose file hard-codes a different image.
Before relying on WUD, check what Compose actually resolves:

```sh
docker compose config --images home
```

## Why This Matters

- Pull requests and CI no longer need any credentials that reach production.
  Only `DOCKERHUB_USERNAME` and `DOCKERHUB_TOKEN` remain.
- A failed rollout no longer fails the pipeline. You see it in WUD instead.
- `github.run_number` belongs to the workflow file. It starts again at 1 if
  `build-application.yml` is renamed or moved. If that happens, raise the minor
  version (`1.1.<run number>`) so tags never go backwards.

## Related

- [Workflow](../../../.github/workflows/build-application.yml)
- [Compose image contract](../../../compose.yaml)
- [CI and publishing](../../../README.md#github-actions-and-publishing)
