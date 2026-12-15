# Lead Tracker: sheet schema

The tracker is a native Google Sheet ("Lead Tracker") in the Drive folder "Spain Job Search". The pipeline appends rows. Columns marked *manual* are yours: the pipeline never overwrites them.

## Companies

`leadpipe rows --kind companies` produces these columns, in this order:

| Col | Name | Meaning |
|---|---|---|
| A | company | Company name |
| B | tier | Dropdown: `1`, `2`, `3`, `unknown`, each with its own colour. The pay market the company benchmarks against. You can change it by hand; later runs keep your choice |
| C | company_score | 0–100 |
| D | status | *manual*. Starts as `new`; then `watching`, `applied`, `interviewing`, `rejected`, `closed`. `closed` means the company no longer exists or no longer operates in the market: the next run moves the row to Companies archive, and the pipeline never assesses, contacts or drafts to it again (ads are excluded as `company_closed`) |
| E | outreach | `yes` when score ≥ pass threshold, local entity is not `no` and sponsorship is not `none` |
| F | industry_tier | `fintech`, `insurtech`, `travel`, `mobility`, `energy`, `healthtech`, `other_product`, `agency_outsourcing`, `unknown` |
| G | reason | One line explaining the score |
| H | open_roles | Matching job URLs, one per line |
| I | last_assessed | YYYY-MM-DD |
| J | notes | *manual* |
| K | sponsorship | `offered`, `prior`, `unknown`, `none` |
| L | local_entity | `yes`, `no`, `unknown`: does it have a legal entity in the market (needed for the HQP permit) |
| M | headcount | Number of employees (0 = unknown) |
| N | funding | `seed`, `a`, `b`, `c_plus`, `public`, `group`, `bootstrapped`, `unknown` |
| O | platform | `scale`, `modernise`, `both`, `product`, `maintenance`, `unknown` |
| P | flags | Comma-separated flags |
| Q | tier_basis | The signals behind the computed tier: `auto 2: …`, `insufficient: …`, or `manual; auto 1: …` once you have overridden it |
| R | domain | Website domain; the dedupe key when present |
| S | website | Homepage URL |
| T | sources | Links used as evidence |
| U | market | Market profile code (`es`) |
| V | tier_rank | Hidden. Formula: 4 for Tier 3, 3 for Tier 2, 2 for unknown, 1 for Tier 1 |
| W | status_rank | Hidden. Formula: interviewing 6, applied 5, watching 4, new (or blank) 3, rejected 2, closed 1 |
| X | checked_on | YYYY-MM-DD of the last cleanup check (RUNBOOK step 3); blank = never checked |

The columns you scan most come first (company, tier, score, status, outreach, reason); raw evidence (domain, website, sources, market) sits on the right. Columns A (company) and B (tier) are frozen. The tab is sorted after every run by tier_rank, then company_score, then status_rank, all descending.

## Leads

`leadpipe rows --kind leads` produces, in this order (A–S): company, title, tier (estimated from that ad alone; same dropdown and colours as Companies), role_score, status (*manual*, starts `new`; set it to `closed` and the next run archives the row), level, salary_lo, salary_hi, mode, city, main_stack, posted, url, notes (*manual*), flags, source, market, tier_rank and status_rank (hidden sort keys, as on Companies). Column T, `checked_on`, is written by the cleanup step. Columns A (company) and B (title) are frozen. Sorted after every run by tier_rank, then role_score, then status_rank, all descending.

## Other senior roles

Ads for Staff/Principal Engineer, Solutions Architect/Engineer and consulting, freelance or fractional roles. They pass the same gates (Solutions ads are exempt from the stack gate and flagged `stack_not_required`), get the same tier and role score, and their companies are assessed in the Companies tab like any other. Which ads land here is set by `role_tracks` in `config/global.yaml` (title patterns, plus description wording such as a day rate or a B2B contract for consulting); every other ad goes to Leads.

`leadpipe rows --kind other` produces, in this order (A–T): company, title, track (`staff`, `solutions` or `consulting`), tier, role_score, status (*manual*), level, salary_lo, salary_hi, mode, city, main_stack, posted, url, notes (*manual*), flags, source, market, tier_rank and status_rank (hidden). Column U, `checked_on`, is written by the cleanup step. Frozen and sorted like Leads (by tier_rank, role_score, status_rank).

Day rates are turned into a yearly figure at 220 working days (flag `salary_daily`), so a consulting ad meets the same €56k floor and tier thresholds as a salaried one: the floor works out at about €255 a day.

**Tier colours** (conditional formatting on Companies!B, Leads!C and Other senior roles!D): Tier 3 green `#B7E1CD`, Tier 2 blue `#C9DAF8`, Tier 1 orange `#FCE5CD`, unknown grey `#EFEFEF`.

## Archive tabs

Each run re-checks a rolling batch (15 LinkedIn ads against the LinkedIn feed's active-jobs list, 10 companies by web research, oldest `checked_on` first), and archives every ad posted more than `ad_max_age_days` (30) days ago and moves records that are confirmed gone out of the main tabs (RUNBOOK step 3). Nothing is deleted outright: the row is copied whole, status and notes included, and then removed from the main tab.

- **Companies archive**: columns A–U as in Companies, then V `archived_on`, W `archive_reason` (`company_gone` or `marked closed`), X `evidence`. Archived companies count as seen, so they are never picked up again.
- **Leads archive**: columns A–Q as in Leads, then R `archived_on`, S `archive_reason` (`ad_offline`, `aged_out`, `company_gone` or `marked closed`), T `evidence`.
- **Other senior roles archive**: columns A–R as in Other senior roles, then S `archived_on`, T `archive_reason` (same reasons as Leads), U `evidence`.
- Rows whose status is `watching`, `applied` or `interviewing` are never moved. They get an `ad_offline`, `aged_out` or `company_gone` flag instead, and you decide.
- To restore a row, cut it from the archive back into its main tab and clear V–X (Companies) or R–T (Leads). Re-add the rank formulas in V–W (Companies) or R–S (Leads) by copying them from a neighbouring row.

The Dashboard counts (Companies assessed, Leads collected) cover the main tabs only, so they drop when rows are archived.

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
| A6:A15 | Labels: Companies assessed, Passing (outreach = yes), Average company score, Leads collected, Drafts waiting for review, Contacted, Replied, Passing in Tier 2 or 3, Leads in Tier 2 or 3, Other senior roles collected |
| B6 | `=COUNTA(Companies!A:A)-1` |
| B7 | `=COUNTIF(Companies!E:E,"yes")` |
| B8 | `=IFERROR(AVERAGE(Companies!C:C),0)` |
| B9 | `=COUNTA(Leads!A:A)-1` |
| B10–B12 | `=COUNTIF(Contacts!I:I,"drafted")`, `"contacted"`, `"replied"` |
| B13 | `=SUMPRODUCT((Companies!E2:E="yes")*((TO_TEXT(Companies!B2:B)="2")+(TO_TEXT(Companies!B2:B)="3")))` |
| B14 | `=SUMPRODUCT((Leads!A2:A<>"")*((TO_TEXT(Leads!C2:C)="2")+(TO_TEXT(Leads!C2:C)="3")))` |
| B15 | `=COUNTA('Other senior roles'!A:A)-1` (add once the tab exists) |
| D6 | Companies by status: `QUERY({Companies!A2:A,Companies!D2:D},"select Col2, count(Col1) where Col1 is not null group by Col2 …")` |
| G5 | Companies by tier (count, outreach, average score), built from Companies B, A, C and E |
| A17 | Recent runs: last 7 rows of Run log |
| A27 | Top 25 companies assessed in the last 7 days: Companies A, B, C, F, E, L, K, I, G, sorted by score |

Dashboard formulas point at single columns (`Companies!B:B`), never at a block such as `Companies!A:U`: Sheets updates single-column references when columns move, but not positions counted inside a block.
