# V1 — AWS Pricing Calculator results (evidence for founder review)

**Status: ACCEPTED BY THE FOUNDER ON 2026-12-11 (R20) — V1 PASSED.** T3 is still not authorized. Evidence produced for the R19 inputs: The calculator estimates were rebuilt on 2026-12-11 for the input specification accepted in R18 (`v1-pricing-calculator-inputs.md` at commit `9a98d9e`) as amended by the phase-1 cost reductions the founder accepted in R19 (D-91). They are saved as Low, Expected and High estimates with public share links and exported as CSV, PDF and JSON. The founder accepted these figures in R20, so V1 passed (D-24a; inputs §1 step 9). **T3 still needs its own authorization.** R20 also set CloudWatch Logs retention to 30 days with daily S3 exports kept 180 days (D-91 item 8): about 0.4 USD/month below the Expected figures here (CloudWatch storage about 0.09 instead of 0.54; S3 exports, gzip, about 0.06); not re-run. No AWS account was used, no resources were created and no AWS costs were incurred: the AWS Pricing Calculator is a public web tool that needs no sign-in.

The first run, with the R18 inputs (Expected total 120.35 USD/month), led the founder to ask for a cost-effective phase 1 and is **superseded** (§8). Its evidence is kept in `v1-evidence/r18-inputs/`.

**Run by:** Claude (automated through the calculator's web interface with a headless browser), 2026-12-11, for the founder. **Region:** Asia Pacific (Mumbai) `ap-south-1` for every regional service; CloudFront priced for the region "India". **Pricing model:** On-Demand everywhere. **Currency:** USD per month, excluding GST.

**What changed from the R18 inputs (D-91):** RDS `db.t4g.micro` in production and staging (P3, S3); canary every 15 minutes, so 2,880 runs and 2,880 canary Lambda invocations (P11, P17b) and 135,000 S3 PUTs (P5); 12 production custom metrics, 12 alarms and no dashboard (P11); staging metric-months 1 / 2 / 4 (S6); the staging Elastic IP billed only while staging runs (S2, now priced outside the calculator, M13). **Unchanged:** CloudWatch log retention 180 days, because R19 item R8 is held (register §2.4); every other quantity.

---

## 1. Evidence

| Scenario | Calculator monthly total (USD) | Shareable link (saved from the Share dialog) | Exports in this repository |
|---|---|---|---|
| Low | 62.66 | https://calculator.aws/#/estimate?id=07fb0c5e47da79aeaf7e76b0040b7b59c3d9d8af | `v1-evidence/r19-inputs/Menuly-V1-Low.{csv,pdf,json}` |
| Expected | 71.76 | https://calculator.aws/#/estimate?id=5db7ce5703cd21173289981ee09ede2aa2b16857 | `v1-evidence/r19-inputs/Menuly-V1-Expected.{csv,pdf,json}` |
| High | 103.12 | https://calculator.aws/#/estimate?id=b6195c9f081476bed38690ae2aafd88af78235f0 | `v1-evidence/r19-inputs/Menuly-V1-High.{csv,pdf,json}` |

- The calculator states that a public share link **expires after one year** (about 2027-12-11). The exports are the durable record; `v1-evidence/r19-inputs/SHA256SUMS` holds their checksums, and `.gitattributes` keeps the files byte-for-byte.
- Each JSON export also carries its own share URL (`Metadata.Share Url`), created by the calculator at export time: Low https://calculator.aws/#/estimate?id=9d79458399a62b277e9291ab3ab386dc5aad8cab, Expected https://calculator.aws/#/estimate?id=1b1375a2e38ed969291993751aee94e5949dfaaa, High https://calculator.aws/#/estimate?id=dc8ab34b0949d674192b2f02f66ce8e78b098e73. All six links were reopened after saving; each showed the same monthly total as its export.

### 1.1 Deviations from the run procedure (inputs §1), reported

| Procedure step | What was done | Effect |
|---|---|---|
| Step 1: name the estimate `Menuly V1 — <date>` | The estimates kept the calculator's default name **"My Estimate"**; the scenario is identified by the file names and the links above | None on figures |
| Step 2: three groups (Production, Staging, Account-level) | **Production** and **Staging** groups only. The Account-level group (A1 AWS Budgets, two budgets without actions) was not created | A1 is recorded as 0, as in doc 10 (≈ 0). Whether budgets without actions are free stays a check (§6) |
| Step 6: Expected first, then copies | Each scenario was built from scratch by the same script with the scenario's values (inputs §4) | Same inputs; avoids a copy carrying a stale value |
| P1b and S1b EBS hours | The calculator's EBS form rejects 0.5 hours, so the Low P1b root-volume line was entered as 1 hour | Under 0.01 USD |
| S1 | Two lines: instance hours, and the 30 GB root volume for 730 hours (separate EBS line), because the EC2 form prorates EBS by instance hours and the volume is billed while stopped | Matches the input |
| S2 (staging Elastic IP) | Not entered in the calculator: its public IPv4 field takes a number of addresses but no hours. Priced outside the calculator as M13 (hours × 0.005 USD) | Included in the staging totals |
| Rows with a zero published price (P9 SSM, P12 management events, P15 ECS, P18, P19, ACM, alias queries, gateway endpoint) | Not entered, as the inputs require | None |

---

## 2. Calculator figures by line (USD/month)

Figures are the calculator's, rounded to cents (the CSV holds the unrounded values). Components the calculator lists twice for one entry (P2's empty VPC component; P5's and S5's zero data-transfer component; S9's secret and its Lambda) are summed into one line.

**Production group**

| Line | Low | Expected | High |
|---|---|---|---|
| P1 EC2 `t4g.small`, 730 h, 30 GB gp3, 1 GB out | 11.03 | 11.03 | 11.03 |
| P1b temporary replacement EC2 (0.5 / 1 / 4 h) | 0.01 | 0.01 | 0.04 |
| P1b temporary replacement root volume | 0.00 | 0.00 | 0.03 |
| P2 Elastic IP (1 public IPv4 × 730 h) | 3.65 | 3.65 | 3.65 |
| P3 RDS **`db.t4g.micro`** Single-AZ, 20 GB gp3 (+ 20 GB backup High) | 17.95 | 17.95 | 19.85 |
| P4 CloudFront, India (20 / 50 / 150 GB; 1.2 / 2.5 / 8 M HTTPS) | 3.62 | 8.45 | 25.95 |
| P5 S3 Standard (35 / 60 / 120 GB; 135,000 PUT; 320,000 GET) | 1.68 | 2.30 | 3.80 |
| P6 Route 53 (1 zone; 0.05 / 0.1 / 1 M billable queries) | 0.52 | 0.54 | 0.90 |
| P7 SES (3,000 emails) | 0.30 | 0.30 | 0.30 |
| P8 KMS production key (50,000 requests) | 1.15 | 1.15 | 1.15 |
| P10 ECR (3 GB) | 0.30 | 0.30 | 0.30 |
| P11 CloudWatch (**12** metrics, **12** alarms, **no** dashboard, 1 / 3 / 10 GB logs, **2,880** canary runs) | 10.20 | 11.55 | 16.27 |
| P12b CloudTrail S3 data events (20,000 / 45,000 / 450,000) | 0.02 | 0.04 | 0.45 |
| P13 SNS (500 email notifications) | 0.00 | 0.00 | 0.00 |
| P14 EventBridge Scheduler (< 1,000) | 0.00 | 0.00 | 0.00 |
| P16 Secrets Manager (1 secret, 5,000 calls) | 0.43 | 0.43 | 0.43 |
| P17 Lambda, certificate renewal | 0.01 | 0.01 | 0.01 |
| P17b Lambda, canary runtime (**2,880** × 30 s × 1,024 MB) | 1.44 | 1.44 | 1.44 |
| **Production, calculator** | **52.31** | **59.15** | **85.61** |

**Staging group**

| Line | Low | Expected | High |
|---|---|---|---|
| S1 EC2 `t4g.small` instance hours (60 / 120 / 250 h) | 0.67 | 1.34 | 2.80 |
| S1 root volume 30 GB gp3 × 730 h (billed while stopped) | 2.74 | 2.74 | 2.74 |
| S1b temporary replacement EC2 (1 / 2 / 6 h) | 0.01 | 0.02 | 0.07 |
| S1b temporary replacement root volume | 0.00 | 0.00 | 0.03 |
| S3 RDS **`db.t4g.micro`** (60 / 120 / 250 h) + 20 GB gp3 for the month | 3.88 | 5.14 | 7.87 |
| S4 CloudFront (1 GB, 50,000 requests) | 0.17 | 0.17 | 0.17 |
| S5 S3 (5 GB; 10,000 PUT; 20,000 GET) | 0.18 | 0.18 | 0.18 |
| S6 CloudWatch (**1 / 2 / 4** metric-months, 6 alarms, 0.5 GB logs) | 1.24 | 1.54 | 2.14 |
| S7 KMS staging key (10,000 requests) | 1.03 | 1.03 | 1.03 |
| S8 SES (200 emails) | 0.02 | 0.02 | 0.02 |
| S9 Secrets Manager (1 secret) and certificate renewal Lambda | 0.41 | 0.41 | 0.41 |
| S10 CloudTrail S3 data events (2,000 / 5,000 / 50,000) | 0.00 | 0.01 | 0.05 |
| **Staging, calculator** | **10.35** | **12.60** | **17.50** |

**Calculator totals:** Low 62.66 · Expected 71.76 · High 103.12 (the share links show the same totals).

---

## 3. Lines added outside the calculator (baseline completion)

The calculator cannot take some accepted inputs, and in two places it applies a free allowance that the baseline must not subtract (inputs §1 step 7). These lines were priced from the **AWS Price List API** (`pricing.us-east-1.amazonaws.com`, public offer files for `ap-south-1`; CloudFront offer published 2026-10-19, EC2 2026-12-11, RDS, VPC and CloudWatch 2026-12-10) and added to the group totals. The R18 run's dashboard line (3.00) is gone: D-91 has no dashboard.

| # | Line | Basis (unit price) | Low | Expected | High |
|---|---|---|---|---|---|
| M1 | CloudFront Functions, production (P4) | 1.2 / 2.5 / 8 M invocations × 0.10 USD per million, full quantity (the offer's first 2 M at 0 USD is treated as a free allowance and excluded) | 0.12 | 0.25 | 0.80 |
| M2 | KeyValueStore reads, production (P4) | 1.1 / 2.25 / 7.2 M × 0.03 USD per million, full quantity (first 2 M at 0 USD excluded likewise) | 0.03 | 0.07 | 0.22 |
| M3 | EC2 T4g surplus CPU credits (P1) | 0 / 0 / 100 vCPU-h × 0.04 USD | 0.00 | 0.00 | 4.00 |
| M4 | RDS T4g CPU credits (P3) | 0 / 0 / 20 vCPU-h × 0.075 USD | 0.00 | 0.00 | 1.50 |
| M6 | CloudWatch canary runs (P11) | 100 runs × 0.0017 USD; the calculator deducts 100 free runs (§3.1) | 0.17 | 0.17 | 0.17 |
| M7 | CloudWatch Logs storage beyond the first month (P11) | Accepted input, unchanged (180-day retention; R19 item R8 held): 6 / 18 / 60 GB-month × 0.03 USD, less the one month of compressed storage the calculator already includes (15 % of ingestion) | 0.18 | 0.53 | 1.75 |
| M8 | Temporary public IPv4, production (P1b) | 2 addresses × 0.5 / 1 / 4 h × 0.005 USD | 0.01 | 0.01 | 0.04 |
| M9 | SNS email notifications (P13) | 500 × 2.00 USD per 100,000; the calculator shows 0.00 (free allowance) | 0.01 | 0.01 | 0.01 |
| | **Production additions** | | **0.51** | **1.03** | **8.49** |
| M10 | CloudFront Functions and KeyValueStore, staging (S4) | 50,000 × 0.10 USD/M + 45,000 × 0.03 USD/M | 0.01 | 0.01 | 0.01 |
| M11 | CloudWatch Logs storage beyond the first month, staging (S6) | 3 GB-month × 0.03 USD, less the calculator's first month | 0.09 | 0.09 | 0.09 |
| M12 | Temporary public IPv4, staging (S1b) | 2 addresses × 1 / 2 / 6 h × 0.005 USD | 0.01 | 0.02 | 0.06 |
| M13 | **Staging Elastic IP while staging runs (S2, D-91)** | 1 address × 60 / 120 / 250 h × 0.005 USD; the calculator's public IPv4 field has no hours | 0.30 | 0.60 | 1.25 |
| | **Staging additions** | | **0.40** | **0.71** | **1.40** |

Rounded to cents per line; the totals in §4 use unrounded values. M3 and M4 apply only if T3 chooses unlimited CPU credit mode (doc 10 §6.4); they are in High as the inputs specify. RDS T4g CPU credits are priced per vCPU-hour, the same for `db.t4g.micro` as for `db.t4g.small`.

### 3.1 How the calculator's CloudWatch figures were reconciled

P11 was rebuilt from the Price List unit prices for `ap-south-1` (custom metric 0.30, standard alarm 0.10, log ingestion 0.67 per GB, log storage 0.03 per GB-month, canary run 0.0017): 12 × 0.30 + 12 × 0.10 + ingestion × (0.67 + 0.15 × 0.03) + (2,880 − 100) × 0.0017 matches the calculator's figure to within 0.01 USD in all three scenarios. So the calculator charges all 12 metrics and 12 alarms, adds one month of log storage at 15 % compression, and deducts 100 free canary runs (restored by M6). S6 reconciles as metric-months × 0.30 + 6 × 0.10 + 0.5 GB × 0.6745, with no free allowance.

### 3.2 Checks that the calculator applied no other free allowance

| Line | Check | Result |
|---|---|---|
| P3 RDS | 730 h × 0.021 + 20 GB × 0.131 = 17.95 | Matches the Price List (`db.t4g.micro` 0.021/h) |
| S3 RDS | 120 h × 0.021 + 2.62 = 5.14 (Expected) | Storage billed for the whole month while stopped |
| P4 CloudFront | 50 GB × 0.109 + 2.5 M × 0.012 per 10,000 = 8.45 | Full price; no free allowance applied |
| P8, S7 KMS | 1.00 + 50,000 × 0.03 per 10,000 = 1.15; 1.00 + 0.03 = 1.03 | No free requests deducted |
| P17b Lambda | 2,880 × 30 s × 1 GB = 86,400 GB-s × 0.0000166667 + requests = 1.44 | No free compute deducted |

---

## 4. Totals and comparison with doc 10 §0

**Baseline totals (calculator + §3 additions; free allowances and credits excluded):**

| Group | Doc 10 §0 before R19 | Doc 10 §0 revised for D-91 (estimate) | Low | Expected | High | R18 run, Expected (superseded) |
|---|---|---|---|---|---|---|
| Production | ≈ 79–103 | ≈ 55–73 | **52.82** | **60.19** | **94.10** | 100.27 |
| Staging (stopped when idle) | ≈ 15–30 | about 11–22 | **10.76** | **13.31** | **18.91** | 20.08 |
| Account-level | ≈ 0 | ≈ 0 | 0.00 | 0.00 | 0.00 | 0.00 |
| **Total** | **≈ 94–133** | **≈ 66–95** | **63.58** | **73.50** | **113.00** | 120.35 |
| Of which CloudTrail S3 data events (P12b + S10) | — | — | 0.02 | 0.05 | 0.50 | 0.05 |
| Calculator only (before §3) | — | — | 62.66 | 71.76 | 103.12 | 116.21 |

**Saving from D-91 (baseline, R18 run minus this run):** Low 45.28 · Expected 46.85 · High 50.13 USD/month.

**Doc 10 §0 lines against the Expected figures:**

| Doc 10 §0 line | Doc 10 (revised for D-91) | Calculator Expected (with §3) | Lines | Within range? |
|---|---|---|---|---|
| EC2 `t4g.small` | ≈ 8–9 | 8.30 (instance, 1 GB out, temporary capacity) | P1, P1b | Yes |
| gp3 root volume 30 GB | ≈ 2–3 | 2.74 | P1 | Yes |
| 1 Elastic IP | ≈ 3.65 | 3.66 (incl. temporary addresses) | P2, M8 | Yes |
| RDS `db.t4g.micro` + 20 GB + PITR | ≈ 18–21 | 17.95 (High 21.35) | P3, M4 | Yes |
| CloudFront | ≈ 4–8 (§2) | 8.77 (High 26.97) | P4, M1, M2 | Expected 10 % above |
| S3 | ≈ 1–3 | 2.30 | P5 | Yes |
| Route 53 | ≈ 1 | 0.54 | P6 | Below |
| SES | ≈ 0–1 | 0.30 | P7 | Yes |
| Secrets Manager + renewal Lambda | ≈ 0.5–1 | 0.44 | P16, P17 | Slightly below |
| KMS | ≈ 1 | 1.15 | P8 | Yes |
| ECR | ≈ 0.5 | 0.30 | P10 | Below |
| Observability (CloudWatch, canary, CloudTrail) | ≈ 15–20 (doc 09 §10 as revised) | 13.74 (Low 12.02, High 20.10) | P11, M6, M7, P17b, P12b, P13, M9 | Expected 8 % below; within 20 % |
| ECS, SSM, EventBridge | 0 | 0.00 | P9, P14, P15 | Yes |

### 4.1 Differences of more than 20 % from doc 10, with cause

A difference is listed when a calculator figure is more than 20 % above the upper bound or more than 20 % below the lower bound of the doc 10 range it is compared with. As the inputs note, 20 % is a prompt for explanation, not an acceptance rule.

| # | Item | Doc 10 range compared | Calculator | Difference | Cause |
|---|---|---|---|---|---|
| D1 | Production total, High | ≈ 55–73 (revised for D-91) | 94.10 | +29 % over 73 | The High scenario is a stress case: 150 GB and 8 M requests (three times doc 10's 30–50 GB basis), 10 GB of logs, unlimited-mode CPU credits (EC2 4.00, RDS 1.50) and 20 GB of RDS backup beyond the free allowance. Doc 10's range is for expected pilot usage. CloudFront alone is about 19 above doc 10's top |
| D2 | CloudFront, High | ≈ 4–8 | 26.97 | +237 % over 8 | Traffic volume of the High scenario (D1). Expected is 8.77, 10 % over |
| D3 | Total, Expected, against doc 10 §0 **before** R19 | ≈ 94–133 | 73.50 | 22 % below 94 | The intended effect of D-91 (RDS `db.t4g.micro`, 15-minute canary, 12 metrics, 12 alarms, no dashboard, staging Elastic IP only while running). Against the revised range (≈ 66–95) Expected is inside |
| D4 | Route 53 | ≈ 1 | 0.54 | −46 % | Doc 10 rounded up; the zone is 0.50 and billable queries are few (alias queries free) |
| D5 | ECR | ≈ 0.5 | 0.30 | −40 % | 3 GB at 0.10 per GB-month |

Not over 20 %: the total in High (113.00, +19 % over the revised 95); production Low (52.82) and staging Low (10.76), 4 % and 2 % below their revised ranges; observability in Low (12.02, 20 % below 15, just inside the threshold). D4 and D5 are small absolute amounts and do not change any group total materially.

### 4.2 Observations for the founder (reported, not decided)

1. **Expected falls from 120.35 to 73.50 USD/month** (production 100.27 → 60.19, staging 20.08 → 13.31), close to the projection of about 74 given when R1–R8 were proposed.
2. **RDS is now the largest line** (17.95 in production), followed by EC2 with its root volume (11.03), CloudFront (8.77) and observability (13.74). The canary costs 6.34 (runs 4.90 plus Lambda 1.44), down from 19.01.
3. **About 8 USD/month of staging is billed whatever the hours** (root volume 2.74, RDS storage 2.62, KMS key 1.03, alarms 0.60, Secrets Manager 0.40, CloudWatch logs 0.34, one metric-month 0.30): the remaining cost of keeping staging in the production shape (D-24b).
4. **The `db.t4g.micro` choice depends on V3** (§6 item 7). If V3 shows it is too small, the instance-class change to `db.t4g.small` adds about 15.3 USD/month in production and about 2.5 in staging (Expected hours).
5. **In High, the calculator's total (103.12) is 0.01 USD above the sum of its lines (103.11)**, a rounding effect inside the calculator; §4 uses the sum of the lines plus §3.
6. **KeyValueStore API operations** (1 USD per 1,000 writes, from the Price List) are not in the inputs. Writes happen only when a slug is retired (D-02), a few per month, so under 0.01 USD; not added.
7. **Inconsistency already reported in inputs §2d** stays open: no component publishes the replacement run-record age metric. The cost line does not depend on the choice.
8. **Item R8** (log retention) was held during this run; the figures keep 180 days in CloudWatch Logs. R20 decided 30 days plus S3 exports (about −0.4 USD/month).

---

## 5. Free tier effect (outside the baseline; not used in the comparison)

Indicative only. Whether each allowance applies to the Menuly account (and whether the account has new-account credits) is **not verified**; no AWS account was used.

| Allowance (if it applies to the account) | Lines affected | Indicative effect, Expected (USD/month) |
|---|---|---|
| CloudFront always-free allowance (1 TB out, 10 M requests, 2 M Functions invocations, 2 M KeyValueStore reads) | P4, S4, M1, M2, M10 | about −8.9 |
| CloudWatch free allowance (10 metrics, 10 alarms, 5 GB logs, 100 canary runs) | P11, S6, M6 | about −6.5 (applied once per account, across both groups) |
| Lambda free allowance (400,000 GB-s, 1 M requests) | P17b, P17, S9 | about −1.5 |
| KMS free requests (20,000 per month) | P8, S7 | −0.06 |
| SNS, SES, EventBridge Scheduler allowances | P13, P7, P14 | about −0.3 |
| Data transfer out to internet (100 GB per month across services) | P1 | −0.1 |
| New-account credits | — | Record if any; excluded because they expire |
| **Indicative total** | | **about −17** |

---

## 6. Validation checks still required (not done)

1. The canary's actual memory and duration (P17b assumes 1,024 MB and 30 s per run).
2. The canary's actual artifact count per run (P5 assumes about 3 objects).
3. The metrics the canary actually publishes (inputs §2d assumes the 3 default metrics only), and the Synthetics retry setting assumed by doc 09 §5.5 (a retry is billed as a run).
4. Whether AWS Budgets without actions carry a charge (A1), and whether RDS event subscriptions carry a charge (doc 09 §7.2, backups).
5. The account's GST treatment and billing entity (excluded from the AWS total).
6. ECS on the EC2 launch type adds no charge (register: confirm in the calculator). It was **not entered** in the calculator because its published price is zero, so the calculator run does not confirm it; the basis stays the AWS ECS pricing page (checked 2026-12-10).
7. **New with D-91:** `db.t4g.micro` (1 GiB) holds the pilot workload: memory, connection count with the API and worker pools, CPU credit balance during migrations and the nightly rollup (V3 on staging). Upgrade path: an instance-class change to `db.t4g.small` (a few minutes of downtime on Single-AZ), which adds about 15.3 USD/month in production.

---

## 7. What the founder is asked to decide

1. Accept, or reject with reasons, the figures in §4 (calculator totals with the §3 additions) as the V1 evidence for D-24 as amended by D-91. Acceptance completes V1 only; it does not authorize T3, which needs its own authorization (D-24a).
2. Held item R8 (30-day log retention): decided in R20 as 30 days in CloudWatch Logs plus daily S3 exports kept 180 days (D-91 item 8).

**Founder decision (R20, 2026-12-11):** item 1 accepted, V1 passed; item 2 decided as above.

---

## 8. Superseded run (R18 inputs)

The first calculator run on 2026-12-11 used the inputs accepted in R18 (before D-91). Totals with the same kind of §3 additions (including a 3.00 dashboard line): Low 108.86, Expected 120.35, High 163.13 USD/month (calculator alone 105.24 / 116.21 / 151.50; production Expected 100.27, staging Expected 20.08). Links: Low https://calculator.aws/#/estimate?id=037cc28031c9aa1e91d886082f5d4ebb6a5ef121 · Expected https://calculator.aws/#/estimate?id=a94939697ca631902e7b7d02d94eb10b0ef9a85f · High https://calculator.aws/#/estimate?id=7db58c8dc054519558d5ea6c2624e575891ecec8. Exports and checksums: `v1-evidence/r18-inputs/`. That run is **not** the V1 evidence; it is kept as the record that led to D-91. An earlier trial link (`a7a6b7d5…`, one KMS entry only) created while testing the automation is not evidence either.
