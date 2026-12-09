---
title: Verify Compose image interpolation before CI rollout
date: 2026-12-09
category: architecture-patterns
module: home delivery pipeline
problem_type: architecture_pattern
component: infrastructure
severity: medium
applies_when:
  - "CI selects an immutable image while the production Compose configuration is managed separately"
tags:
  - "github-actions"
  - "docker-compose"
  - "deployment"
  - "immutable-images"
---

# Verify Compose image interpolation before CI rollout

## Context

home's local Compose file originally selected `home:local`. The delivery workflow
publishes a different identity: a Docker Hub image tagged with the tested commit's
full SHA. Production may use a separately maintained aggregate Compose file.

Exporting the CI image name on the production host does not itself select that
image. Compose ignores the variable if its service still hard-codes an image.
A successful pull or recreation could otherwise deploy something other than the
artifact that passed the pipeline.

## Guidance

Keep the local default, but make image selection an explicit Compose contract:

```yaml
image: ${HOME_IMAGE:-home:local}
```

The deployment job passes `rogierlommers/home:sha-<full-commit-SHA>` to the remote
script. Before pulling or updating anything, it verifies the rendered image for
the specific service:

```sh
export HOME_IMAGE="$2"
docker compose config --images home | grep --fixed-strings --line-regexp "$HOME_IMAGE"
docker compose pull home
docker compose up --detach --no-deps --no-build --wait --wait-timeout 60 home
```

The remote Bash script uses fail-fast and pipe-failure handling. A mismatched
rendered image or failed pull stops execution before recreation. The check emits
image names only, not the complete rendered configuration, which may contain
sensitive environment values.

## Why This Matters

The deployment target and its Compose configuration are intentionally not
inferred from a reference project's pipeline. Deployment stays opt-in until
the operator supplies the host, directory, credentials, and verified host key.
That separates permission to add a delivery workflow from permission to change
an unspecified production service.

The local validation used mocked SSH/Docker executables to confirm that the
expected image produces only the config, pull, and service-update calls. A
`home:local` mismatch and a simulated pull failure both prevented the update.
Real Compose interpolation was also checked with an explicit image environment
file. These checks do not claim a live SSH deployment or registry publication.

## When to Apply

Use this guard when a CI-owned artifact meets operator-owned deployment
configuration. Review the rendered service image rather than assuming an
exported variable is consumed. Update only the intended service; global Docker
pruning and unrelated service restarts are not needed to select the tested image.

Compose waiting establishes container running/health state, not delivery through
live SMTP or calendar providers. Keep that separate from image-identity checks.

## Related

- [Workflow](../../../.github/workflows/build-application.yml)
- [Compose image contract](../../../compose.yaml)
- [Deployment configuration](../../../README.md#optional-production-deployment)
