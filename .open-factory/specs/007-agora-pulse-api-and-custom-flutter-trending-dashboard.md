---
id: 007-agora-pulse-api-and-custom-flutter-trending-dashboard
title: Agora Pulse API and custom Flutter trending dashboard
status: approved
issue: 7
created: 2026-12-22T23:52:48.704Z
updated: 2026-12-23T00:14:17.167Z
---

# Agora Pulse API and custom Flutter trending dashboard

## Problem

Citizens need a useful read-only view of macro themes, volume, and sentiment without exposing individual reflections, small-group counts, stale AI output as fresh, or misleading trends across partial/suppressed weeks. The dashboard must reuse the custom Field Notes system and remain understandable offline and with accessibility services.

## Goals

- Serve bounded Town-only Pulse responses with independent suppression and output-leak checks.
- Distinguish current partial, final, suppressed partial/final, empty, and stale states without leaking internal totals.
- Render current region/theme aggregates and up to eight final historical weeks with honest volume/sentiment gaps.
- Implement the custom Pulse tab, region switching, refresh/offline/error/empty/suppressed/stale states, and accessible chart alternatives.
- Verify that no source ID, alias, raw or scrubbed reflection, identity, precise location, or small-theme canary appears in API/UI output.

## Non-goals

- Individual reflection permalinks/feeds, comments, likes, shares of raw text, user profiles, accounts, push notifications, or background polling.
- Editing Town aggregates in the API/client, joining Pulse queries to Self, or exposing aggregation-run/provider details.
- Precise location, admin-1 dashboards, real-time per-submission updates, or partial-versus-full-week volume comparisons.
- Persistent Pulse cache in local storage, interpolating across suppressed/missing weeks, or presenting AI summaries as verified fact.

## Data model and storage contract

### Source files

- **internal/api/pulse.go** — query validation, snapshot mapping, freshness/suppression enforcement, response schema, safe errors.
- **internal/storage/town_read.go** — narrow TownReader interface and bounded snapshot/theme queries; no Self method or join.
- **mobile/lib/features/pulse/** — Pulse state machine, repository, screens, theme cards, trend charts, and accessible data tables.
- **mobile/lib/api/agora_api_client.dart** — getPulse(region, weeks) using the spec 005 HTTPS client.
- **testdata/fixtures/pulse/** — synthetic published/suppressed/stale/leakage responses and SQL/contract fixtures.

### Town read model

Use only town.weekly_snapshots and town.weekly_themes from specs 003/006. Lifecycle mapping is:

- partial → public state partial, is_final=false.
- final → public state final, is_final=true.
- suppressed_partial → public state suppressed, is_final=false.
- suppressed_final → public state suppressed, is_final=true.
- No current-row → public state empty, is_final=false; this means “no current aggregate available,” not a claim of zero submissions.

For every non-final row, is_stale=true when generated_at is more than 75 minutes old (hourly schedule plus 15-minute grace). Final/suppressed_final rows are never stale. Empty current rows have is_stale=false. generated_at/input_through are shown only for non-empty rows. Pulse never reads self.aggregation_runs or Self source rows.

No Pulse data is persisted on the phone. A successfully loaded response may remain in memory while the app is backgrounded; process death clears it. This fits the secure-storage allowlist in spec 005.

## Public contracts and boundaries

### GET /v1/pulse?region=CC&weeks=8

- region is one uppercase ISO alpha-2 code in the current catalog; weeks is an integer 1–12, default 8. Invalid values return 400 VALIDATION_ERROR; unknown region returns 404 REGION_NOT_FOUND.
- Response uses Cache-Control: no-store, X-Content-Type-Options: nosniff, and the common problem+json contract. Access logs use the route template without the query string. p95 target is under 500 ms using the Town indexes and at most two bounded queries (snapshots, then themes for returned keys).
- current_week is the server-derived current UTC Monday week. history contains at most weeks prior rows ordered week_start descending, including final, suppressed_final, and any unfinalized prior partial/suppressed_partial rows. Clients plot only is_final=true published rows as final history.
- All objects forbid additional properties. themes contains at most 12 items; label ≤60 and summary ≤280 Unicode code points; sentiment score is −1… +1; volume_change_pct is numeric or null. Current partial volume is always null.

Published response shape:
~~~
{
  "region_code": "US",
  "catalog_version": 1,
  "current_week": {
    "week_start": "2026-12-21",
    "state": "partial",
    "is_final": false,
    "is_stale": false,
    "generated_at": "2026-12-23T12:00:00Z",
    "input_through": "2026-12-23T11:59:00Z",
    "total_submissions": 20,
    "sentiment": {"label": "mixed", "score": 0.05},
    "volume_change_pct": null,
    "themes": [{
      "key": "housing-costs",
      "label": "Housing costs",
      "summary": "Residents discuss housing costs and transit reliability.",
      "submission_count": 12,
      "sentiment": {"label": "negative", "score": -0.65},
      "volume_change_pct": null
    }]
  },
  "history": []
}
~~~

Suppressed current shape (sensitive fields are omitted, not populated with internal values):
~~~
{
  "region_code": "US",
  "catalog_version": 1,
  "current_week": {
    "week_start": "2026-12-21",
    "state": "suppressed",
    "is_final": false,
    "is_stale": false,
    "generated_at": "2026-12-23T12:00:00Z"
  },
  "history": []
}
~~~

Empty current has only week_start, state=empty, is_final=false, and is_stale=false. For suppressed/empty snapshots, total_submissions, input_through, sentiment, volume_change_pct, and themes must be absent recursively. History entries use the same snapshot/theme schema and include is_final so unfinalized rows are not plotted as final.

### Independent API safety checks

- Map lifecycle first, then independently suppress any published row with total_submissions<20 and omit any theme with submission_count<5 even if incorrect Town state/rows exist. Never serialize the omitted values.
- Strict-decode Town DTOs and validate response bounds. Run PII-pattern checks over every label/summary; detection returns 503 PULSE_VALIDATION_FAILED with no aggregate payload and only a safe log code. Source-shingle validation remains the worker’s responsibility because Pulse must not read Self.
- TownReader exposes only listSnapshots/listThemesForKeys. Query tests reject any self schema reference, join, source UUID/alias column, or unbounded request.

## Behavioral invariants and state transitions

1. **Read isolation:** Pulse execution reads Town only. It never compensates for a missing/stale snapshot by querying Self, and it never returns internal suppressed totals or failed-run details.
2. **Freshness:** last good partial data remains visible when stale, paired with last-updated time and a warning that recent reflections may be missing. Final history remains labeled final. A provider/worker outage does not erase client-visible last good data.
3. **Partial semantics:** current partial data is labeled with its week and generated time; its region/theme volume_change_pct is null and it is excluded from final trend lines/bars. No partial-versus-full percentage is calculated in the client.
4. **Suppression semantics:** suppressed current/history entries produce a privacy message/gap with no exact count, sentiment, theme key/label/summary, or volume. Missing weeks remain gaps; the client never interpolates across them.
5. **Empty semantics:** no current row produces the generic unavailable message and permits browsing final history. It does not claim zero submissions or distinguish no participation from first-run worker failure.
6. **Empty themes:** a published region with no theme reaching 5 shows region aggregate plus “No theme has enough support to share privately yet,” without small-theme details.
7. **Refresh:** pull-to-refresh and foreground refresh when the last attempt is over five minutes old are allowed. No background polling or push. Loading shows skeletons without fabricated values; refresh failure preserves already loaded memory data and adds offline/stale messaging.
8. **Region switching:** each request receives a monotonically increasing generation ID. Only the latest region/generation may update state; late responses cannot mix one country’s header with another’s data. Changing region does not alter Write’s weekly allowance.
9. **History rendering:** final published rows supply region volume/sentiment points and same-theme-key history. suppressed_final and unfinalized/missing rows are labeled gaps. Null volume means no comparable previous final published row, not 0% change.
10. **Process death/offline:** memory cache is lost on process death. Offline with memory data shows that data’s timestamp plus “You’re offline. This pulse may be out of date.” Offline without data shows a full retry state and no skeleton indefinitely.

## UX and interaction nuances

Reuse every Agora Field Notes token/component rule from spec 005: warm paper/ink, civic teal, Source Serif 4 display, Inter body, light/dark contrast, 24dp margins, 16dp grid, 600dp maximum width, 48dp targets, dynamic type to 200%, visible focus/semantics, and reduced motion.

- **Pulse tab:** country/week header, refresh action, current snapshot, persistent notice “AI-generated themes and summaries; may be imperfect. Individual reflections are never shown,” then final history. No social action bars or individual permalinks.
- **Current published card:** region sentiment chip and total, partial/stale labels, generated timestamp, then theme cards. Theme cards show label, summary, published submission_count, sentiment text/icon, and expansion for same-key final history. Current volume says “Partial week—no volume comparison.” Final null volume says “No comparable final week,” not “0%.”
- **Sentiment:** positive uses civic teal, negative uses error brick, neutral uses muted ink, and mixed uses an amber icon/background with primary-text label. Every sentiment also has explicit text and an accessible semantic value; color is never the only indicator.
- **Suppressed:** “Not enough reflections to share this country’s pulse privately yet.” Do not show 19/20 thresholds as a progress count or reveal how many more are needed. Historical suppressed weeks say “Not published for privacy” and appear as chart gaps.
- **Empty:** “No current-week aggregate is available yet. Check back after the next hourly update or explore recent final weeks.” Empty-theme message is distinct and never implies zero submissions.
- **Stale/offline/error:** stale banner states the last successful generated_at and that recent reflections may be missing. Offline/error offers Retry; already loaded memory data remains below the banner. Provider codes and raw errors are never shown.
- **Trends:** up to eight final published weeks use a civic-teal volume bar chart and a separate labeled sentiment chart (−1 to +1). Partial current data is excluded. Suppressed/missing/unfinalized weeks are labeled gaps with no connecting interpolation. Theme expansion uses only matching final theme keys.
- **Accessibility:** every chart has a semantic summary and an expandable textual data table with week, value, and state. Focus order follows header → current → themes → history; chart points have labels or are excluded from focus in favor of the table. Reduced motion disables chart animation and skeleton shimmer.

## Non-functional requirements and security

- Town-only narrow repository, bounded queries/response sizes, no-store, strict DTO/response validation, independent suppression, PII output scan, safe logs, and no query-string logging.
- Automated response-schema tests forbid raw_text, scrubbed_text, submission_id, alias, install/session values, payload/weekly HMACs, coordinates, and provider metadata. Canary tests use unique small counts/theme labels to detect recursive leakage.
- Memory-only client cache, latest-generation region switching, no background network, no analytics/crash content, and no release TLS bypass inherit spec 005.
- Charts remain usable at 200% text scaling and with screen readers; textual tables are equivalent, not optional hidden diagnostics. Performance targets exclude provider work because Pulse performs none.
- Residual risks: AI semantic errors that pass automated checks, coarse-country misclassification, re-identification despite thresholds, and stale data during long outages. Show AI/stale labels and document thresholds rather than claiming anonymity guarantees.

## Approach and alternatives

Implement a Town-only read projection with defense-in-depth suppression and a custom accessible Flutter presentation per ADRs 002/004/005. Alternatives rejected: direct Self queries for freshness/empty state, exposing internal counts for transparency, incremental realtime updates, persistent dashboard cache, interpolated trend lines, stock Material 3 charts without textual equivalents, or hiding stale/AI labels.

## Acceptance scenarios

- [ ] **Happy path / published Pulse:** given 20 synthetic current rows and valid Town aggregates, when GET Pulse and the Flutter tab run, then current partial/theme metrics render with AI/partial labels, null volume, and no source-level fields.
- [ ] **Edge / suppression boundaries:** given region totals 19/20 and theme counts 4/5 plus incorrect published Town metadata, when API mapping runs, then independent checks omit every suppressed total/theme recursively and the UI shows only the generic privacy message.
- [ ] **Edge / lifecycle and freshness:** given partial, final, suppressed_partial, suppressed_final, empty, and 74/75-minute-old rows, when mapping/rendering runs, then state/is_final/is_stale and available fields match the contract exactly.
- [ ] **Failure / stale provider outage:** given last good memory/Town data and missed worker schedules, when Pulse refreshes, then last good data remains with generated time/stale/offline warning and Retry while no Self fallback or provider error detail appears.
- [ ] **Edge / historical gaps:** given final, suppressed_final, missing, unfinalized, and partial-current weeks, when charts render, then only final published points are plotted, gaps are labeled, no interpolation occurs, and null volume is not shown as zero.
- [ ] **Failure / leakage canary:** given unique raw or scrubbed text, source UUIDs, aliases, identity/coordinate fields, PII summaries, and small-theme labels in fixtures, when contract/schema/UI tests run, then none appears in serialized responses, semantics, logs, or screenshots and unsafe output fails closed.
- [ ] **Edge / region race:** given slow region A and fast region B responses in reverse order, when switching countries, then only generation B updates the header/cards/charts and Write’s weekly state is unchanged.
- [ ] **Failure / offline and process death:** given loaded and unloaded memory states, when connectivity is lost or the process dies, then timestamped memory data or a full retry state appears respectively and no Pulse cache is persisted.
- [ ] **Edge / accessibility:** given light/dark, 200% text scale, screen reader, reduced motion, and small screens, when golden/semantics/integration tests run, then all cards/charts/tables/actions remain perceivable and operable without color-only meaning or clipping.
- [ ] **Failure / unsafe Town output:** given malformed DTOs, >12 themes, oversized summaries, or PII-pattern output, when Pulse handles the request, then it returns 503 PULSE_VALIDATION_FAILED without aggregate content or sensitive logs.

## Open questions and decisions log

| Question | Decision | Status |
| --- | --- | --- |
| History | Default 8, maximum 12 prior weeks; final published points only in trends | confirmed |
| Freshness | 75-minute stale threshold for non-final snapshots | confirmed for this draft |
| Empty state | Generic no-current-aggregate message; never claims zero or queries Self | confirmed |
| Client cache | Memory only; foreground/pull refresh; no background polling | confirmed |
| Charts | Separate volume/sentiment views, labeled gaps, no interpolation, textual table equivalent | confirmed for this draft |
| API defense | Independent region/theme suppression plus strict schema and PII checks | confirmed |

No blocking questions remain.

## Subtasks

Deferred to /plan. Expected order: TownReader/DTO and lifecycle mapping; suppression/leakage contract fixtures; Pulse endpoint; Flutter repository/state/region race handling; current/theme cards; accessible history charts/tables; offline/stale/accessibility E2E and docs.

## Test plan

- **Unit / integration (engineer):** lifecycle/freshness mapping, independent 19/20 and 4/5 suppression, strict response schemas, bounded Town-only SQL, PII/canary scans, null/volume/history rules, Pulse state transitions, latest-generation region switching, and chart gap/table transformation logic.
- **Black-box contract (qa):** call GET Pulse externally across valid/invalid queries and synthetic Town fixtures; recursively inspect JSON for forbidden fields/canaries/suppressed values, verify no-store/safe errors/log route templates, and compare UI output with public responses only.
- **Mobile E2E (qa):** Android/iOS flows for loading, refresh, offline with/without memory data, process death, stale data, region races, empty/suppressed/empty-theme states, final history gaps, and Write/Pulse independent weekly state.
- **Visual/accessibility (qa):** Field Notes golden tests in light/dark and 200% text scale, contrast/semantics/focus/touch-target checks, screen-reader chart-table equivalents, and reduced-motion verification.
- **Commands after implementation:** go test ./...; go test -race ./...; go vet ./...; from mobile/: flutter analyze, dart format --output=none --set-exit-if-changed ., flutter test, and documented flutter test integration_test devices. No verification is claimed during authoring.

## Documentation impact

Update docs/api.md with published/suppressed/empty/history schemas and freshness rules; docs/privacy.md with independent suppression/no-Self-read guarantees and residual risks; docs/architecture.md Town read flow; README with synthetic Pulse screenshots and refresh behavior; docs/ai-evaluation.md with links to AI/stale labeling. Keep chart images and summaries synthetic.

## Rollout and rollback

Enable Pulse only after worker publication, suppression, and fake-provider recovery pass in closed synthetic testing. Roll out read-only to a limited region set before general availability. Roll back by disabling Pulse and pausing the worker while preserving Town and the last good client experience on already loaded versions. API rollback requires backward-compatible response DTOs; never delete Town/Self or expose suppressed internals as a debugging shortcut. Confirmed bad final aggregates follow the worker incident/forward-correction process.
