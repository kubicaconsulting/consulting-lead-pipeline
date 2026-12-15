# consulting-lead-pipeline

A daily pipeline that finds and qualifies companies and backend roles that match my career goals: senior or lead roles, building platforms at scale or replacing legacy ones, in growing industries (fintech first). It looks at established companies that can sponsor a work permit, and it prepares direct outreach. Spain is the default market. Any market can be added as a profile file.

Nothing is ever sent automatically. Outreach stops at Gmail drafts, which I review and send myself.

## How it works

```
 job boards ──┐                         ┌── Google Sheet "Lead Tracker"
 (Indeed,     │   leadpipe (Go)         │     Companies · Contacts · Leads
 LinkedIn,    ├─► normalize → gate ─┐   │     Dashboard · Run log
 Tecnoempleo) │                     │   │
 discovery ───┘                     ▼   │
 (web search)          Claude: research & assess ──► leadpipe score/rows ──┤
                                    │                                      │
                                    └─► contacts ─► Gmail drafts (never sent)
```

- **`leadpipe`** (this repo, Go) does every deterministic step:
  - normalising raw board data into one job format;
  - extracting salary, seniority, city and work mode, work-permit wording, stack and platform signals;
  - hard gates and dedupe;
  - scores;
  - rows for the sheet.
- **A daily Claude scheduled task** follows [`RUNBOOK.md`](RUNBOOK.md):
  - pulls ads through the Indeed and Apify connectors;
  - runs `leadpipe`;
  - researches each company with [`prompts/assess_company.md`](prompts/assess_company.md);
  - finds hiring contacts with [`prompts/find_contacts.md`](prompts/find_contacts.md);
  - writes drafts with [`prompts/draft_email.md`](prompts/draft_email.md);
  - updates the tracker.

## Qualification rules (Spain profile)

**Hard gates.** A job that fails any of these is excluded, with the reason logged:
- stated salary below €56k gross;
- Barcelona roles can be onsite, hybrid or remote; any other city must be remote;
- excluded if the ad requires existing EU or Spanish work rights ("based in Spain" alone is only flagged);
- excluded if the title is junior or mid level, or if the ad's stated minimum experience is below 5 years (roles asking for 10+ years are flagged and rank higher);
- excluded if the ad doesn't use Python, Go or Node.js/TypeScript (only these three stacks are tracked; others are ignored);
- excluded if the company was assessed in the last 60 days, unless it has posted a new matching role.

**Company tier.** Every company and every ad is marked Tier 1, 2, 3 or unknown, after the trimodal pay model: Tier 1 benchmarks pay against local companies, Tier 2 against national market leaders, Tier 3 against global companies. The tier comes from all the signals together; salary is one of them, never decisive alone.

| Signal | Points |
|---|---|
| Disclosed salary midpoint (counts as two signals) | ≥ €90k +4 · ≥ €60k +2 · below −2 |
| Business model | own product +1 · IT for a non-tech business 0 · consultancy/outsourcing −5 (counts as two) |
| Clients | international +1 · national 0 |
| Equity | for every engineer +4 · for seniors +1 · none 0 |
| Hiring | cross-border / English / relocation +1 · local only 0 |

- 7 points or more is Tier 3, 2 or more Tier 2, anything lower Tier 1. Fewer than two known signals give `unknown`. Salary alone gives at most Tier 2.
- Research fills the signals; the company's ads fill any left unknown, and the highest salary its ads disclose counts.
- `tier_basis` lists the signals used, e.g. `auto 2: salary €74k, own product, international clients, equity for seniors`.
- **Manual override.** The tier column in the tracker is a dropdown. Change it and the next run keeps your choice (`tier_basis` becomes `manual; auto …`) and scores the company with your tier.
- Salary thresholds are the Spain senior medians, `tier2_salary` / `tier3_salary` in the market profile.

**Company score (decides outreach).** Scored out of 100:

| Factor | Weight |
|---|---|
| Industry (fintech first) | 25 |
| Maturity (≥200 people, post-Series B, or part of a group) | 20 |
| Platform work (scale or modernisation) | 25 |
| Tier (3 = 1.0, 2 = 0.85, unknown = 0.5, 1 = 0.3) | 25 |
| Sponsorship signals | 5 |

- Outreach needs the threshold for the company's tier: **60** for Tier 3, **65** for Tier 2 or unknown, **80** for Tier 1. Tier 2 and 3 are the focus; Tier 1 is still assessed and can reach outreach when it is exceptional on everything else.
- Outreach also needs a legal entity in the market, which the HQP permit requires, and no stated refusal of visa sponsorship.
- Every outreach company is flagged `survival_check`: ask whether they are default alive, their runway, and how they know they have product-market fit, on the first call.

**Role score (ranks ads).** Tier 40, scope 35, level 25. Salary has no factor of its own: it is one of the tier's signals, and the €56k floor stays a hard gate. Scope adds up the ad's wording: a rebuild or migration (0.35), scale stated in figures or as high traffic (0.20), owning standards or architecture decisions (0.20), Staff/Principal peers or an IC track (0.25), and removes 0.30 for maintenance-only wording.

**Cleanup.** Each run re-checks a rolling batch of tracked ads and companies. Ads that are no longer online (checked against the LinkedIn feed's active-jobs list), ads posted more than 30 days ago, and companies that no longer exist (or no longer operate in Spain) move to the `Leads archive` and `Companies archive` tabs, with the reason and evidence. Rows you are working on (`watching`, `applied`, `interviewing`) are only flagged, never moved. Set a status to `closed` yourself and the next run archives that row too.

**Other senior roles.** Staff/Principal Engineer, Solutions Architect/Engineer and consulting, freelance or fractional ads go to their own tab, `Other senior roles`, with a `track` column (`staff`, `solutions`, `consulting`). They pass the same hard gates (except that Solutions Architect/Engineer ads don't have to name Go, Python or Node.js, since those roles rarely ask for a language; they get the flag `stack_not_required`), get the same tier and role score, their companies are assessed and scored in Companies like any other, and the same cleanup checks and archives them. Day rates count at 220 working days a year, so the €56k floor is about €255 a day. The routing patterns are `role_tracks` in `config/global.yaml`.

**Flags to check by hand.** `hollow_title`: a Lead/Staff title on a maintenance-only role with no seniority signals in the ad.

**Outreach drafts never mention money**: no salary, range or rate.

All values live in [`config/`](config/).

## Usage

```bash
go build -mod=vendor -o leadpipe ./cmd/leadpipe

./leadpipe normalize --kind linkedin --in raw.json --out jobs.json      # appends
./leadpipe gate  --in jobs.json --seen seen.json --out-pass passed.json --out-excluded excluded.json
./leadpipe score --in assessments.json --out scored.json
./leadpipe rows  --kind companies --in scored.json --out company_rows.json
./leadpipe rows  --kind leads --in passed.json --out lead_rows.json
```

Every command takes `--market <code>` (default `es`) and `--config <dir>` (default `config`).

```bash
go test ./...
```

Dependencies are vendored (`vendor/`), so the build works without network access.

## Changing the search

| To change | Edit |
|---|---|
| Salary floor/target, cities, work-permit wording, sources, discovery queries | `config/markets/es.yaml` |
| Weights, pass threshold, industry tiers, re-assessment window, daily target | `config/global.yaml` |
| Add a market (e.g. Portugal) | Copy `config/markets/es.yaml` to `pt.yaml`, adjust it, and run with `--market pt` (or change the scheduled task's prompt) |
| Days before an ad is archived | `ad_max_age_days` in `config/global.yaml` |
| Free → paid data | Set `tier: paid` in `config/global.yaml`. This enables the sources marked `tier: paid` |

## Resources

| What | Where |
|---|---|
| Drive folder | [Spain Job Search](https://drive.google.com/drive/folders/1UtH9y7wEPC4piRhilc8nVStpdU8lBnQC) (`1UtH9y7wEPC4piRhilc8nVStpdU8lBnQC`) |
| Tracker | [Lead Tracker](https://docs.google.com/spreadsheets/d/1u8kJ1UjhqDVkLYUyGKIjW30dwgyN2xIHG73-n3CwltA/edit) (`1u8kJ1UjhqDVkLYUyGKIjW30dwgyN2xIHG73-n3CwltA`). Columns: [`docs/sheet-schema.md`](docs/sheet-schema.md) |
| CV: Senior | [PDF](https://drive.google.com/file/d/1N2wIuHBjSj_CWGlKLlPzavGfWmdWdgV5/view) (`1N2wIuHBjSj_CWGlKLlPzavGfWmdWdgV5`) |
| CV: Lead | [PDF](https://drive.google.com/file/d/187A0pnK8mw_G0NvjERXyR9PylAD7BLe3/view) (`187A0pnK8mw_G0NvjERXyR9PylAD7BLe3`) |
| CV: Architecture | [PDF](https://drive.google.com/file/d/1-ZMg0Smp1eXFdHyuBD1MPP6vwdoUkgQ5/view) (`1-ZMg0Smp1eXFdHyuBD1MPP6vwdoUkgQ5`) |
| Design | [`docs/specs/`](docs/specs/) |
| Build plan | [`docs/superpowers/plans/`](docs/superpowers/plans/) |

The CV PDFs are private in Drive. Before the first drafts go out, set each one to "Anyone with the link can view" so that recipients can open it.

## Schedule

- **When it runs:** a Claude scheduled task, "Daily lead pipeline (Spain)", every day at 06:41 Africa/Casablanca.
- **What each run does:** it clones the default branch, follows `RUNBOOK.md` with `MARKET=es`, and ends with a summary in its session. You get a push notification when a run finishes.
- **Pausing or changing it:** turn the task off in its settings, or edit its prompt. Changing the market in the prompt runs a different profile.
- **Before the first useful run:**
  - merge this branch into `main`;
  - reconnect Gmail with permission to create drafts;
  - set the three CV PDFs to "Anyone with the link can view".

## Privacy

Contacts hold only work-context data: name, title, LinkedIn URL, work email and where it came from. That data is used for one-to-one outreach. Mark `opt_out = yes` on a contact and the pipeline will never draft to them again.
