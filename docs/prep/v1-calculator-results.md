# V1 — AWS Pricing Calculator results (evidence for founder review)

**Status: EVIDENCE PRODUCED — AWAITING FOUNDER REVIEW AND ACCEPTANCE.** The calculator estimates for the accepted inputs (R18, `v1-pricing-calculator-inputs.md` as at commit `9a98d9e`) were built on 2026-12-11 in Low, Expected and High copies, saved with public share links and exported as CSV, PDF and JSON. **V1 is not completed.** It passes only when the founder accepts these figures (D-24a; inputs §1 step 9). **T3 stays blocked** and still needs its own authorization after that. No AWS account was used, no resources were created and no AWS costs were incurred: the AWS Pricing Calculator is a public web tool that needs no sign-in.

**Run by:** Claude (automated through the calculator's web interface with a headless browser), 2026-12-11, for the founder. **Region:** Asia Pacific (Mumbai) `ap-south-1` for every regional service; CloudFront priced for the region "India". **Pricing model:** On-Demand everywhere. **Currency:** USD per month, excluding GST.

---

## 1. Evidence

| Scenario | Calculator monthly total (USD) | Shareable link (saved from the Share dialog) | Exports in this repository |
|---|---|---|---|
| Low | 105.24 | https://calculator.aws/#/estimate?id=037cc28031c9aa1e91d886082f5d4ebb6a5ef121 | `v1-evidence/Menuly-V1-Low.{csv,pdf,json}` |
| Expected | 116.21 | https://calculator.aws/#/estimate?id=a94939697ca631902e7b7d02d94eb10b0ef9a85f | `v1-evidence/Menuly-V1-Expected.{csv,pdf,json}` |
| High | 151.50 | https://calculator.aws/#/estimate?id=7db58c8dc054519558d5ea6c2624e575891ecec8 | `v1-evidence/Menuly-V1-High.{csv,pdf,json}` |

- The calculator states that a public share link **expires after one year** (about 2027-12-11). The exports in `v1-evidence/` are the durable record; `v1-evidence/SHA256SUMS` holds their checksums, and `.gitattributes` keeps the files byte-for-byte.
- Each JSON export also carries its own share URL (`Metadata.Share Url`), created by the calculator at export time: Low `a8558b510dda3a25a2ffc7c4892aaeff8d09c13c`, Expected `5d6bf8b678d171cf2a2ad75b3f6aeca5df63bf3c`, High `c703978afb92b53ce309c8893fe5d49a7cf8fc12`. All six links were reopened after saving; each showed the same monthly total as its export and 32 services.
- An earlier trial link (`a7a6b7d5…`, one KMS entry only) was created while testing the automation. It is **not** evidence and should be ignored.

### 1.1 Deviations from the run procedure (inputs §1), reported

| Procedure step | What was done | Effect |
|---|---|---|
| Step 1: name the estimate `Menuly V1 — <date>` | The estimates kept the calculator's default name **"My Estimate"**; the scenario is identified by the file names and the links above | None on figures. Renaming later creates a new link |
| Step 2: three groups (Production, Staging, Account-level) | **Production** and **Staging** groups only. The Account-level group (A1 AWS Budgets, two budgets without actions) was not created | A1 is recorded as 0 below, as in doc 10 (≈ 0). Whether budgets without actions are free stays a check (inputs §2c) |
| Step 6: Expected first, then copies | Each scenario was built from scratch by the same script with the scenario's values (§4 of the inputs), rather than copied | Same inputs; avoids a copy carrying a stale value |
| P1b and S1b EBS hours | The calculator's EBS form rejects 0.5 hours, so the Low P1b root-volume line was entered as 1 hour (Low and Expected both show 0.00) | Under 0.01 USD |
| S1 | Entered as two lines: instance hours (S1) and its 30 GB root volume for 730 hours (separate EBS line), because the EC2 form prorates EBS by instance hours and the volume is billed while stopped | Matches the input (billed while stopped) |
| Rows with a zero published price (P9 SSM, P12 management events, P15 ECS, P18, P19, ACM, alias queries, gateway endpoint) | Not entered, as the inputs require | None |

---

## 2. Calculator figures by line (USD/month)

Figures are the calculator's, rounded to cents (the CSV holds the unrounded values). A component that the calculator lists twice (P2 and S2: an "in-use public IPv4" component and an empty one; P5 and S5: storage and a zero data-transfer component) is summed into one line.

**Production group**

| Line | Low | Expected | High |
|---|---|---|---|
| P1 EC2 `t4g.small`, 730 h, 30 GB gp3, 1 GB out | 11.03 | 11.03 | 11.03 |
| P1b temporary replacement EC2 (0.5 / 1 / 4 h) | 0.01 | 0.01 | 0.04 |
| P1b temporary replacement root volume | 0.00 | 0.00 | 0.03 |
| P2 Elastic IP (1 public IPv4 × 730 h) | 3.65 | 3.65 | 3.65 |
| P3 RDS `db.t4g.small` Single-AZ, 20 GB gp3 (+ 20 GB backup High) | 33.28 | 33.28 | 35.18 |
| P4 CloudFront, India (20 / 50 / 150 GB; 1.2 / 2.5 / 8 M HTTPS) | 3.62 | 8.45 | 25.95 |
| P5 S3 Standard (35 / 60 / 120 GB; 150,000 PUT; 320,000 GET) | 1.75 | 2.38 | 3.88 |
| P6 Route 53 (1 zone; 0.05 / 0.1 / 1 M billable queries) | 0.52 | 0.54 | 0.90 |
| P7 SES (3,000 emails) | 0.30 | 0.30 | 0.30 |
| P8 KMS production key (50,000 requests) | 1.15 | 1.15 | 1.15 |
| P10 ECR (3 GB) | 0.30 | 0.30 | 0.30 |
| P11 CloudWatch (38 metrics, 24 alarms, 1 dashboard, 1 / 3 / 10 GB logs, 8,640 canary runs) | 28.99 | 30.34 | 35.06 |
| P12b CloudTrail S3 data events (20,000 / 45,000 / 450,000) | 0.02 | 0.05 | 0.45 |
| P13 SNS (500 email notifications) | 0.00 | 0.00 | 0.00 |
| P14 EventBridge Scheduler (< 1,000) | 0.00 | 0.00 | 0.00 |
| P16 Secrets Manager (1 secret, 5,000 calls) | 0.43 | 0.43 | 0.43 |
| P17 Lambda, certificate renewal | 0.01 | 0.01 | 0.01 |
| P17b Lambda, canary runtime (8,640 × 30 s × 1,024 MB) | 4.32 | 4.32 | 4.32 |
| **Production, calculator** | **89.38** | **96.24** | **122.69** |

**Staging group**

| Line | Low | Expected | High |
|---|---|---|---|
| S1 EC2 `t4g.small` instance hours (60 / 120 / 250 h) | 0.67 | 1.34 | 2.80 |
| S1 root volume 30 GB gp3 × 730 h (billed while stopped) | 2.74 | 2.74 | 2.74 |
| S1b temporary replacement EC2 (1 / 2 / 6 h) | 0.01 | 0.02 | 0.07 |
| S1b temporary replacement root volume | 0.00 | 0.00 | 0.03 |
| S2 Elastic IP (730 h) | 3.65 | 3.65 | 3.65 |
| S3 RDS `db.t4g.small` (60 / 120 / 250 h) + 20 GB gp3 for the month | 5.14 | 7.66 | 13.12 |
| S4 CloudFront (1 GB, 50,000 requests) | 0.17 | 0.17 | 0.17 |
| S5 S3 (5 GB; 10,000 PUT; 20,000 GET) | 0.18 | 0.18 | 0.18 |
| S6 CloudWatch (6 / 6 / 12 metric-months, 6 alarms, 0.5 GB logs) | 1.84 | 2.74 | 4.54 |
| S7 KMS staging key (10,000 requests) | 1.03 | 1.03 | 1.03 |
| S8 SES (200 emails) | 0.02 | 0.02 | 0.02 |
| S9 Secrets Manager (1 secret) | 0.40 | 0.40 | 0.40 |
| S9 Lambda, certificate renewal | 0.01 | 0.01 | 0.01 |
| S10 CloudTrail S3 data events (2,000 / 5,000 / 50,000) | 0.00 | 0.01 | 0.05 |
| **Staging, calculator** | **15.86** | **19.97** | **28.80** |

**Calculator totals:** Low 105.24 · Expected 116.21 · High 151.50 (the three share links show the same totals).

---

## 3. Lines added outside the calculator (baseline completion)

The calculator cannot take some accepted inputs, and in three places it applies a free allowance that the baseline must not subtract (inputs §1 step 7). These lines were priced from the **AWS Price List API** (`pricing.us-east-1.amazonaws.com`, public offer files for `ap-south-1`; CloudFront offer published 2026-10-19, EC2 2026-12-11, RDS, VPC and CloudWatch 2026-12-10) and added to the group totals. They are additions to complete the baseline, not corrections of the calculator.

| # | Line | Basis (unit price) | Low | Expected | High |
|---|---|---|---|---|---|
| M1 | CloudFront Functions, production (P4) | 1.2 / 2.5 / 8 M invocations × 0.10 USD per million, full quantity (the offer's first 2 M at 0 USD is treated as a free allowance and excluded) | 0.12 | 0.25 | 0.80 |
| M2 | KeyValueStore reads, production (P4) | 1.1 / 2.25 / 7.2 M × 0.03 USD per million, full quantity (first 2 M at 0 USD excluded likewise) | 0.03 | 0.07 | 0.22 |
| M3 | EC2 T4g surplus CPU credits (P1) | 0 / 0 / 100 vCPU-h × 0.04 USD | 0.00 | 0.00 | 4.00 |
| M4 | RDS T4g CPU credits (P3) | 0 / 0 / 20 vCPU-h × 0.075 USD | 0.00 | 0.00 | 1.50 |
| M5 | CloudWatch dashboard (P11) | 1 dashboard × 3.00 USD; the calculator applies the 3 free dashboards | 3.00 | 3.00 | 3.00 |
| M6 | CloudWatch canary runs (P11) | 100 runs × 0.0017 USD; the calculator deducts 100 free runs (shown by reconciling P11 to unit prices, §3.1) | 0.17 | 0.17 | 0.17 |
| M7 | CloudWatch Logs storage beyond the first month (P11) | Accepted input: 6 / 18 / 60 GB-month (180-day retention) × 0.03 USD, less the one month of compressed storage the calculator already includes (15 % of ingestion) | 0.18 | 0.53 | 1.76 |
| M8 | Temporary public IPv4, production (P1b) | 2 addresses × 0.5 / 1 / 4 h × 0.005 USD | 0.01 | 0.01 | 0.04 |
| M9 | SNS email notifications (P13) | 500 × 2.00 USD per 100,000; the calculator shows 0.00 (free allowance) | 0.01 | 0.01 | 0.01 |
| | **Production additions** | | **3.51** | **4.03** | **11.49** |
| M10 | CloudFront Functions and KeyValueStore, staging (S4) | 50,000 × 0.10 USD/M + 45,000 × 0.03 USD/M | 0.01 | 0.01 | 0.01 |
| M11 | CloudWatch Logs storage beyond the first month, staging (S6) | 3 GB-month × 0.03 USD, less the calculator's first month | 0.09 | 0.09 | 0.09 |
| M12 | Temporary public IPv4, staging (S1b) | 2 addresses × 1 / 2 / 6 h × 0.005 USD | 0.01 | 0.02 | 0.06 |
| | **Staging additions** | | **0.10** | **0.11** | **0.15** |

Rounded to cents per line; the totals in §4 use unrounded values. M3 and M4 apply only if T3 chooses unlimited CPU credit mode (doc 10 §6.4); they are in High as the inputs specify.

### 3.1 How the calculator's CloudWatch figure was reconciled

P11 was rebuilt from the Price List unit prices for `ap-south-1` (custom metric 0.30, standard alarm 0.10, log ingestion 0.67 per GB, log storage 0.03 per GB-month, canary run 0.0017). The calculator's figure equals 38 × 0.30 + 24 × 0.10 + ingestion × (0.67 + 0.15 × 0.03) + (8,640 − 100) × 0.0017, with the dashboard at 0, to within 0.01 USD in all three scenarios. So the calculator (a) charges all 38 metrics and 24 alarms with no free allowance, (b) adds one month of log storage at 15 % compression, and (c) deducts 100 free canary runs and the free dashboards. M5–M7 restore the full quantities. Staging (S6) reconciles to unit prices with no free allowance.

### 3.2 Checks that the calculator applied no other free allowance

| Line | Check | Result |
|---|---|---|
| P4 CloudFront | 50 GB × 0.109 + 2.5 M × 0.012 per 10,000 = 8.45 | Full price; no 1 TB / 10 M free allowance applied |
| P8, S7 KMS | 1.00 + 50,000 × 0.03 per 10,000 = 1.15; 1.00 + 0.03 = 1.03 | No free requests deducted |
| P17b Lambda | 259,200 GB-s × 0.0000166667 + requests = 4.32 | No free compute deducted |
| P3, S3 RDS | 730 h × 0.042 + 20 GB × 0.131 = 33.28; staging 120 h × 0.042 + 2.62 = 7.66 | Matches the Price List |

---

## 4. Totals and comparison with doc 10 §0

**Baseline totals (calculator + §3 additions; free allowances and credits excluded):**

| Group | Doc 10 estimate | Low | Expected | High | Notes |
|---|---|---|---|---|---|
| Production | ≈ 79–103 | **92.89** | **100.27** | **134.18** | Low and Expected inside the range (Expected near the top); High 30 % above the upper bound |
| Staging (stopped when idle) | ≈ 15–30 | **15.97** | **20.08** | **28.96** | Inside the range in all three |
| Account-level | ≈ 0 | 0.00 | 0.00 | 0.00 | A1 not entered (§1.1); two budgets without actions assumed free (verify) |
| **Total** | **≈ 94–133** | **108.86** | **120.35** | **163.13** | Low and Expected inside; High 23 % above the upper bound |
| Of which CloudTrail S3 data events (P12b + S10) | — | 0.02 | 0.05 | 0.50 | Included above, once each |
| Calculator only (before §3) | — | 105.24 | 116.21 | 151.50 | For tracing to the share links |

**Doc 10 §0 lines against the Expected figures:**

| Doc 10 §0 line | Doc 10 | Calculator Expected (with §3) | Lines | Within range? |
|---|---|---|---|---|
| EC2 `t4g.small` | ≈ 8–9 | 8.30 (instance 8.18 + 1 GB out 0.11 + temporary capacity 0.01) | P1, P1b | Yes |
| gp3 root volume 30 GB | ≈ 2–3 | 2.74 | P1 | Yes |
| 1 Elastic IP | ≈ 3.65 | 3.66 (incl. temporary addresses) | P2, M8 | Yes |
| RDS `db.t4g.small` + 20 GB + PITR | ≈ 33–36 | 33.28 (High 36.68) | P3, M4 | Yes (High 2 % above) |
| CloudFront | ≈ 4–8 (§2) | 8.77 | P4, M1, M2 | 10 % above (High 26.97) |
| S3 | ≈ 1–3 | 2.38 | P5 | Yes (also holds log storage and exports, §2b) |
| Route 53 | ≈ 1 | 0.54 | P6 | Below (zone 0.50 + queries) |
| SES | ≈ 0–1 | 0.30 | P7 | Yes |
| Secrets Manager + renewal Lambda | ≈ 0.5–1 | 0.44 | P16, P17 | Slightly below |
| KMS | ≈ 1 | 1.15 | P8 | Yes |
| ECR | ≈ 0.5 | 0.30 | P10 | Below (3 GB × 0.10) |
| Observability (CloudWatch, canary, CloudTrail) | ≈ 24–35 | 38.41 | P11, M5–M7, P17b, P12b, P13, M9 | 10 % above (Low 36.69, High 44.77) |
| ECS, SSM, EventBridge | 0 | 0.00 | P9, P14, P15 | Yes |

### 4.1 Differences of more than 20 % from doc 10, with cause

A difference is listed when a calculator figure is more than 20 % above the doc 10 range's upper bound or more than 20 % below its lower bound. As the inputs note, 20 % is a prompt for explanation, not an acceptance rule.

| # | Item | Doc 10 | Calculator | Difference | Cause |
|---|---|---|---|---|---|
| D1 | Production total, High | ≈ 79–103 | 134.18 | +30 % over 103 | The High scenario is a stress case (150 GB and 8 M requests, three times doc 10's 30–50 GB basis; 10 GB logs; unlimited-mode CPU credits; RDS backup beyond the free allowance). Doc 10's range is for expected pilot usage. CloudFront alone is +19 over doc 10's top |
| D2 | Total, High | ≈ 94–133 | 163.13 | +23 % over 133 | D1; staging stays inside its range |
| D3 | CloudFront, High | ≈ 4–8 | 26.97 | +237 % over 8 | Traffic volume of the High scenario (D1). Expected is 8.77, 10 % over |
| D4 | Observability, High | ≈ 24–35 | 44.77 | +28 % over 35 | 10 GB logs (6.7 ingestion + 1.8 storage), CloudTrail 0.45, on top of the causes in D5 |
| D5 | Canary cost inside observability, all scenarios | doc 09 §10: ~10–12 for runs, Lambda "if charged separately" | 14.69 runs + 4.32 Lambda = 19.01 | +58 % over 12 | The `ap-south-1` canary run price is 0.0017 USD (doc 09 assumed a lower rate), and the canary's Lambda execution is charged separately (P17b) and was not in doc 09's total. The observability line as a whole is +10 % (Expected) over doc 10's 35 because other items are lower |
| D6 | Route 53 | ≈ 1 | 0.54 | −46 % | Doc 10 rounded up; the zone is 0.50 and billable queries are few (alias queries free) |
| D7 | ECR | ≈ 0.5 | 0.30 | −40 % | 3 GB at 0.10 per GB-month |

Small absolute amounts (D6, D7) do not change any group total materially.

### 4.2 Observations for the founder (reported, not decided)

1. **Expected production (100.27) sits near the top of doc 10's range (103).** The canary is the largest single cost after RDS: 19.01 USD/month (runs plus Lambda), about 19 % of production. Doc 09 §10 already warns about canary frequency; a 10-minute schedule would roughly halve it, but that changes doc 09 §5.5 and is the founder's decision, not part of V1.
2. **CloudWatch custom metrics (11.40) and alarms (2.40) are charged in full** in the baseline. If the account's CloudWatch free allowance applies (10 metrics, 10 alarms), the bill is lower; that stays outside the comparison (§5).
3. **High staging (28.96) is near the top of its range** because staging hours rise to 250 h; the always-billed items (root volume 2.74, Elastic IP 3.65, KMS key 1.03, Secrets Manager 0.40, RDS storage 2.62) are about 10.4 of every scenario.
4. **Staging RDS storage is billed for the whole month** (20 GB × 0.131 = 2.62) while the instance is stopped, as the inputs assumed.
5. **KeyValueStore API operations** (1 USD per 1,000 writes, from the Price List) were not in the inputs. Writes happen only when a slug is retired (D-02), a few per month, so under 0.01 USD; not added.
6. **Inconsistency already reported in inputs §2d** stays open: no component publishes the replacement run-record age metric. The cost line does not depend on the choice.

---

## 5. Free tier effect (outside the baseline; not used in the comparison)

Indicative only. Whether each allowance applies to the Menuly account (and whether the account has new-account credits) is **not verified**; no AWS account was used.

| Allowance (if it applies to the account) | Lines affected | Indicative effect, Expected (USD/month) |
|---|---|---|
| CloudFront always-free allowance (1 TB out, 10 M requests, 2 M Functions invocations, 2 M KeyValueStore reads) | P4, S4, M1, M2, M10 | −8.9 |
| CloudWatch free allowance (10 metrics, 10 alarms, 5 GB logs, 3 dashboards, 100 canary runs) | P11, S6, M5, M6 | about −9.5 (applied once per account, across both groups) |
| Lambda free allowance (400,000 GB-s, 1 M requests) | P17b, P17, S9 | −4.3 |
| KMS free requests (20,000 per month) | P8, S7 | −0.06 |
| SNS, SES, EventBridge Scheduler allowances | P13, P7, P14 | ≈ −0.3 |
| Data transfer out to internet (100 GB per month across services) | P1 | −0.1 |
| New-account credits | — | Record if any; excluded because they expire |
| **Indicative total** | | **about −23** |

---

## 6. Validation checks still required (from the accepted inputs; not done)

1. The canary's actual memory and duration (P17b assumes 1,024 MB and 30 s per run).
2. The canary's actual artifact count per run (P5 assumes about 3 objects).
3. The metrics the canary actually publishes (§2d assumes the 3 default metrics only).
4. Whether AWS Budgets without actions carry a charge (A1).
5. The account's GST treatment and billing entity (excluded from the AWS total).
6. ECS on the EC2 launch type adds no charge (register: confirm in the calculator). It was **not entered** in the calculator because its published price is zero, so the calculator run does not confirm it; the basis stays the AWS ECS pricing page (checked 2026-12-10).

---

## 7. What the founder is asked to decide

Accept, or reject with reasons, the figures in §4 (calculator totals with the §3 additions) as the V1 evidence for D-24. Acceptance completes V1 only; it does not authorize T3, which needs its own authorization (D-24a).
