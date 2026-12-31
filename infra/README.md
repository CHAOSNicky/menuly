# Menuly infrastructure (T3, lean phase 1)

Infrastructure code, instance files and runbooks for the phase-1 design in
[`docs/10-aws-infrastructure-options.md`](../docs/10-aws-infrastructure-options.md)
(D-95): **one production environment, one EC2 instance, one S3 bucket**,
total AWS cost below ₹4,000 a month. There is no staging environment.

**Status.** What is applied and deployed is in
[`docs/STATUS.md`](../docs/STATUS.md). Each stack's state lives in the state
bucket. _Release_ runs on every push to `main`.

## Layout

| Path                                   | What                                                                                                                                                                                                              |
| -------------------------------------- | ----------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| `stacks/bootstrap`                     | The OpenTofu state bucket. Local state first, then moved into the bucket                                                                                                                                          |
| `stacks/production`                    | Everything else: VPC, instance, Elastic IP, bucket, DNS, SES, alarms, uptime function, CloudTrail, budget, GitHub OIDC roles, parameters, the `Menuly-Deploy` SSM document                                        |
| `stacks/production/user-data.sh.tftpl` | First boot: packages, swap, users, PostgreSQL (socket only, peer authentication; the role mappings come from `menuly-db-setup`), automatic security updates, bootstrap copies of `menuly-deploy` and `menuly-env` |
| `instance/`                            | Shipped inside every release package and installed by `menuly-deploy`: `Caddyfile`, systemd units, scripts in `bin/`                                                                                              |
| `ssm-documents/deploy.yaml`            | `Menuly-Deploy`: runs only `menuly-deploy <git sha>`                                                                                                                                                              |
| `scripts/`                             | `build-release.sh` (release package), `deploy.sh` (used by the deploy workflow), `check.sh` (static checks)                                                                                                       |
| `ops/`                                 | Go module of the uptime check Lambda (`cmd/uptime`)                                                                                                                                                               |

### On the instance

| Path or unit                                        | Purpose                                                                              |
| --------------------------------------------------- | ------------------------------------------------------------------------------------ |
| `caddy.service`                                     | HTTPS (Let's Encrypt), static files, reverse proxy; certificates in `/var/lib/caddy` |
| `menuly-api.service`                                | `menuly serve` on `127.0.0.1:8080`                                                   |
| `menuly-worker.service`                             | `menuly worker`, health on `127.0.0.1:8081`, `Nice=10`, memory cap 900 MB            |
| `postgresql.service`                                | PostgreSQL 17 (16 if 17 is not packaged), Unix socket only                           |
| `menuly-backup.timer`                               | Hourly `pg_dump` to `s3://<bucket>/backups/db/`                                      |
| `menuly-watch.timer`                                | Every 15 min: disk, memory, failed units, dump age, certificate expiry → SNS         |
| `menuly-logship.timer`                              | Daily 02:00 IST: yesterday's journal to `s3://<bucket>/logs/`                        |
| `menuly-reboot-window.timer`                        | Sunday 03:30 IST: reboot only if updates need it                                     |
| `dnf-automatic.timer`                               | Daily security updates                                                               |
| `/opt/menuly/releases/<sha>`, `/opt/menuly/current` | Releases on disk (newest 5) and the live one                                         |
| `/etc/menuly/instance.env`                          | Instance settings (bucket, domain, topic), written by user data                      |
| `/etc/menuly/api.env`                               | The API's settings and keys, rendered from SSM by `menuly-env` (root:root 0600)      |
| `/etc/menuly/worker.env`                            | The worker's settings only: no `session-key`, no `totp-key` (root:root 0600)         |
| `/etc/menuly/migrate.env`                           | `MENULY_ENV`, `DATABASE_URL`, `MENULY_DOMAIN` for `migrate up` and `event` (0600)    |
| `/var/lib/menuly/media`                             | Copy of `s3://<bucket>/media/published/`, served by Caddy under `/media/`            |

## Checks (no AWS access)

```bash
make infra-check
```

```bash
make uptime-lambda
```

`infra-check` runs `tofu fmt -check` and `tofu validate` of both stacks without
a backend, shellcheck of every script and of the rendered user data (and
checks it stays under the 16 KB EC2 limit), the SSM document rules, and
`caddy validate` of the Caddyfile when `caddy` is on `PATH`. CI runs the same
in the `infra` job.

## First apply (after T1 and P9)

An administrator signed in through IAM Identity Center with MFA (D-74) runs
each step after reviewing `tofu plan`. Commit each stack's provider lock file
(`.terraform.lock.hcl`) with its first apply.

1. **Bootstrap.** `stacks/bootstrap`. Its state lives in the bucket it
   creates, under `bootstrap/terraform.tfstate`
   (`tofu init -backend-config="bucket=menuly-tfstate-<account>"`). In a new
   account, remove the `s3` backend block for the first apply, then restore
   it and run `tofu init -migrate-state` with the same `-backend-config`.
   Delete the local state file afterwards; it never goes into the repository.
2. **Uptime function package.** `make uptime-lambda`.
3. **Production.** `stacks/production` with
   `-backend-config="bucket=menuly-tfstate-<account>"` and the variables
   `account_id`, `alert_emails` (`["alerts@menuly.co.in"]`, D-47) and
   `acme_email` (`admin@menuly.co.in`); both mailboxes must exist first (P10).
   Confirm the SNS e-mail subscriptions. Request SES production access (out of the sandbox).
4. **GitHub.** Repository variables `AWS_ACCOUNT_ID` and `MENULY_INSTANCE_ID`
   (output `instance_id`); optional `MENULY_DOMAIN` (default `menuly.co.in`).
   The `production` environment requires the founder's approval (P9).
   In Billing, activate the cost-allocation tags `project` and `environment`
   (they appear up to 24 h after the first tagged resource; D-78, D-98).
5. **First release.** A push to `main` runs _Release_; then run _Deploy_ with
   that commit's full SHA. Caddy obtains the certificates for the apex,
   `app.` and `admin.` on first start. **Run _Deploy_ twice for the first
   T4 release:** the instance still has the bootstrap `menuly-deploy` from
   its first boot. That copy installs the new scripts (including
   `menuly-db-setup`) and then stops at the migration, because it does not set
   up the database roles. The second run uses the new `menuly-deploy`. Nothing
   is switched on the first run.
6. **Pre-launch rehearsal.** Run the doc 10 §6 checklist (V2–V6) with test
   data before the first restaurant goes live.

## DNS records outside OpenTofu

The Route 53 hosted zone for `menuly.co.in` is created by hand with the domain
(P8); OpenTofu only reads it. OpenTofu manages the `A` records (apex, `app`,
`admin`, `*`), the CAA record and the SES records (`mail.` MX and SPF, DKIM,
DMARC). The Google Workspace records (apex MX, the apex SPF `TXT`, the Google
site-verification `TXT` and the `google._domainkey` DKIM record, P10) are added
by hand in the same zone and are never imported into OpenTofu. No DNSSEC in
phase 1 (D-98).

## GitHub variables

| Variable             | Meaning                                                                        |
| -------------------- | ------------------------------------------------------------------------------ |
| `AWS_ACCOUNT_ID`     | Activates _Release_ and _Deploy_                                               |
| `MENULY_INSTANCE_ID` | The production instance (`tofu output instance_id`); update it after a rebuild |
| `MENULY_DOMAIN`      | Optional; the deploy smoke test uses it                                        |

No AWS keys are stored in GitHub: _Release_ assumes `menuly-release` (main
branch only, upload to `releases/`); _Deploy_ assumes
`menuly-production-deploy` (protected `production` environment only, runs
`Menuly-Deploy` on the instance).

## Runbooks

All instance work happens through **SSM Session Manager** (`aws ssm
start-session --target <instance id>`); port 22 is closed. The AWS CLI needs
the Session Manager plugin for this (`session-manager-plugin`, installed
separately from the AWS documentation).

### Deploy and rollback

_Deploy_ with a release ID (full git SHA of a commit on `main` whose _Release_
run succeeded). `menuly-deploy` downloads and verifies the package, migrates,
switches `/opt/menuly/current`, restarts the API and the worker and requires
`/health/ready` within 60 s, otherwise it switches back. Downtime is the
restart (seconds), accepted. **Rollback:** _Deploy_ with an earlier release ID.
Migrations are expand/contract, so the earlier release works with the newer
schema; the database is never rolled back.

### Platform Owner recovery and break-glass (D-50)

At least two Platform Owners are active at all times; the API refuses a
demotion or a disable that would leave fewer (`platform_owner_minimum`).
Each Platform Owner has a second factor and recovery codes stored offline.
Super-admin credentials are never shared.

**A Platform Owner lost a device or the recovery codes, and another Platform
Owner can sign in.** After an out-of-band identity check of the person (a
video call with photo identification, or another check the founder names),
the other Platform Owner opens the admin dashboard and resets the factor
(`POST /api/admin/users/{id}/totp-reset`, `verification_method` states the
check). Every session of the user is revoked, `auth.totp_reset` is recorded
with the resetting user's ID, and the user enrols a new factor and receives
new recovery codes at the next login. Nobody resets their own factor.

**No Platform Owner can sign in (the break-glass procedure).**

1. Open a GitHub issue with the label `engineer-intervention` stating who is
   locked out, why no Platform Owner can reset the factor and how the
   person's identity was checked out of band. The issue number authorises the
   operation.
2. Start an SSM session and run the command as the worker's Unix user, which
   is the one that maps to `app_platform`:

   ```bash
   sudo systemd-run --wait --pipe --quiet --collect --uid=menuly-worker --gid=menuly \
     -p EnvironmentFile=/etc/menuly/worker.env \
     /opt/menuly/current/bin/menuly admin break-glass totp-reset \
     --email <the user's email> --issue <issue number> --reason "<short reason>"
   ```

   It removes the user's factor and recovery codes, revokes every session and
   records `auth.break_glass_used` (operator `issue-<n>`, the reason) and
   `auth.totp_reset` (`reset_by` is `break_glass`) in one transaction. The
   command prints the user ID and `issue-<n>`, never the email.

3. The user signs in with the password and enrols a new factor; the new
   recovery codes are stored offline. Close the issue with the audit event
   IDs (`audit_logs`, `event_name` `auth.break_glass_used`).

**A Platform Owner is lost for good, or the first Platform Owner is needed.**
Invite the replacement with the same unit options and
`menuly admin invite-platform-owner --email <email> --name "<full name>"`;
the worker emails the invitation (valid 7 days), the invitee sets a password
at `admin.` and enrols the factor. `user.invited` is recorded with source
`cli`. Then disable the lost account from the dashboard once two other active
Platform Owners exist.

Both commands refuse `MENULY_ENV=local` unless `--force-local` is given.

### Restore the database

```bash
sudo menuly-restore latest
```

Or name a dump: `sudo menuly-restore backups/db/menuly-20270115T0900Z.dump`.
It stops the API and the worker, recreates the database from the dump,
re-syncs the published photos from S3 and starts the services. Then run
`sudo menuly-deploy <current release>` if the release has newer migrations
than the dump. Record the measured RPO and RTO for V5.

### Rebuild the instance (volume or instance lost)

1. `tofu apply -replace=aws_instance.this` in `stacks/production`
   (`disable_api_termination` must be switched off first for a planned
   replacement). The old root volume is kept (`delete_on_termination =
false`); delete it once the new instance is verified.
2. The new instance runs user data and redeploys the release recorded in
   `/menuly/production/release/current`, on an empty database.
3. `sudo menuly-restore latest`.
4. Update the GitHub variable `MENULY_INSTANCE_ID`.
5. Check the dashboards, a public menu and a QR link; the uptime alarm must
   return to OK. Target: within the 4-hour RTO (D-27).

To restore from an EBS snapshot instead (data corruption older than the
dumps), create a volume from the snapshot, attach it to a temporary
instance or swap it in as the root volume, and copy out the database with
`pg_dump`.

### Alerts

| Alert                                     | First action                                                                                               |
| ----------------------------------------- | ---------------------------------------------------------------------------------------------------------- |
| Public menu down (uptime alarm)           | Session Manager: `systemctl status caddy menuly-api postgresql`; `journalctl -u menuly-api -n 200`         |
| Instance status check                     | Wait for the automatic reboot; if it repeats, check the console output, then rebuild                       |
| System status check                       | EC2 recovers the instance automatically; confirm the uptime alarm clears                                   |
| `disk`                                    | `du -xh / \| sort -h \| tail`; old releases, journal size (`journalctl --vacuum-time=7d`)                  |
| `memory`                                  | `systemctl status menuly-worker` (photo batch?); consider `t4g.medium` (doc 10 §0)                         |
| `failed-unit`                             | `systemctl --failed`; `journalctl -u <unit>`                                                               |
| `backup` / `backup-age`                   | `journalctl -u menuly-backup`; run `sudo menuly-backup`                                                    |
| `certificate`                             | `journalctl -u caddy \| grep -i acme`; DNS still points at the Elastic IP?                                 |
| `api-errors`                              | API 5xx query below; `journalctl -u menuly-api -p err -n 100`                                              |
| `app-menu-consistency`, `app-job-backlog` | The e-mail carries the log message; `journalctl -u menuly-worker -n 200`; admin dashboard failed-jobs view |
| `logship`                                 | `journalctl -u menuly-logship`; run `sudo menuly-logship`                                                  |
| Budget                                    | Cost Explorer by service; data transfer above the page-weight budget?                                      |

### Saved log queries (doc 09 §6.1)

Run on the instance through Session Manager. The journal holds 14 days; older
days are in `s3://<bucket>/logs/journal/` (download, then `zstd -dc`).

```bash
# API requests, 5xx and p95 latency by route in the last hour
journalctl -u menuly-api --since -1h -o cat | jq -cR 'fromjson? | select(.route?)' | jq -sr '
  group_by(.route)[] |
  (map(.duration_ms) | sort) as $d |
  "\(.[0].route)\t\(length)\t\(map(select(.status >= 500)) | length)\t\($d[(($d | length) * 0.95 | floor)])"'

# Public requests and 5xx per host today (Caddy access log)
journalctl -u caddy --since today -o cat | jq -rR 'fromjson? | select(.msg == "handled request") |
  "\(.request.host) \(.status)"' | sort | uniq -c | sort -rn | head -30

# Failed logins and throttles in the last 24 h
journalctl -u menuly-api --since -24h -o cat | jq -cR 'fromjson? | select(.msg? // "" | test("login|throttle"))'

# Application alerts in the last 24 h
journalctl -u menuly-api -u menuly-worker --since -24h -o cat | jq -cR 'fromjson? | select(.alert?)'
```

### Uptime targets

When a restaurant goes live, add it to the SSM parameter
`/menuly/production/uptime/targets` (JSON list of `restaurant_id`, `slug`,
`qr_code`, `expected_name`) and open its menu once so Caddy issues its
certificate.

### Updating Caddy

The Caddy version is pinned in `scripts/build-release.sh` (`CADDY_VERSION`)
and built from source (checksums from the Go module mirror). Dependabot does
not update it: check the Caddy releases monthly and bump it in a pull request.

## How the application uses the instance

- The API listens on `127.0.0.1:8080` without TLS; Caddy terminates TLS. The
  worker runs `menuly worker` with `MENULY_HTTP_ADDR=127.0.0.1:8081`.
- `GET /internal/tls/allowed?domain=<host>` (Caddy's on-demand TLS
  `ask`): 200 only for an existing or retired restaurant slug under the
  domain. It answers only when the request's `Host` is a loopback address
  (Caddy's `ask` request carries `127.0.0.1:8080`), and Caddy never proxies
  `/internal/*` from outside.
- `GET /internal/host-check` (Caddy `forward_auth` before the public-menu app
  on `{slug}.` hosts): `200` for a current slug, `301` with
  `Location: https://<new-slug>.<domain><X-Menuly-Original-URI>` for a retired
  slug (D-02), `404` otherwise. It answers only a loopback peer that carries a
  restaurant `Host`; Caddy never proxies `/internal/*` from outside, and
  `make infra-check` fails when a site of the instance or the dev Caddyfile
  would. Behind it the API writes the first page (`/`, from
  `/api/public/page`), and the public-menu app shows the live menu, the paused
  page or the not-found page.
- The API's graceful-shutdown deadline is 10 s, below the unit's
  `TimeoutStopSec=30`, so a deploy restart stays short.
- **Database roles and peer authentication (D-95).** The database accepts
  Unix-socket connections with peer authentication only. `menuly-db-setup`
  (run by `menuly-deploy` before the migrations, and by `menuly-restore`)
  writes `pg_hba.conf` and `pg_ident.conf`, reloads PostgreSQL only when they
  change, and runs `menuly db roles` as the `postgres` user. Three Unix users
  connect, each only as the roles it needs:

  | Unix user        | Runs                         | Database roles             |
  | ---------------- | ---------------------------- | -------------------------- |
  | `menuly`         | the API, `release.deployed`  | `app_tenant`, `app_public` |
  | `menuly-worker`  | the worker                   | `app_platform`             |
  | `menuly-migrate` | `menuly migrate up` (deploy) | `app_migrator`             |

  The `pg_ident.conf` has no line mapping `menuly` to `app_platform` (D-75
  contract): the API and `release.deployed` cannot open it, whatever the code
  asks for. `menuly-deploy` runs `menuly-env`, which deletes a leftover
  `/etc/menuly/menuly.env` (the T4 release's copy of `api.env`). A release from
  before T5 (which opened `app_platform` in the API) cannot run on this
  instance: the switch-back target is the T5 release or later.

  `menuly-worker` and `menuly-migrate` are system users in the group `menuly`
  (the media directory is group-writable). systemd reads each unit's env file
  as root (`api.env`, `worker.env`, `migrate.env`, all `root:root 0600`), so
  the users need no read access to them.
  `DATABASE_URL=postgres:///menuly?host=/run/postgresql` names no user: the
  application replaces the user per role. The old database role `menuly` has
  no `pg_hba` line and owns nothing after the first deploy, so a release from
  before T4 cannot connect: switching back to one is impossible.
  `app_readonly` has no login mapping; the break-glass
  procedure for the second factor is under Runbooks.

- **`release.deployed`.** After `/health/ready` succeeds, `menuly-deploy` runs
  `menuly event release-deployed --deployed-by deploy-workflow` with
  `migrate.env` as OS user `menuly` (or
  `instance-rebuild` from the first boot of a rebuilt instance) and prints the
  event line into the deploy log. If recording fails, the deploy log says so
  and `menuly-alert` mails the alert; the release stays live. `deployed_by` is
  a source label: GitHub's deployment history records who approved.
- **Pre-launch checklist (V6, rehearsal):** with the roles in place, check
  that `sudo -u menuly-worker psql -d menuly -U app_tenant` is refused, that
  the API, worker and a deploy migration connect, that Caddy's `ask` request
  gets 200 for a restaurant host and 404 for an unknown one, and that the
  deploy log shows the `release.deployed` line.
- Application keys live under `/menuly/production/app/` in SSM; each becomes
  `MENULY_<NAME>` in `/etc/menuly/api.env`. The worker's file takes only the
  parameters named in `menuly-env`: `mail-from` (both files) and `sarvam-key`
  (the worker's file only); a new setting for the worker is added there.
  OpenTofu creates `session-key` and `totp-key` write-only; the founder stores
  `sarvam-key` as a SecureString.
- **Uploads.** The dashboards post files straight to
  `s3://<bucket>/media/quarantine/` with a form the API signs. The bucket's
  CORS rule (`storage.tf`) must be applied before the first release that
  uploads, or the browser is refused.
- Published renditions are written to `s3://<bucket>/media/published/` and to
  `/var/lib/menuly/media/` with content-addressed names; Caddy serves them as
  immutable.
- Menu snapshot responses: `Cache-Control: public, max-age=30` with an `ETag`
  (no CDN, no purge; doc 10 §2).
- The release needs no image library on the instance: the WebP encoder is
  translated to Go, and `build-release.sh` builds with the tag `nodynamic`, so
  the binary is statically linked.

## Limits of the local checks

- `make infra-check` makes no AWS call. PostgreSQL 17 packaging on Amazon
  Linux 2023, `postgresql-setup` and the user data as a whole are validated on
  the real instance in gate V2.
- Local validation used Terraform with a provider mirror; CI validates with
  OpenTofu `~1.11.0`. The Caddyfile was validated with Caddy v2.11.9.
