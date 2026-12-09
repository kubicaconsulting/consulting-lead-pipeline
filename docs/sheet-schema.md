# Lead Tracker: sheet schema

The tracker is a native Google Sheet ("Lead Tracker") in the Drive folder "Spain Job Search". The pipeline appends rows. Columns marked *manual* are yours: the pipeline never overwrites them.

## Companies

`leadpipe rows --kind companies` produces these columns, in this order:

| Column | Meaning |
|---|---|
| market | Market profile code (`es`) |
| company | Company name |
| domain | Website domain; the dedupe key when present |
| website | Homepage URL |
| industry_tier | `fintech`, `insurtech`, `travel`, `mobility`, `energy`, `healthtech`, `other_product`, `agency_outsourcing`, `unknown` |
| headcount | Number of employees (0 = unknown) |
| funding | `seed`, `a`, `b`, `c_plus`, `public`, `group`, `bootstrapped`, `unknown` |
| platform | `scale`, `modernise`, `both`, `product`, `maintenance`, `unknown` |
| sponsorship | `offered`, `prior`, `unknown`, `none` |
| local_entity | `yes`, `no`, `unknown`: does it have a legal entity in the market (needed for the HQP permit) |
| company_score | 0–100 |
| outreach | `yes` when score ≥ pass threshold, local entity is not `no` and sponsorship is not `none` |
| flags | Comma-separated flags |
| reason | One line explaining the score |
| sources | Links used as evidence |
| open_roles | Matching job URLs, one per line |
| last_assessed | YYYY-MM-DD |
| status | *manual*. Starts as `new`; then `watching`, `applied`, `interviewing`, `rejected`, `closed`. `closed` means the company no longer exists or no longer operates in the market: the row is kept, but the pipeline never assesses, contacts or drafts to it again (ads are excluded as `company_closed`) |
| notes | *manual* |
| tier | Dropdown: `1`, `2`, `3`, `unknown`, each with its own colour. The pay market the company benchmarks against. You can change it by hand; later runs keep your choice |
| tier_basis | The signals behind the computed tier: `auto 2: …`, `insufficient: …`, or `manual; auto 1: …` once you have overridden it |

| tier_rank | Hidden. Formula: 4 for Tier 3, 3 for Tier 2, 2 for unknown, 1 for Tier 1 |
| status_rank | Hidden. Formula: interviewing 6, applied 5, watching 4, new (or blank) 3, rejected 2, closed 1 |

`tier` and `tier_basis` come after `notes` so the dashboard formulas keep their column letters. The tab is sorted after every run by tier_rank, then company_score, then status_rank, all descending.

## Leads

`leadpipe rows --kind leads` produces: market, posted, company, title, city, mode, salary_lo, salary_hi, main_stack, level, role_score, flags, url, source, status (*manual*, starts `new`; `closed` when the ad is no longer online), notes (*manual*), tier (estimated from that ad alone; same dropdown and colours as Companies), tier_rank and status_rank (hidden sort keys, as on Companies). Sorted after every run by tier_rank, then role_score, then status_rank, all descending.

**Tier colours** (conditional formatting on Companies!T and Leads!Q): Tier 3 green `#B7E1CD`, Tier 2 blue `#C9DAF8`, Tier 1 orange `#FCE5CD`, unknown grey `#EFEFEF`.

## Contacts

Written by the runner (no Go builder): market, company, name, title, linkedin_url, email, email_status (`found` | `unverified`), source, outreach_status, draft_link, cv_variant, drafted_on, opt_out (*manual*), notes (*manual*).

- `outreach_status` is set by the pipeline to `drafted`, then `contacted` (a message to that address appears in Gmail Sent) and `replied` (a message from that address appears in the Inbox).
- After that you set it yourself to `interviewing` or `closed`.
- The pipeline never drafts to a contact whose `opt_out` is `yes`, and never drafts to the same contact twice.

## Config

A read-only copy of the active settings, written at setup: market, tier, salary_floor, salary_target, pass_threshold, reassess_days, daily_target. Change settings in the repo's `config/`, not here.

## Run log

date, market, candidates, gated_pass, gated_excluded, assessed, passed_threshold, contacts_found, drafts, errors, apify_spend_usd, notes.

## Dashboard

Set up once (Google Sheets syntax). Formulas use whole columns, because appending rows shifts fixed ranges such as `B2:B`.

| Cell | Content |
|---|---|
| A1:A7 | Labels: Companies assessed, Passing (outreach = yes), Average company score, Leads collected, Drafts waiting, Contacted, Replied |
| B1 | `=COUNTA(Companies!B:B)-1` |
| B2 | `=COUNTIF(Companies!L:L,"yes")` |
| B3 | `=IFERROR(ROUND(AVERAGE(Companies!K:K),1),0)` |
| B4 | `=COUNTA(Leads!C:C)-1` |
| B5 | `=COUNTIF(Contacts!I:I,"drafted")` |
| B6 | `=COUNTIF(Contacts!I:I,"contacted")` |
| B7 | `=COUNTIF(Contacts!I:I,"replied")` |
| D1 / D2 | "By status" / `=IFERROR(QUERY(Companies!A:S,"select R, count(B) where B is not null group by R label R 'status', count(B) 'companies'",1),"no companies yet")` |
| G1 / G2 | "Top companies, last 7 days" / `=IFERROR(SORT(FILTER({Companies!B:B,Companies!K:K,Companies!N:N},IF(ISNUMBER(Companies!Q:Q),Companies!Q:Q,IFERROR(DATEVALUE(Companies!Q:Q),0))>=TODAY()-7,ROW(Companies!B:B)>1),2,FALSE),"none yet")` |
| G4 / G5 | "Companies by tier" / `=IFERROR(QUERY(Companies!A:U,"select T, count(B), avg(K) where B is not null and T is not null group by T label T 'Tier', count(B) 'Companies', avg(K) 'Avg score'",1),"Tiers appear after the first tiered run")` |
| G24 / G25 | "Recent runs" / `=IFERROR(SORT(FILTER('Run log'!A:L,'Run log'!A:A<>"",ROW('Run log'!A:A)>1),1,FALSE),"no runs yet")` |
