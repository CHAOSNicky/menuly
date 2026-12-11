# Menuly infrastructure (T3)

OpenTofu code, operations functions, deploy tooling and runbooks for the AWS
baseline (doc 06 T3; doc 10; `docs/prep/origin-resilience-design.md`, cited
below as "design").

**Status.** Written and checked without AWS. **Nothing has been applied or
provisioned.** Provisioning waits for T1 (P7 AWS account, P8 domain) and the
protected GitHub environments (P9). Every AWS workflow stays inactive until
the repository variable `AWS_ACCOUNT_ID` is set. No validation gate (V2–V7)
is passed by this code; the gates stay open until their tests have run on
staging.

## Layout

| Path | What |
|---|---|
| `stacks/bootstrap` | State bucket and the staging KMS key. Local state first, then moved into the bucket |
| `stacks/account` | Account-wide: GitHub OIDC provider, ECR `menuly/api`, budget, CloudTrail, the three Menuly SSM documents (names are account-unique) |
| `stacks/staging` | Persistent part of staging: network, CloudFront, buckets, certificates, SES, secrets, ECS cluster, IAM and OIDC roles, operations Lambda, alarms topic |
| `stacks/staging-runtime` | On-demand part of staging (D-92): EC2 Auto Scaling group, Elastic IP, RDS, ECS services, alarms. Created and destroyed by a workflow |
| `modules/environment`, `modules/runtime` | The two modules the stacks use (production reuses them in T15) |
| `ops/` | Go module: the operations Lambda (`cmd/ops`) and the runner tool `opsctl` (`cmd/opsctl`) |
| `ecs/` | Task definition templates (`api`, `worker`, `migrate`) and `render.sh` |
| `ssm-documents/` | `Menuly-PullImage`, `Menuly-ReadinessCheck`, `Menuly-PruneImages` |
| `scripts/` | `deploy.sh`, `rollback.sh`, `replace-instance.sh`, `probe.sh`, `check.sh`, `lib.sh` |

The staging stacks encrypt their state on the client with the staging KMS key
(`encryption.tofu`). They are applied with **OpenTofu only**; Terraform
ignores `.tofu` files.

## Checks (no AWS access)

```bash
make infra-check
```

```bash
make ops-lambda
```

`infra-check` runs `tofu fmt -check`, `tofu validate` of every stack without
a backend, shellcheck of the scripts, of the rendered user data and of the
commands of each SSM document, and the SSM document rules (schema 2.2, an
`allowedPattern` on every parameter, only parameter references in braces). CI
runs the same in the `infra` job. `go-lint`, `go-test` and `go-vuln` cover
`infra/ops`.

## First apply (after T1 and P9)

An administrator signed in through IAM Identity Center with MFA (D-74) runs
each step after reviewing `tofu plan`. Commit the provider lock file
(`.terraform.lock.hcl`) of each stack with its first apply, then switch the
*Staging runtime* workflow's `tofu init` to `-lockfile=readonly`.

1. **Bootstrap.** `stacks/bootstrap` with local state. Then add the `s3`
   backend block and run `tofu init -migrate-state`. Delete the local state
   file afterwards; it never goes into the repository.
2. **Account.** `stacks/account` with `-backend-config="bucket=menuly-tfstate-<account>"`.
3. **Operations Lambda package.** `make ops-lambda`.
4. **Staging (persistent).** `stacks/staging`. It writes
   `/menuly/staging/infra/outputs`, which the runtime stack and all workflows
   read. The origin certificate function runs daily at 03:15 IST; invoke it
   once by hand after the apply so the secret holds a certificate before the
   first runtime is created.
5. **Repository variables** (below): `AWS_ACCOUNT_ID`, and for the first
   runtime `STAGING_READINESS_GATE=false` and `STAGING_SERVICES_ENABLED=false`.
6. **First runtime.** Run *Staging runtime* → `create`. With no
   `menuly-staging-final-*` snapshot it starts an empty database.
7. **First image and task definitions.** A push to `main` (or *Image* by hand)
   builds the image and calls *Deploy*. The first deploy registers the task
   definitions, pre-pulls and migrates, then stops at the api switch because
   the ECS services do not exist yet. This failure is expected once.
8. Set `STAGING_SERVICES_ENABLED=true` and run *Staging runtime* → `create`
   again: OpenTofu creates the services on the registered revisions. Once
   the application answers `menuly healthcheck ready` (T4), set
   `STAGING_READINESS_GATE=true` and recreate the runtime.

Production (T15) follows the same pattern with its own stack and needs a
separate go-ahead.

## Repository and environment variables

| Variable | Where | Meaning |
|---|---|---|
| `AWS_ACCOUNT_ID` | repository | Activates every AWS workflow. Not a secret |
| `STAGING_NIGHTLY_DESTROY` | repository | `true`: destroy a staging runtime left running, daily at 22:47 IST |
| `STAGING_READINESS_GATE` | repository | `false` only before T4 (Elastic IP moves without readiness). Default `true` |
| `STAGING_SERVICES_ENABLED` | repository | `false` only before the first task definitions exist. Default `true` |
| `MENULY_PROBE` | repository | `off` disables the outage probe for infrastructure-only runs before `/api/ping` exists (T4). Default on |
| `MENULY_DASHBOARD_CHECK_URL`, `MENULY_MENU_CHECK_URL` | environment | Gate step 9 of a planned replacement: one dashboard and one menu URL through CloudFront that the API answers with `X-Menuly-Node`. A replacement is refused while either is unset |

No AWS keys are stored in GitHub: every workflow uses GitHub OIDC roles
scoped to one environment (`menuly-<env>-deploy`, `menuly-<env>-ops`,
`menuly-staging-runtime`; `menuly-ci-image` for the image push).

## Workflows and runbooks

All jobs that change compute in an environment share the concurrency group
`compute-<env>`, so a deploy, rollback, replacement or staging create/destroy
never overlap. Production jobs wait for approval in the protected
`production` environment (P9).

### Deploy (design §3.3, §3.4, §3.9)

*Image* builds `menuly/api` once on `main`, pushes it by digest and calls
*Deploy* for staging (skipped with a notice when the staging runtime is not
running). Production: run *Deploy* by hand with the digest staging tested.

`scripts/deploy.sh` records the rollback targets, registers the three
revisions, pre-pulls (stops with services untouched if less than 3 GiB is
free), runs the migration (exit code 0 required), switches the api, waits for
stability, checks readiness for up to 60 s, and only then switches the
worker. If the api is not ready in 60 s it sets the api back to the recorded
revision automatically, checks readiness again and fails the run (alarm).
Afterwards it tags the image `deployed-<env>-<timestamp>` and prunes unused
images with a keep list built from ECS.

The probe (`opsctl probe`) runs on the runner for the whole deploy and the
outage is measured as `N.c − L.s` (design §3.8.2). The result is in the job
summary. Over 30 s, an invalid measurement or a failed deploy fails the run
and publishes an alarm. Smoke tests (step 11) and the `release.deployed`
event arrive with T4.

### Rollback (design §3.4; doc 08 drill 5)

Run *Rollback* with the api and worker revision numbers of an earlier
release (both must use the same image). It pre-pulls that image, switches
api then worker exactly like a deploy, and is measured the same way. The
database is never rolled back (expand/contract, D-75).

### Planned instance replacement (design §3.5, §3.8)

Run *Replace instance* with `mode=replace` and an AMI (`recommended` = the
latest ECS-optimized Amazon Linux 2023 arm64) and optionally an instance type,
in the patch window. `scripts/replace-instance.sh` runs steps 0–13. Any
failure before the gate passes runs rollback R1–R5: the Elastic IP goes back
to the old instance (which never stopped serving), the new instance is
removed by ID, the group returns to 1/1/1 and the run is recorded as
**failed**. A failed run never counts as a replacement. The job summary holds
the measured interruption and the old-instance outbound check (A12).

### Interrupted run: reconcile (design §3.8.4)

The `ReplacementRunAgeMinutes` alarm (run record older than 60 min) and the
group-size alarms fire after an interrupted run. Run *Replace instance* with
`mode=reconcile`. It is idempotent: it reads the observed state, chooses the
survivor by the table in §3.8.4, converges and verifies the steady state.
Outcome `failed` or `incident` publishes an alarm.

### Staging create and destroy (D-92)

*Staging runtime* → `create` restores the latest `menuly-staging-final-*`
snapshot; `destroy` deletes the runtime after RDS has taken the final
snapshot named at create. Destroy is a no-op when no runtime exists.

### Disk alarm (design §3.3)

When `disk_used_percent` stays above 75 % for 15 min, run a deploy of the
current digest (it prunes at the end) or run `Menuly-PruneImages` with the
keep list that `deploy.sh` builds. The document never forces and never prunes
images it cannot prove unused.

## Notes for T4 and deviations from the design text

- **Image.** The API binary is `/menuly` in a distroless image; `serve`
  listens with TLS on container port 8443 (host port 443); the worker runs
  `menuly worker` with its health listener on `127.0.0.1:8081`. Liveness is
  `/menuly healthcheck live`, readiness `/menuly healthcheck ready`.
- **Configuration** comes from SSM Parameter Store under `/menuly/<env>/`
  and the origin certificate from Secrets Manager; the task roles allow only
  their own paths.
- **Probe endpoint.** `GET /api/ping` with `X-Menuly-Node` (first 12 hex of
  SHA-256 of the task ARN) is a T4 deliverable; until it exists the probe
  must be `off` and no outage can be measured.
- **Metric contract**, namespace `Menuly/<env>`: `ApiErrorRate` (percent of
  requests answered 5xx; the alarm inventory names a 5xx count, but its
  threshold is "above 1 %", which needs a rate), `OldestJobAgeSeconds`, `MenuConsistencyFailures` (also
  counts fallback lag over 60 s), `OriginCertDaysToExpiry` (API),
  `FallbackWriteFailures` (worker), `ReplacementRunAgeMinutes` (runwatch
  function; this resolves the open "run-record age publisher" question),
  `UptimeFailingRestaurants` (uptime function), and from the CloudWatch agent
  `mem_used_percent` and `disk_used_percent` with the `AutoScalingGroupName`
  dimension (disk also `path=/`, `fstype=xfs`).
- **Alarm 1** (public menu down, production) evaluates 2 of 3 five-minute
  periods of `UptimeFailingRestaurants` and treats missing data as breaching,
  so a silent uptime function also alarms.
- **SSM documents** are created in the account stack, not per environment,
  because document names are unique per account; the IAM roles still limit
  each environment to its own instances.
- **Database master password** is generated at apply and written only as a
  write-only value (never in state).
- **Launch template after a replacement.** The workflow makes a new launch
  template version the default. The next `tofu apply` of the runtime
  creates a version from the code (recommended AMI at that time); review the
  plan so it does not undo a newer AMI by accident.

## Not verified here

- No `tofu apply`, no AWS call, no workflow run: all of it is verified on
  staging in V2–V7.
- `govulncheck` and the Docker build could not run in the authoring sandbox
  (network policy); CI runs `make go-vuln`, and the image workflow builds the
  image.
- Local validation used Terraform with a provider mirror; CI validates with
  OpenTofu `~1.11.0`.
