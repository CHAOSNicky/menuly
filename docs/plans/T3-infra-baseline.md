# T3 — Infrastructure baseline: first apply

**Step:** T3 in [doc 06](../06-implementation-plan.md) (D-95). **Runbook:** [`infra/README.md`](../../infra/README.md) "First apply".
**Phase:** provisioning. The code is written and checked without AWS; this plan covers the first `tofu apply`, run by the founder, and the settings that follow it. Claude has no AWS access and runs no `tofu apply`, `aws` command or deploy.

## Design notes

- **Who runs what.** The founder runs every AWS command on their own computer, signed in through IAM Identity Center with MFA (D-74), after reviewing each `tofu plan`. Claude prepares commits (lock files, the bootstrap backend block) and records progress here.
- **Nothing private in the repository** (D-97). The account ID and e-mail addresses go in `terraform.tfvars` files, which `infra/.gitignore` keeps out. This file uses `<account>` placeholders. State files and plans never enter the repository either.
- **Provider lock files.** Both stacks have a committed `.terraform.lock.hcl` (AWS provider 6.75.0, random 3.9.1), with hashes for Linux, macOS (Intel and Apple silicon) and Windows. `make infra-check` uses a committed lock file read-only instead of deleting it.
- **Lock-out risk in the bootstrap stack.** The state bucket policy denies every principal whose ARN does not match `admin_role_arn_patterns`. Only the root user can remove a wrong policy. The pattern must be the real ARN of the Identity Center administrator role. The region in its path is the Identity Center home region, which may not be `ap-south-1`.
- **Prerequisites on the founder's computer:** a clone of this branch, OpenTofu 1.11 or later, AWS CLI v2 with an SSO profile for the Menuly account, Go (for `make uptime-lambda`), `make` and `zip`.

## Tasks

| #   | Task                                                                                                                  | Who      | Status      |
| --- | --------------------------------------------------------------------------------------------------------------------- | -------- | ----------- |
| 1   | Commit the provider lock files; keep committed lock files in `make infra-check`                                       | Claude   | Done        |
| 2   | Prerequisites and sign-in check (`aws sts get-caller-identity`), administrator role ARN                               | Founder  | Done        |
| 3   | Bootstrap: `tofu apply` with local state, creating the state bucket                                                   | Founder  | Done        |
| 4   | Add the `s3` backend block to `stacks/bootstrap`; founder runs `tofu init -migrate-state`, deletes local state       | Both     | Done        |
| 5   | `make uptime-lambda`                                                                                                  | Founder  | Done        |
| 6   | Production: `tofu init` with the state bucket, `tofu plan` reviewed, `tofu apply`                                     | Founder  | Done        |
| 7   | Confirm the SNS e-mail subscriptions; request SES production access                                                   | Founder  | Done        |
| 8   | GitHub repository variables `AWS_ACCOUNT_ID`, `MENULY_INSTANCE_ID` (optional `MENULY_DOMAIN`)                         | Founder  | Done        |
| 9   | Activate the cost-allocation tags `project` and `environment` (up to 24 h after the apply)                           | Founder  | Open        |
| 10  | Checks after apply (below); evidence recorded here                                                                    | Both     | Open        |
| 11  | Close: doc 06 T3 status, doc 00 §0, `infra/README.md` status; lasting facts moved out of this file, file deleted     | Claude   | Open        |

The first release and deploy (runbook steps 5–6) need the application from T4 onward and are not part of this plan.

## Checks after apply (exit evidence)

Recorded without account IDs, addresses or IP addresses:

- [ ] `tofu plan` on both stacks shows no changes after the apply.
- [ ] The state is in the bucket (`production/terraform.tfstate` and the bootstrap state); no local state file remains.
- [ ] The instance is running with both EC2 status checks passing; SSM Session Manager connects.
- [ ] The apex, `app.` and `admin.` A records resolve to the Elastic IP; the CAA record is present; the Google Workspace records are unchanged (mail still works both ways).
- [ ] SES domain identity verified (DKIM); production access requested or granted.
- [ ] SNS subscriptions confirmed; the AWS Budget exists at 33 USD.
- [ ] The uptime Lambda runs on its schedule. Its alarm is expected to fire until the first deploy; note that state here.

## Progress

- Task 1: lock files generated with `tofu providers lock` for five platforms. `infra/scripts/check.sh` runs `tofu init -lockfile=readonly` on a stack with a committed lock file and deletes only a temporary one. Run: `shellcheck infra/scripts/check.sh` passed; `make infra-check` passed and left both lock files in place. `/security-review` not run (self-review of the six-line change only).
- Task 2: the administrator role pattern is the IAM Identity Center `AdministratorAccess` role, home region `ap-south-1`.
- Task 3: the bootstrap plan showed 7 to add, 0 to change, 0 to destroy; the founder ran it (7 added). `aws s3 ls` on the state bucket returned no error: empty bucket, access kept.
- Task 4: `s3` backend block added to `stacks/bootstrap` (key `bootstrap/terraform.tfstate`, bucket passed with `-backend-config`); runbook step 1 updated. The founder moved the local state into the bucket; `tofu plan` showed "No changes"; `bootstrap/terraform.tfstate` is in the bucket (9.8 KB); local state files deleted.
- Task 5: `make uptime-lambda` built `infra/ops/dist/uptime-lambda.zip` (3.8 MB) on the founder's computer.
- Task 6: the production plan showed 66 to add, 0 to change, 0 to destroy; its resource list matched the 59 resource blocks of the code (with `for_each` and `count`). The run stopped at `aws_vpc_security_group_egress_rule.all`: EC2 refused the apostrophe in its description (`InvalidParameterValue`); the other resources it reached were created. Fix: description without the apostrophe, and a new `make infra-check` step that rejects security group descriptions with characters EC2 refuses (seen failing on the old description, passing after the fix). The second plan showed 1 to add (the egress rule), 0 to change, 0 to destroy; the founder ran it (1 added). All 66 resources exist.
- First boot: `cloud-init status` is `done`; the user data ended with "menuly bootstrap done" (PostgreSQL 17 installed and initialised, 2 GiB swap, `dnf-automatic.timer` on). The packages came through the S3 gateway endpoint, before the egress rule existed. `sysctl --system` printed "Invalid argument" for three `net.ipv4.conf.all.*` keys from the distribution's files; harmless. Possible clean-up for future instances: `sysctl -p /etc/sysctl.d/90-menuly.conf` instead (user data is ignored on the running instance). Session Manager connects (the founder installed the plugin).
- Task 7: on the instance `postgresql` is active, a 2 GiB swap file is on and `vm.swappiness` is 10. The founder confirmed the SNS subscription e-mail and requested SES production access (answer pending); the SES domain identity is verified.
- Task 8: the founder set `AWS_ACCOUNT_ID` and `MENULY_INSTANCE_ID` (not readable from the cloud session: the proxy refuses the Actions variables path).

## Handoff

- **Goal:** the first apply of both stacks and the GitHub and billing settings that follow it.
- **Status:** tasks 1–8 done; task 9 waits up to 24 h; task 10 next.
- **Next action:** the founder runs the checks of task 10 on their computer (this container has no DNS lookup) and reports the results; activates the cost-allocation tags (task 9) once Billing lists them; reports the SES production access answer.
