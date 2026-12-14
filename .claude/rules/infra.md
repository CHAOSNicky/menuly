---
paths:
  - "infra/**"
  - ".github/**"
---

# Infrastructure and workflows

Design: [doc 10](../../docs/10-aws-infrastructure-options.md), runbook [`infra/README.md`](../../infra/README.md).

- **Never apply:** no `tofu apply`, `destroy`, `import` or state commands, no `aws` commands, no deploy. The founder applies and deploys.
- Run `make infra-check` after every change under `infra/`. Checkov runs in `security.yml`; fix a finding, or skip it in the code with `# checkov:skip=<ID>: <reason>`.
- Least privilege: IAM actions and resources as narrow as the use; IMDSv2 with hop limit 1; S3 public-access block and encryption; inbound 80 and 443 only; GitHub OIDC trust bound to this repository and the `production` environment.
- Ask the founder before changing `.github/workflows/release.yml` or `deploy.yml`.
- Workflows: `permissions: contents: read` by default, more only per job; every action pinned to a full commit SHA with the version in a comment; `persist-credentials: false` on checkout; no secrets; no `${{ }}` of untrusted input inside `run:` (pass it through `env:`). zizmor checks these.
- No path filters on workflows that provide required checks: a skipped workflow leaves the check pending and blocks the merge.
- New tools in CI have a pinned version.
