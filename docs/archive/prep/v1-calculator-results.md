# V1 — AWS Pricing Calculator results (evidence)

> **Superseded by D-95 (R27, 2026-12-11; confirmed by the founder in R28).** The founder asked for a total AWS cost below ₹4,000 a month without staging. The infrastructure this document describes (staging, RDS, ECS, CloudFront, Secrets Manager, CloudWatch Logs) is replaced by the single-instance design in [`../10-aws-infrastructure-options.md`](../10-aws-infrastructure-options.md). This file is kept unchanged below as history; its statuses describe the time they were written. Gate V1 is reopened for the D-95 configuration; its estimate is doc 10 §0.

**Status: CURRENT EVIDENCE FOR THE ₹6,000/MONTH COST TARGET (R22, D-92).** V1 **passed** on 2026-12-11 (R20), when the founder accepted the R19-input figures (Expected 73.50 USD/month, §8). In R22 the founder asked for a monthly AWS cost below ₹6,000 and delegated the changes. D-92 records them, and this run prices the resulting configuration. It is reported to the founder; V1 stays passed, because these figures are lower than the accepted ones. T3 was authorized later (R23, 2026-12-11) paused by the founder for the documentation review (R24) and resumed (R26). The founder confirmed D-92 as written in R25. No AWS account was used, nothing was provisioned or purchased, and no AWS costs were incurred: the AWS Pricing Calculator is a public web tool that needs no sign-in.

**Run by:** Claude (automated through the calculator's web interface with a headless browser), 2026-12-11, for the founder. **Region:** Asia Pacific (Mumbai) `ap-south-1` for every regional service; CloudFront priced for the region "India". **Currency:** USD per month, excluding GST unless a column says otherwise.

**What changed from the R19 inputs (D-92):**
- Production EC2 under a **1-year EC2 Instance Savings Plan, no upfront** (P1), and production RDS as a **1-year reserved instance, no upfront** (P3). Both are bought at production launch (T15), after V3. Temporary capacity and staging stay On-Demand.
- CloudFront **36 GB** Expected (was 50), from the page-weight budget (P4).
- The Synthetics canary is replaced by a **Lambda uptime check every 5 minutes** (P11, P14, P17b; fewer S3 writes in P5).
- **9 custom metrics** (was 12).
- ECR keeps the **last 10 releases** (P10).
- **Staging on demand**: **60 h** Expected (was 120). Root volume, RDS storage, alarms and the Elastic IP exist only for those hours (S1–S6).
- Unchanged: everything else. The CloudWatch Logs 30-day retention with S3 exports (D-91 item 8, R20) is now priced (M7, M11).

---

## 1. Target check

| | Low | Expected | High |
|---|---|---|---|
| Baseline, USD/month before GST (§4) | 43.20 | **50.16** | 87.87 |
| ₹ at the planning rate ₹100/USD, **with 18 % GST** | ₹5,098 | **₹5,919** | ₹10,369 |
| ₹ at ₹96.5/USD (mid-2026 market data), with 18 % GST | ₹4,920 | ₹5,712 | ₹10,006 |
| ₹ at ₹100/USD, before GST (if GST is recovered as input tax credit) | ₹4,320 | ₹5,016 | ₹8,787 |
| **Below ₹6,000 (with GST, ₹100/USD)?** | Yes | **Yes** | No (stress scenario) |

- **Target basis:** Expected pilot usage, production and staging together, including GST. The ₹100/USD planning rate is above the mid-2026 market rate of about ₹96.5/USD, to leave margin for rupee movement and the billing entity's exchange rate. Whether GST is recovered depends on the legal entity and its registration (D-33, open).
- **High is a stress scenario** (three times the traffic, 10 GB of logs, CPU credits). It is above the target by design; the account-level budget alert (D-92) warns before that happens.
- **Free tiers and credits are not used** in these figures; they would lower the real bill (§6).

---

## 2. Evidence

| Scenario | Calculator monthly total (USD) | Shareable link (saved from the Share dialog) | Exports in this repository |
|---|---|---|---|
| Low | 45.10 | https://calculator.aws/#/estimate?id=828c50a57fc4a4899596d2e50644bd11941e3c3f | `v1-evidence/r22-inputs/Menuly-V1-Low.{csv,pdf,json}` |
| Expected | 51.51 | https://calculator.aws/#/estimate?id=d716f398701409e309a481468ab0d1410ee6bc25 | `v1-evidence/r22-inputs/Menuly-V1-Expected.{csv,pdf,json}` |
| High | 82.06 | https://calculator.aws/#/estimate?id=121e391f3ac998cf0f5c12bb77f0e1465f7075c2 | `v1-evidence/r22-inputs/Menuly-V1-High.{csv,pdf,json}` |

- **Link expiry:** public share links expire after one year (about 2027-12-11). The exports are the durable record. `v1-evidence/r22-inputs/SHA256SUMS` holds their checksums.
- **Export-time links:** each JSON export also carries its own share URL, created at export time: Low https://calculator.aws/#/estimate?id=cecfbd238c25849eb32fc0e67e0dbac123d82f2f, Expected https://calculator.aws/#/estimate?id=73713a744986530d27952c11b05288b84cacfac7, High https://calculator.aws/#/estimate?id=1ee59da225beaa312e76ab861996d814de481b4f.
- **Links reopened:** all six links were reopened after saving. Each showed the same monthly total as its export, except that the High links show 82.05 where the export says 82.06 (a rounding difference inside the calculator).

### 2.1 Deviations and calculator limits, reported

| Item | What was done | Effect |
|---|---|---|
| Estimate name and groups | The calculator's default name "My Estimate"; Production and Staging groups only. Account-level (two AWS Budgets plus the D-92 target budget) not entered | Budgets without actions assumed free (verify, §7) |
| Expected first, then copies | Each scenario built from scratch by the same script (inputs §4) | Same inputs |
| P1 Savings Plan | The calculator's "EC2 Instance Savings Plans, 1 year, No upfront" option for `t4g.small` | The calculator applies the plan rate to the full 730 h |
| P3 reservation | RDS "Reserved, 1yr, No Upfront" for `db.t4g.micro` Single-AZ | Matches the Price List (0.0165 USD/h) |
| S2 staging Elastic IP | The calculator's public IPv4 field takes no hours | Priced outside it (M13) |
| S3 staging RDS storage | The calculator bills storage for the whole month and refuses less than 20 GB | Corrected for the hours staging exists (M14); snapshot storage while destroyed added (M15). This is a calculator limit, not a free allowance |
| S6 staging alarms | Alarms exist only while staging exists; the calculator takes whole alarms per month | Priced outside it by hours (M16) |
| Zero-price rows (SSM, CloudTrail management events, ECS, origin groups, ACM, alias queries, gateway endpoint) | Not entered | None |

---

## 3. Calculator figures by line (USD/month)

The figures are the calculator's, rounded to cents; the CSV files hold the unrounded values.

**Production group**

| Line | Low | Expected | High |
|---|---|---|---|
| P1 EC2 `t4g.small`, **EC2 Instance Savings Plan 1 yr no upfront**, 730 h, 30 GB gp3, 1 GB out | 8.03 | 8.03 | 8.03 |
| P1b temporary replacement EC2 (0.5 / 1 / 4 h) | 0.01 | 0.01 | 0.04 |
| P1b temporary replacement root volume | 0.00 | 0.00 | 0.03 |
| P2 Elastic IP (1 public IPv4 × 730 h) | 3.65 | 3.65 | 3.65 |
| P3 RDS `db.t4g.micro` Single-AZ, **reserved 1 yr no upfront**, 20 GB gp3 (+ 20 GB backup High) | 14.66 | 14.66 | 16.56 |
| P4 CloudFront, India (20 / **36** / 150 GB; 1.2 / 2.5 / 8 M HTTPS) | 3.62 | 6.92 | 25.95 |
| P5 S3 Standard (35 / 60 / 120 GB; 125,000 PUT; 320,000 GET) | 1.63 | 2.25 | 3.75 |
| P6 Route 53 (1 zone; 0.05 / 0.1 / 1 M billable queries) | 0.52 | 0.54 | 0.90 |
| P7 SES (3,000 emails) | 0.30 | 0.30 | 0.30 |
| P8 KMS production key (50,000 requests) | 1.15 | 1.15 | 1.15 |
| P10 ECR (**1.5 GB**, last 10 releases) | 0.15 | 0.15 | 0.15 |
| P11 CloudWatch (**9** metrics, 12 alarms, no dashboard, 1 / 3 / 10 GB logs, **no canary**) | 4.57 | 5.92 | 10.64 |
| P12b CloudTrail S3 data events (20,000 / 45,000 / 450,000) | 0.02 | 0.04 | 0.45 |
| P13 SNS (500 email notifications) | 0.00 | 0.00 | 0.00 |
| P14 EventBridge Scheduler (**10,000**, incl. 8,640 uptime checks) | 0.00 | 0.00 | 0.00 |
| P16 Secrets Manager (1 secret, 5,000 calls) | 0.43 | 0.43 | 0.43 |
| P17 Lambda, certificate renewal | 0.01 | 0.01 | 0.01 |
| P17b Lambda, **uptime check** (8,640 × 5 s × 256 MB) | 0.18 | 0.18 | 0.18 |
| **Production, calculator** | **38.94** | **44.26** | **72.24** |

**Staging group**

| Line | Low | Expected | High |
|---|---|---|---|
| S1 EC2 `t4g.small`, staging on demand (**30 / 60 / 120 h**) | 0.34 | 0.67 | 1.34 |
| S1 root volume 30 GB gp3 × the staging hours | 0.11 | 0.22 | 0.44 |
| S1b temporary replacement EC2 (1 / 2 / 6 h) | 0.01 | 0.02 | 0.07 |
| S1b temporary replacement root volume | 0.00 | 0.00 | 0.03 |
| S3 RDS `db.t4g.micro` (**30 / 60 / 120 h**) + 20 GB gp3 for the whole month (corrected in M14) | 3.25 | 3.88 | 5.14 |
| S4 CloudFront (1 GB, 50,000 requests) | 0.17 | 0.17 | 0.17 |
| S5 S3 (5 GB; 10,000 PUT; 20,000 GET) | 0.18 | 0.18 | 0.18 |
| S6 CloudWatch (1 / 1 / 2 metric-months, 0.5 GB logs; alarms in M16) | 0.64 | 0.64 | 0.94 |
| S7 KMS staging key (10,000 requests) | 1.03 | 1.03 | 1.03 |
| S8 SES (200 emails) | 0.02 | 0.02 | 0.02 |
| S9 Secrets Manager (1 secret) and certificate renewal Lambda | 0.41 | 0.41 | 0.41 |
| S10 CloudTrail S3 data events (2,000 / 5,000 / 50,000) | 0.00 | 0.01 | 0.05 |
| **Staging, calculator** | **6.16** | **7.25** | **9.82** |

**Calculator totals:** Low 45.10 · Expected 51.51 · High 82.06.

---

## 4. Lines priced outside the calculator, and totals

Priced from the AWS Price List API for `ap-south-1` (offer files of 2026-10-19 to 2026-12-11). Free allowances are excluded, as the inputs require.

| # | Line | Basis | Low | Expected | High |
|---|---|---|---|---|---|
| M1 | CloudFront Functions, production (P4) | 1.2 / 2.5 / 8 M invocations × 0.10 USD per million, full quantity (the offer's first 2 M at 0 USD treated as a free allowance and excluded) | 0.12 | 0.25 | 0.80 |
| M2 | KeyValueStore reads, production (P4) | 1.1 / 2.25 / 7.2 M × 0.03 USD per million, full quantity | 0.03 | 0.07 | 0.22 |
| M3 | EC2 T4g surplus CPU credits (P1) | 0 / 0 / 100 vCPU-h × 0.04 USD | 0.00 | 0.00 | 4.00 |
| M4 | RDS T4g CPU credits (P3) | 0 / 0 / 20 vCPU-h × 0.075 USD | 0.00 | 0.00 | 1.50 |
| M7 | CloudWatch Logs: 30 days stored plus daily exports kept 180 days in S3 (D-91 item 8) | CloudWatch: ingestion (1 / 3 / 10 GB) × 0.03 USD for one month stored, less the month the calculator already includes (15 % of ingestion); S3: gzip exports at about 15 % of ingestion × 6 months × 0.025 USD | 0.05 | 0.14 | 0.48 |
| M8 | Temporary public IPv4, production (P1b) | 2 addresses × 0.5 / 1 / 4 h × 0.005 USD | 0.01 | 0.01 | 0.04 |
| M9 | SNS email notifications (P13) | 500 × 2.00 USD per 100,000; the calculator shows 0.00 (free allowance) | 0.01 | 0.01 | 0.01 |
| M17 | EventBridge Scheduler invocations (P14) | 10,000 × 1.00 USD per million; the calculator shows 0.00 (free allowance) | 0.01 | 0.01 | 0.01 |
| | **Production additions** | | **0.23** | **0.49** | **7.06** |
| M10 | CloudFront Functions and KeyValueStore, staging (S4) | 50,000 × 0.10 USD/M + 45,000 × 0.03 USD/M | 0.01 | 0.01 | 0.01 |
| M11 | CloudWatch Logs, staging: 30 days plus S3 exports | 0.5 GB as in M7 | 0.02 | 0.02 | 0.02 |
| M12 | Temporary public IPv4, staging (S1b) | 2 addresses × 1 / 2 / 6 h × 0.005 USD | 0.01 | 0.02 | 0.06 |
| M13 | Staging Elastic IP while staging exists (S2) | 1 address × 30 / 60 / 120 h × 0.005 USD | 0.15 | 0.30 | 0.60 |
| M14 | **Correction:** staging RDS storage exists only while staging exists (S3) | The calculator bills 20 GB × 0.131 USD for the whole month and refuses less than 20 GB; minus 2.62 × (1 − hours / 730). Not a free allowance | -2.51 | -2.40 | -2.19 |
| M15 | Staging snapshot storage while staging is destroyed (S3) | About 2 GB of data × 0.095 USD × (730 − hours) / 730 | 0.18 | 0.17 | 0.16 |
| M16 | Staging alarms while staging exists (S6) | 6 alarms × 0.10 USD × hours / 730 (pro rata, verify) | 0.02 | 0.05 | 0.10 |
| | **Staging additions** | | **-2.12** | **-1.83** | **-1.24** |

**Baseline totals (calculator + the lines above):**

| Group | Doc 10 §0 as revised in R19 | R19 figures, accepted (R20) | Low | Expected | High |
|---|---|---|---|---|---|
| Production | ≈ 55–73 | 60.19 (Expected) | **39.16** | **44.75** | **79.29** |
| Staging | about 11–22 | 13.31 | **4.04** | **5.42** | **8.58** |
| **Total** | **≈ 66–95** | **73.50** | **43.20** | **50.16** | **87.87** |
| Calculator only | — | 71.76 | 45.10 | 51.51 | 82.06 |

**Saving from D-92 (R19 figures minus these, Expected):** 23.34 USD/month (production 15.44, staging 7.89).

### 4.1 Checks against the Price List

| Line | Check | Result |
|---|---|---|
| P1 | 730 h × 0.0071 (EC2 Instance Savings Plan rate) + 30 GB gp3 2.74 + 1 GB out 0.11 = 8.03 | The plan rate equals the 1-year no-upfront Standard RI rate in the Price List |
| P3 | 730 h × 0.0165 + 20 GB × 0.131 = 14.66 | Matches the Price List reservation rate |
| P4 | 36 GB × 0.109 + 2.5 M × 0.012 per 10,000 = 6.92 | No free allowance applied |
| P11 | 9 × 0.30 + 12 × 0.10 + 3 GB × (0.67 + 0.15 × 0.03) = 5.92 (calculator) | Reconciles to within 0.01 |
| P17b | 8,640 × 5 s × 0.25 GB × 0.0000166667 + requests = 0.18 | No free compute deducted |

---

## 5. Comparison and observations

### 5.1 What changed against the accepted R19 figures (Expected, USD/month)

| Item | R19 (accepted) | R22 | Change | Cause (D-92 item) |
|---|---|---|---|---|
| Production EC2 with root volume (P1) | 11.03 | 8.03 | -2.99 | Savings Plan (5) |
| Production RDS (P3) | 17.95 | 14.66 | -3.29 | Reservation (5) |
| CloudFront with Functions and KeyValueStore (P4, M1, M2) | 8.77 | 7.24 | -1.53 | Page-weight budget, 36 GB (6) |
| Observability (P11, uptime check, scheduler, logs, CloudTrail) | 13.74 | 6.31 | -7.43 | Lambda uptime check instead of the canary (2), 9 metrics (3); log storage now priced at 30 days plus S3 exports |
| ECR and S3 (P10, P5) | 2.60 | 2.40 | -0.20 | 10 releases (7); no canary artifacts |
| **Staging** | 13.31 | 5.42 | -7.89 | On demand, 60 h (4) |
| **Total** | **73.50** | **50.16** | **-23.34** | |

Against doc 10 §0 as revised in R19 (production ≈ 55–73, staging about 11–22, total ≈ 66–95), every Expected figure is now below the range; the causes are the D-92 changes above, and doc 10 §0 is revised to these figures. No figure is above a doc 10 range except High, the stress scenario.

### 5.2 Observations (reported, not decided)

1. **The margin to the target is small:** ₹81 at ₹100/USD with GST (₹288 at ₹96.5/USD). For example, 10 GB more CDN transfer adds about 1.09 USD (about ₹129 with GST). The account-level budget (D-92) alerts at 80 % of the target and on a forecast above it.
2. **The 1-year commitments total about 207 USD** (EC2 about 62, RDS about 145), billed monthly. They continue for 12 months even if the pilot stops or the sizes change. Bought only at T15, after V3.
3. **Before production launch the bill is staging only:** about 5.42 USD at 60 h, and about 0.05 USD for every extra staging hour (a 200-hour validation month is about 12 USD).
4. **V3 sizing is the main risk to the target:** if V3 needs `db.t4g.small`, the reserved database rises by about 12 USD/month (0.033 instead of 0.0165 USD/h). The total would then be about 62 USD, above the target, and the target would need revisiting.
5. **The real bill is likely lower than the baseline** if the always-free allowances apply to the account (§6). The baseline does not count them.


---

## 6. Free tier effect (outside the baseline; indicative, unverified)

| Allowance (if it applies to the account) | Indicative effect, Expected (USD/month) |
|---|---|
| CloudFront always-free allowance (1 TB, 10 M requests, 2 M Functions invocations, 2 M KeyValueStore reads) | about −7.5 |
| CloudWatch free allowance (10 metrics, 10 alarms, 5 GB logs) | about −5.5 |
| Lambda, KMS, SNS, SES, Scheduler and data-transfer allowances | about −0.8 |
| **Indicative total** | **about −14** |

---

## 7. Checks still required (not done)

1. The uptime check detects a stopped origin, a broken snapshot and a wrong restaurant name, and its alarm fires on missing data (register §2.3, F20). Its actual duration and memory (P17b assumes 5 s and 256 MB).
2. Staging rebuild on demand in a recorded time (target ≤ 30 min) with RDS restored from the latest snapshot (T3).
3. Whether AWS Budgets without actions, RDS event subscriptions and alarms that exist only part of the month are charged as assumed (§2.1).
4. Before buying at T15: that the Savings Plan and the reservation match the sizes V3 confirms (size flexibility within the family, verify).
5. The page-weight budget holds in Lighthouse CI and in the pilot (average CDN bytes per menu visit ≤ 400 KB); if not, CloudFront rises by about 0.11 USD per extra GB.
6. Unchanged from earlier runs: `db.t4g.micro` sizing in V3; ECS on EC2 has no charge; GST treatment and billing entity.
7. **The first pilot bills against the budget** (register §2.3).

---

## 8. Superseded runs

- **R19 inputs (accepted in R20, V1 passed):** totals Low 63.58, Expected 73.50, High 113.00 USD/month. Links:
  - Low https://calculator.aws/#/estimate?id=07fb0c5e47da79aeaf7e76b0040b7b59c3d9d8af
  - Expected https://calculator.aws/#/estimate?id=5db7ce5703cd21173289981ee09ede2aa2b16857
  - High https://calculator.aws/#/estimate?id=b6195c9f081476bed38690ae2aafd88af78235f0

  Exports: `v1-evidence/r19-inputs/`. These are the figures the founder accepted; they stay the record of the V1 acceptance.
- **R18 inputs:** totals 108.86 / 120.35 / 163.13 USD/month. Exports: `v1-evidence/r18-inputs/`. This run led to D-91.
- **Trial link:** an earlier link (`a7a6b7d5…`) was made while testing the automation. It is not evidence.
