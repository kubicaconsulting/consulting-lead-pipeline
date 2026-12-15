# RUNBOOK: daily run

Each scheduled run follows these steps in order. `MARKET` is the market code given in the task prompt (default `es`). All scratch files go in `run/` (git-ignored). IDs referenced below are in `README.md` → *Resources*.

**Hard rule: never send email.** Only `create_draft`. No step calls a send, forward or reply tool.

## 1. Build

```bash
git clone --depth 1 https://github.com/kubicaconsulting/consulting-lead-pipeline && cd consulting-lead-pipeline
go build -mod=vendor -o leadpipe ./cmd/leadpipe
mkdir -p run
```

Read `config/global.yaml` and `config/markets/$MARKET.yaml`. They hold the thresholds, sources and discovery queries used below.

## 2. Load tracker state

- Read the Companies tab (`get_values`, `Companies!A2:X`) of the Lead Tracker sheet.
- Read the Companies archive tab (`Companies archive!A2:X`), if it exists. See step 3.
- Write `run/seen.json`: one `SeenCompany` per row of this market, with
  - `key`: the domain (column R) if present, else the company name (column A) passed through the same normalisation as `gate.Key`: lowercase, legal suffixes removed (SL, SA, Inc...), only letters kept;
  - `name`: the company name (column A) exactly as written, so ads without a domain still match;
  - `last_assessed`: column I, written as `YYYY-MM-DD`; convert it to RFC3339 midnight UTC (`2026-11-25T00:00:00Z`);
  - `role_urls`: column H, split by newline;
  - `status`: column D. A company whose status is `closed` no longer exists (or no longer operates in the market): `leadpipe gate` excludes its ads with reason `company_closed`, and it is never assessed, contacted or drafted again. Step 3 moves its row to the Companies archive tab, where it stays as a record.
- Add one `SeenCompany` per row of the Companies archive tab too, built the same way but with `status: "closed"`, so an archived company is never picked up again as new.
- Read the Contacts tab (`Contacts!A2:N`) to know who has already been contacted or has opted out.

Write `run/seen.json` only after step 3, so it includes the companies archived in this run.

## 3. Archive closed ads and companies

Each run re-checks a rolling batch of the tracker and moves records that are confirmed gone to two archive tabs. Archived rows are kept whole, so the history stays and nothing is lost.

**Archive tabs.** If they don't exist yet, create them with `update_spreadsheet` (`addSheet`) and write their header row:
- `Companies archive`: columns A–U exactly as in Companies (company … market), then V `archived_on` (YYYY-MM-DD), W `archive_reason`, X `evidence` (URLs).
- `Leads archive`: columns A–Q exactly as in Leads (company … market), then R `archived_on`, S `archive_reason`, T `evidence`.
- `Other senior roles archive`: columns A–R exactly as in Other senior roles (company … market), then S `archived_on`, T `archive_reason`, U `evidence`.

**Other senior roles tab.** Staff, Solutions Architect/Engineer and consulting/fractional ads live in their own tab, `Other senior roles` (see `docs/sheet-schema.md`). It follows every rule of the Leads tab in this step. Its columns sit one to the right of Leads from `tier` on, because column C holds `track`: status F, posted M, url N, flags P, source Q, `checked_on` U. Wherever this step says Leads, apply the same rule to this tab with these letters, and archive its rows to `Other senior roles archive`. The LinkedIn batch of 15 is shared: pick the 15 oldest `checked_on` LinkedIn rows across both tabs, so the feed check costs no more.

**Pick the batch.** Column X of Companies and column T of Leads hold `checked_on` (YYYY-MM-DD; blank means never checked).
- Leads: the 15 LinkedIn rows (column P = `linkedin`) with the oldest `checked_on` (blank first).
- Companies: the 10 rows with the oldest `checked_on` (blank first).
- Also every row whose status (Companies D, Leads E) is already `closed`: those are archived without a new check, with reason `marked closed`.
- Also every Leads row that has aged out (below). That rule needs no lookup, so apply it to the whole Leads tab on every run, before picking the LinkedIn batch, so the feed check isn't spent on ads that are about to be archived anyway.

**Age-out rule** (reason `aged_out`). An ad of any source whose `posted` date (Leads column L) is more than `ad_max_age_days` days before today (`config/global.yaml`, 30 by default) is archived, live or not. Evidence: `posted <YYYY-MM-DD>, over <N> days`. This is what clears Indeed ads and the agency and aggregator ads the feed can't settle.

**Check each record.** Archive only on evidence. A page that can't be fetched, a robots block, a timeout or a login wall proves nothing: leave the row and just update `checked_on`. For LinkedIn ads, absence from the active-jobs feed counts as evidence, under the conditions below.
- **Ad offline** (reason `ad_offline`). Job sites refuse automated page reads (LinkedIn's robots.txt blocks every `/jobs/view/` page), so check LinkedIn ads against the LinkedIn feed's list of active jobs instead:
  1. Take the batch's LinkedIn ads (Leads column P = `linkedin`). The job id is the number at the end of the URL in column M.
  2. Call the LinkedIn source's Apify actor (`fantastic-jobs/advanced-linkedin-job-search-api`) once, with `timeRange: "6m"` (every job still active, up to six months old), `organizationSearch`: the batch's company names as written in Leads column A, `titleSearch`: the first five words of each ad title (drop characters such as `|`, `£`, `–` and `/`), `locationSearch: ["Spain"]`, `limit: 100`. Cap the spend of each call with `maxTotalChargeUsd` (0.6 for this call, 0.15 for each confirmation call below), check the remaining Apify usage first as in step 4, and add the cost to the run's `apify_spend_usd`.
  3. Read back only `linkedin_id`, `organization` and `title`. An ad whose id is in the results is live.
  4. Confirm every missing ad before archiving it, because the batch call's title words can miss a live ad (on 15 Dec it missed Qida's, whose title has an en dash). Call the actor once more for each company that has missing ads, with `organizationSearch` set to that company only, `titleSearch` set to two or three role words from each of its missing ads (for example `Backend Engineer`, `Full Stack Engineer`, `Desarrollador Golang`; no punctuation), `timeRange: "6m"`, `locationSearch: ["Spain"]`, `limit: 20`. Don't list all of a company's jobs: a big employer can have hundreds, which costs about $0.26 a call and still comes back cut off.
     The ad is `ad_offline` only when this call returned at least one job (so the company name and role words matched), fewer items than its `limit` (so the list is complete), and still doesn't contain the ad's id. Otherwise treat it as unknown: the age-out rule will clear it later. Evidence: `not in LinkedIn active-jobs feed (Apify runs <runId>, <runId>)`.
  5. Indeed ads (`to.indeed.com` short links) can't be checked this way, and their pages can't be read either. Leave them out of the batch and don't set their `checked_on`. The age-out rule archives them.
- **Company gone** (reason `company_gone`): a dated source shows the company was dissolved, liquidated, put into administration or bankruptcy, or shut down; or it closed its Spanish entity or office and no longer operates in Spain. The Spanish register (BORME), the company's own announcement or a news report all count. Being acquired does not count while the brand and the Spanish team still operate.
- Spend at most about 3 lookups per company.

**Never move rows Mossaab is working on.** If the status is `watching`, `applied` or `interviewing`, don't move the row: add the flag `ad_offline`, `aged_out` or `company_gone` to its flags column (Companies P, Leads O), set `checked_on`, and list it in the summary so he can decide. Rows with status `new`, `rejected`, `closed` or blank are moved.

**Move a row.**
1. Re-read the source row just before moving it and check that column A still names the same company (and, for Leads, that column M is the same URL), because rows shift after every sort.
2. Append it to the archive tab with `append_values`: copy columns A–U (Companies) or A–Q (Leads) exactly as read, including status and notes, then `archived_on`, `archive_reason` and the evidence URLs. Copy values only; leave out the rank formulas (Companies V–W, Leads R–S).
3. Delete the source row with `update_spreadsheet` (`deleteDimension`, ROWS). When deleting several rows of one tab, send them in one call ordered from the bottom row up, so earlier deletions don't shift later ones.

**When a company is archived:**
- Move its rows in Leads and in Other senior roles too (reason `company_gone`), subject to the same status rule.
- Leave its Contacts rows as they are. Step 7 never drafts to an archived company.

**When an ad is archived but its company stays,** remove that ad's URL from the company's `open_roles` (Companies H). Leave every other column of the company as it is.

**Record the check.** For every row in the batch that stays, write today's date to `checked_on` (Companies X, Leads T). Write only that cell; don't rewrite the rest of the row.

Never delete or edit anything in the Contacts tab or the Run log in this step.

## 4. Collect ads

For each source in the profile whose `tier` is allowed by the profile's `tier`:

- **`via: indeed_connector`**:
  - Call the Indeed `search_jobs` tool for each query and location (`country` from `input`), keeping results from the last 2 days.
  - For promising titles, call `get_job_details`.
  - Write the results as a JSON array of `model.Job` objects to `run/indeed.json`:
    - fields: `id`, `source: "indeed"`, `title`, `company`, `location`, `city`, `url`, `desc`, `posted`, `salary_text`;
    - `work_mode` when stated.
- **`via: apify`**:
  - Check the remaining Apify usage first: the Starter plan's $19 monthly credit plus any pay-as-you-go headroom up to the usage limit set in Apify Console → Billing → Limits. If a run would exceed it, skip the source and note "apify credit exhausted" in the Run log.
  - Otherwise call the actor with `input` plus each query, then fetch the dataset items into `run/<name>.json`.

Then normalise each file:

```bash
./leadpipe normalize --market $MARKET --kind generic  --in run/indeed.json   --out run/jobs.json
./leadpipe normalize --market $MARKET --kind linkedin --in run/linkedin.json --out run/jobs.json   # if collected
./leadpipe gate --market $MARKET --in run/jobs.json --seen run/seen.json --out-pass run/passed.json --out-excluded run/excluded.json
```

## 5. Pick today's companies

1. **Companies from `run/passed.json`.** Group the jobs by `dedupe_key`; one company may have several jobs.
2. **Top up.** If fewer than `daily_target` companies, run the profile's `discovery_queries` with WebSearch. Add companies that match the target profile (growing industry, fintech first, building or modernising platforms, established) and are not already in `run/seen.json`.
3. **Order by tier.** Each job in `run/passed.json` has a `tier` estimated from the ad. Give each company its best job tier, then sort: Tier 3, Tier 2, unknown, Tier 1; within a tier, by the highest role score (`leadpipe rows --kind leads` shows it). Discovery companies count as unknown. Tier 1 companies are still assessed when slots remain: they are never skipped, only taken last.
4. **Cap.** Take at most `daily_target` + 2 candidates, so a few that turn out unusable can be dropped.

## 6. Assess

For each candidate, follow `prompts/assess_company.md` and append one `Assessment` object to `run/assessments.json`. Stop once `daily_target` companies have a full assessment.

```bash
./leadpipe score --market $MARKET --in run/assessments.json --ads run/passed.json --out run/scored.json   # tier_override, if any, comes from the sheet (see Manual tiers)
./leadpipe rows  --market $MARKET --kind companies --in run/scored.json --out run/company_rows.json
./leadpipe rows  --market $MARKET --kind leads     --in run/passed.json --out run/lead_rows.json
./leadpipe rows  --market $MARKET --kind other     --in run/passed.json --out run/other_rows.json
```

`--kind leads` keeps the core ads (track `core`); `--kind other` keeps the Staff, Solutions and consulting ads (track `staff`, `solutions`, `consulting`, set by `role_tracks` in `config/global.yaml`). Each ad lands in exactly one of the two files. Both get the same gates, tier and role score, and their companies are assessed and scored in the Companies tab like any other.

Append `run/company_rows.json` to `Companies!A1`, `run/lead_rows.json` to `Leads!A1` and `run/other_rows.json` to `'Other senior roles'!A1` with `append_values`.

**Create the Other senior roles tab** the first time it is needed, before appending, if it doesn't exist:
1. `update_spreadsheet` with `addSheet` (title `Other senior roles`); note the `sheetId` it returns.
2. Write the header row (`OtherRoleColumns` in `internal/sheet/rows.go`, then `checked_on` in U): company, title, track, tier, role_score, status, level, salary_lo, salary_hi, mode, city, main_stack, posted, url, notes, flags, source, market, tier_rank, status_rank, checked_on.
3. In the same `update_spreadsheet` call as needed: freeze rows 1 and columns A–B; hide S–T; a dropdown on D (`1`, `2`, `3`, `unknown`) and on F (`new`, `watching`, `applied`, `interviewing`, `rejected`, `closed`), matching the Leads tab; and the tier colours on D (Tier 3 `#B7E1CD`, Tier 2 `#C9DAF8`, Tier 1 `#FCE5CD`, unknown `#EFEFEF`).

**If a company is already in the sheet** (it posted a new role), update its row in place instead of appending a new one:
- every column from A to U except D (`status`) and J (`notes`), which are yours;
- leave V–W (rank formulas) and X (`checked_on`) as they are.

**Manual tiers.** The `tier` column (B) is a dropdown Mossaab can change by hand. Before assessing a company already in the sheet, read its B (`tier`) and Q (`tier_basis`) cells. If B differs from the number after `auto` in Q (for example B = `2`, Q = `auto 1: …`), the tier was set by hand: copy B into the assessment's `tier_override` field. The score then uses that tier, and Q becomes `manual; auto …`, so the override is kept on every later run. Never write a tier over a manual one by any other route.

**Sort both tabs** after appending, so the best records come first. With `update_spreadsheet`, send one `sortRange` request per tab, on the data rows only (from row 2), every column (Companies A–X, Leads A–T, so `checked_on` moves with its row):
- Companies (sheetId 1): by `tier_rank` (column V, index 21) descending, then `company_score` (C, index 2) descending, then `status_rank` (W, index 22) descending.
- Leads (sheetId 3): by `tier_rank` (R, index 17) descending, then `role_score` (D, index 3) descending, then `status_rank` (S, index 18) descending.
- Other senior roles (its `sheetId` from the spreadsheet metadata), every column A–U: by `tier_rank` (S, index 18) descending, then `role_score` (E, index 4) descending, then `status_rank` (T, index 19) descending.

Send the sort as its own `update_spreadsheet` call, after the call that writes the rows: in the same batch the new rank formulas have not calculated yet, so the sort falls back to score order.

Tier order is 3, 2, unknown, 1. Status order is interviewing, applied, watching, new, rejected, closed, so closed records sink within their tier and score.

## 7. Contacts and drafts

For each scored company with `outreach == true` (the threshold depends on its tier: see `pass_threshold_by_tier`):

1. Follow `prompts/find_contacts.md`. Append the new contacts to the Contacts tab.
2. For each new contact, follow `prompts/draft_email.md`:
   - create the Gmail draft with `create_draft`;
   - write `draft_link`, `cv_variant`, `drafted_on`;
   - set `outreach_status = drafted`.
3. **Never draft for:**
   - a company whose status (column D) is `closed`, or that is in the Companies archive tab;
   - a contact with `opt_out = yes`;
   - a contact that already has a `draft_link`;
   - a company whose `local_entity` is `no`.

## 8. Update outreach status

- For every contact with `outreach_status` = `drafted` or `contacted`, search Gmail:
  - Sent, `to:<email> newer_than:60d`: a match means `contacted`;
  - Inbox, `from:<email>`: a match means `replied`.
- Update column I only; leave every other column as it is.

## 9. Log and report

Append one Run log row: date, market, candidates, gated_pass, gated_excluded, assessed, passed_threshold, contacts_found, drafts, errors, apify_spend_usd, notes. Start the notes with the cleanup counts, e.g. `Cleanup: 15 ads and 10 companies checked; archived 3 ads (ad_offline), 4 ads (aged_out), 1 company (company_gone); flagged 1 (status applied).`

Then end the run with a short summary as your reply in this session (do not email it):
- how many companies were assessed and how many passed;
- how many ads went to Leads and how many to Other senior roles, by track (staff, solutions, consulting);
- each passing company with its tier, score and the one-line reason;
- a count of assessed companies by tier;
- links to the new drafts, with a reminder that they are waiting for review and nothing was sent;
- what the cleanup archived (each company or ad, with its reason) and any rows only flagged because Mossaab is working on them;
- any errors, or sources that were skipped.

## Failure handling

- **A connector call fails:** retry it once. If it still fails, skip that step, record it in `errors`, and keep going.
- **`leadpipe` exits non-zero:** stop the run, log the error, and report it. Don't write partial rows.
- **A row to move no longer matches** (column A or the ad URL changed after a re-read): skip it this run and log it. Never delete a row you haven't just re-read.
- **Fewer than `daily_target` companies could be assessed:** say why in the Run log notes (no new ads, discovery exhausted, credit exhausted).
