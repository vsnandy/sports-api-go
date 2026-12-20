# League Standings and Playoff Context Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** Show the current week, the owner's record and rank, and a playoff indicator on the league page, and a "Playoffs" badge on rooting-guide appearances.

**Architecture:** Additive fields on `domain.League`/`domain.Team`, filled by the ESPN and Sleeper providers from data they already fetch. The service adds the live current week to the league response's `meta.week`. The viewer reads those fields and renders them; nothing new is called.

**Tech Stack:** Go 1.26, `net/http`, `html/template`, hand-written fakes and `httptest` fixtures (no mocking library).

**Spec:** `docs/superpowers/specs/2026-12-20-league-standings-playoffs-design.md`

## Global Constraints

- New API fields are additive; existing JSON fields and existing tests keep working.
- Zero values mean "unknown": `PlayoffStartWeek == 0`, `Team.Rank == 0`, `Meta.Week == 0`. The viewer omits the matching indicator for unknown values and never prints "0th" or "0-0".
- "Playoff week" means `PlayoffStartWeek > 0 && week >= PlayoffStartWeek`. No bubble or odds analysis.
- Standings can lag; the league cache (`ttlLeague`) drops from 1 hour to 15 minutes (my call, so records don't sit stale for a full hour).
- The viewer reads the deployed API, so the API change must be deployed (merge to `main`) before the viewer shows anything.
- The branch `worktree-viewer-github-pages` also edits `internal/viewer` (`handlers.go`, `rooting.go`, templates). Expect conflicts in those files and resolve against whichever lands first.

## Review Focus

- Offseason (state week 0): league `meta.week` is omitted and the viewer shows no "current" marker.
- Provider supplies no playoff start (Sleeper `playoff_week_start` of 0): no "Playoffs" tag on the league page and no badge in the rooting guide.
- A league with no `Mine` team or a team with rank 0: no standing line, no crash.
- Ties: record renders "9-4-1" only when ties > 0, otherwise "9-4".
- Ordinals around the teens: 11th, 12th, 13th, 21st, 22nd, 23rd.

---

### Task 1: Domain fields, current week in league meta, shorter league cache

**Files:**
- Modify: `internal/domain/domain.go` (Team, League)
- Modify: `internal/service/leagues.go:44-50` (`League`)
- Modify: `internal/service/service.go:39` (`ttlLeague`)
- Test: `internal/service/service_test.go`, `internal/domain/domain_test.go`
- Modify: `README.md` (League detail row)

**Interfaces:**
- Produces: `domain.Record{Wins, Losses, Ties int}` with JSON `wins`, `losses`, `ties`; `Team.Record Record` (`record`) and `Team.Rank int` (`rank`); `League.PlayoffStartWeek int` (`playoffStartWeek`) and `League.PlayoffTeams int` (`playoffTeams`). `Service.League` returns `domain.Meta{Season, Week}` where `Week` is the current NFL week (0 in the offseason or if state fails).

- [ ] **Step 1: Write the failing tests.** In `service_test.go`, `TestLeagueMetaCarriesCurrentWeek`: with the fake state provider at week 3, `svc.League(...)` returns `meta.Week == 3`; with state week 0, `meta.Week == 0`. In `domain_test.go`, `TestTeamStandingJSON`: marshalling `Team{ID:"1", Record: Record{9,4,0}, Rank: 3}` contains `"record":{"wins":9,"losses":4,"ties":0}` and `"rank":3`.
- [ ] **Step 2: Run to verify failure.** `go test ./internal/service ./internal/domain -run 'TestLeagueMetaCarriesCurrentWeek|TestTeamStandingJSON'` → FAIL (undefined fields / week 0).
- [ ] **Step 3: Implement.** Add the types and fields above to `domain.go`. In `Service.League`, call `s.state(ctx)` after resolving the league; on error leave `Week` 0 (log nothing, best effort); set `Meta.Week = st.Week`. Change `ttlLeague` to `15 * time.Minute`.
- [ ] **Step 4: Verify.** `go test ./...` → PASS (fix any `ttlLeague` assertion in existing cache tests).
- [ ] **Step 5: Docs and commit.** Add a README line under Scoring/League detail: league detail includes `playoffStartWeek`, `playoffTeams`, and per-team `record` and `rank`; `meta.week` is the current week. `git add -A && git commit -m "feat(api): team record/rank, playoff settings, current week on league detail"`.

### Task 2: ESPN provider fills record, rank, and playoff settings

**Files:**
- Modify: `internal/providers/espn/league.go` (`leagueJSON`, `teamJSON`, `League`)
- Modify: `internal/providers/espn/testdata/league.json`
- Test: `internal/providers/espn/espn_test.go` (`TestLeague`)

**Interfaces:**
- Consumes: Task 1 domain fields.
- Produces: ESPN `League()` sets `PlayoffStartWeek = matchupPeriodCount + 1` (0 when the count is 0), `PlayoffTeams = playoffTeamCount`, and per team `Record` from `record.overall` and `Rank` from `playoffSeed`.

- [ ] **Step 1: Extend the fixture and write the failing test.** Add `settings.scheduleSettings {"matchupPeriodCount": 14, "playoffTeamCount": 6}` and per team `"record":{"overall":{"wins":9,"losses":4,"ties":0}}`, `"playoffSeed":3` (a second team with different values, one with ties 1). `TestLeague` asserts `PlayoffStartWeek == 15`, `PlayoffTeams == 6`, and each team's `Record` and `Rank`.
- [ ] **Step 2: Run** `go test ./internal/providers/espn -run TestLeague` → FAIL.
- [ ] **Step 3: Implement.** Add `ScheduleSettings struct{MatchupPeriodCount, PlayoffTeamCount int}` under `Settings`, `Record struct{Overall struct{Wins, Losses, Ties int}}` and `PlayoffSeed int` to `teamJSON`; map them in `League`. The existing `mSettings`/`mTeam` views already request this data, so no fetch changes.
- [ ] **Step 4: Run** `go test ./internal/providers/espn` → PASS.
- [ ] **Step 5: Live check (field names).** With real ESPN cookies, `make run` and `curl -H 'X-API-Key: dev' localhost:8080/v1/nfl/leagues/espn:<id>`; confirm `playoffStartWeek`, `playoffTeams`, and per-team `record`/`rank` are populated. If a field is zero, inspect the raw ESPN response and correct the JSON tags (the fixture is a best-effort shape).
- [ ] **Step 6: Commit.** `git commit -am "feat(espn): record, seed, and playoff settings on league detail"`.

### Task 3: Sleeper provider fills record, rank, and playoff settings

**Files:**
- Modify: `internal/providers/sleeper/leagues.go` (`leagueJSON`, `rosterJSON`, `League`)
- Modify: `internal/providers/sleeper/testdata/league.json`, `testdata/rosters.json`
- Test: `internal/providers/sleeper/sleeper_test.go` (`TestLeague`, new `TestLeagueRankOrdering`)

**Interfaces:**
- Consumes: Task 1 domain fields.
- Produces: Sleeper `League()` sets `PlayoffStartWeek` from `settings.playoff_week_start` (0 stays 0), `PlayoffTeams` from `settings.playoff_teams`; per team `Record` from roster `settings.wins/losses/ties`; `Rank` computed 1..N by wins descending, then points for (`fpts + fpts_decimal/100`) descending, then roster ID ascending. Sleeper provides no rank itself.

- [ ] **Step 1: Extend fixtures and write failing tests.** League fixture gets `"settings":{"playoff_week_start":15,"playoff_teams":6}`. Roster fixture gets `"settings":{"wins":9,"losses":4,"ties":0,"fpts":1200,"fpts_decimal":50}` (and a second roster with fewer wins). Update `TestLeague`'s `wantTeams` to include `Record` and `Rank`, and assert the playoff fields. `TestLeagueRankOrdering`: two rosters with equal wins are ranked by points for; equal wins and points fall back to lower roster ID first.
- [ ] **Step 2: Run** `go test ./internal/providers/sleeper -run 'TestLeague'` → FAIL.
- [ ] **Step 3: Implement.** Add `Settings` structs to `leagueJSON` and `rosterJSON`; compute rank over the `teams` slice after building it (sort a copy of indexes, assign `Rank`).
- [ ] **Step 4: Run** `go test ./internal/providers/sleeper` → PASS.
- [ ] **Step 5: Commit.** `git commit -am "feat(sleeper): record, computed rank, and playoff settings on league detail"`.

### Task 4: League page shows current week, standing, and playoff tag

**Files:**
- Modify: `internal/viewer/view.go` (`leagueView`, `buildLeagueView`, new helpers)
- Modify: `internal/viewer/handlers.go` (`league` handler, `funcs` if needed)
- Modify: `internal/viewer/templates/league.html`, `internal/viewer/templates/base.html` (CSS)
- Test: `internal/viewer/view_test.go`, `internal/viewer/viewer_test.go` (extend `leagueJSON` fixture)

**Interfaces:**
- Consumes: `domain.League` fields from Task 1; `Meta` from the league call (`meta.Week` is the current week).
- Produces:
  - `buildLeagueView(lg domain.League, ms []domain.Matchup, meta Meta, current int) leagueView`.
  - `leagueView` gains `CurrentWeek int`, `Playoffs bool`, `Standing string`.
  - `ordinal(n int) string`, `recordText(r domain.Record) string`, and `isPlayoffWeek(start, week int) bool`, reused by Task 5.

- [ ] **Step 1: Write failing unit tests (`view_test.go`).**
  - `TestOrdinal`: 1→"1st", 2→"2nd", 3→"3rd", 4→"4th", 11→"11th", 12→"12th", 13→"13th", 21→"21st", 22→"22nd", 23→"23rd".
  - `TestRecordText`: `{9,4,0}`→"9-4", `{9,3,1}`→"9-3-1".
  - `TestIsPlayoffWeek`: `(15,15)` true, `(15,14)` false, `(0,17)` false.
  - `TestBuildLeagueViewStanding`: a league with `Mine` team rank 3 record 9-4 → `Standing == "3rd · 9-4"`; no `Mine` team → `Standing == ""`; `Mine` with `Rank == 0` → `Standing == ""`. `Playoffs` is true only when the viewed week is a playoff week. `CurrentWeek` equals the `current` argument.
- [ ] **Step 2: Write the failing page test (`viewer_test.go`).** Extend the fake `leagueJSON` with `"playoffStartWeek":3,"playoffTeams":6`, a `Mine` team with `"rank":3,"record":{"wins":9,"losses":4,"ties":0}`, and `"meta":{"season":2026,"week":3}` (week 3 viewed, so the default page is a playoff week). `TestLeaguePagePlayoffContext` asserts the body contains "3rd · 9-4" and "Playoffs"; `TestLeaguePageCurrentWeekMarker` asserts `Week 3 (current)` appears in the week picker while `Week 2` has no marker when viewing `?week=2`.
- [ ] **Step 3: Run** `go test ./internal/viewer` → FAIL (compile errors, then assertions).
- [ ] **Step 4: Implement.** In the `league` handler, keep the `Meta` returned by the league call and pass its `Week` as `current`. Add the three helpers and the new view fields in `view.go`; `Standing` is empty unless a `Mine` team has `Rank > 0`. In `league.html`, add the standing and a `Playoffs` tag to the header line, a "· current week" note when `eq .Week .CurrentWeek`, and `{{if eq . $.CurrentWeek}} (current){{end}}` on each picker option. Add a small `.tag.playoff` style in `base.html`.
- [ ] **Step 5: Run** `go test ./internal/viewer` → PASS. Update existing calls to `buildLeagueView` in tests.
- [ ] **Step 6: Commit.** `git commit -am "feat(viewer): current week, standing, and playoff tag on league page"`.

### Task 5: Rooting guide flags playoff appearances

**Files:**
- Modify: `internal/viewer/rooting.go` (`appearance`, `buildRooting`)
- Modify: `internal/viewer/templates/rooting.html`, `internal/viewer/templates/base.html` (CSS)
- Test: `internal/viewer/rooting_test.go`

**Interfaces:**
- Consumes: `isPlayoffWeek(start, week int) bool` from Task 4; `leagueWeek.League.PlayoffStartWeek`.
- Produces: `appearance.Playoff bool`, set per appearance from the league's start week and the viewed week.

- [ ] **Step 1: Write the failing test.** `TestRootingFlagsPlayoffAppearances`: two leagues share one player; league A has `PlayoffStartWeek: 15`, league B has `0`; viewed week 15. The player's `Apps` has `Playoff == true` for A and `false` for B. A second assertion at week 14 sees both false. Render the page via the handler fixture and assert the A chip contains "Playoffs" and the B chip does not.
- [ ] **Step 2: Run** `go test ./internal/viewer -run TestRootingFlagsPlayoffAppearances` → FAIL.
- [ ] **Step 3: Implement.** Add the field, set it where `appearance` is built using `isPlayoffWeek(lw.League.PlayoffStartWeek, v.Week)`, and in `rooting.html` render `<i class="po">Playoffs</i>` inside the chip when `.Playoff`. Sorting is unchanged (context only).
- [ ] **Step 4: Run** `go test ./...` → PASS.
- [ ] **Step 5: Commit.** `git commit -am "feat(viewer): flag playoff appearances in the rooting guide"`.

### Task 6: End-to-end check

- [ ] **Step 1:** `go vet ./... && go test ./...` → clean.
- [ ] **Step 2:** Run the API locally with ESPN and Sleeper credentials, run `make viewer` against it (API_URL pointing at localhost:8080 in `.env`), and open a league page and `/rooting` for the current week and for a regular-season week. Confirm: current-week marker, standing line, Playoffs tag only from the playoff start week, and badges in the rooting guide.
- [ ] **Step 3:** Open a PR. Note in the description that the viewer needs the API deployed (merge to `main`) first, and that `worktree-viewer-github-pages` may conflict in `internal/viewer`.
