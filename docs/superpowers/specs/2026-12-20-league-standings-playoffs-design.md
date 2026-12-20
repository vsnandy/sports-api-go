# League standings and playoff context: design

Status: draft, awaiting approval. Size: small change (API fields plus viewer rendering).

## Intent

When looking at a league in the viewer, show at a glance which week is current, where the owner stands, and whether the viewed week is a playoff week. In the rooting guide, flag players whose appearance is in a league playoff matchup. The owner uses the viewer to decide whom to root for each week, and playoff games matter more than regular-season ones.

## Goals

- League page: marker for the API's current week (distinct from the viewed week), the owner's record and rank ("3rd, 9-4-0"), and a "Playoffs" indicator when the viewed week is at or after the league's playoff start week.
- Rooting guide: a "Playoffs" badge on each appearance (player + league) whose league is in a playoff week for the viewed week.
- Works for both ESPN and Sleeper leagues.

## Non-goals

- No playoff-odds, clinching, or bubble analysis. "Important for playoffs" means "this is a playoff matchup", nothing more.
- No full standings table, no new endpoint.
- No changes to scoring.

## Constraints

- The API's `League` has no record, rank, or playoff fields today; both providers return the underlying data but discard it. This needs `domain` and provider changes, not just viewer work.
- League detail is cached for 1 hour (`ttlLeague`), so records and rank can be up to an hour stale.
- The viewer calls the deployed API, so the API change must be deployed before the viewer shows anything.
- New fields must be additive; existing consumers keep working.

## Approaches considered

- **A. Extend the league response (chosen).** Add `playoffStartWeek` and `playoffTeams` to `League`, and `record` and `rank` to `Team`. No new calls, minimal surface. Cost: standings can be an hour stale.
- B. Separate `/standings` endpoint. Cleaner data model, but a new route, cache and per-league call for a small feature.
- C. Viewer-only with a hardcoded playoff week. Smallest, but cannot show standing and is wrong for leagues with a different playoff start.

## Design

- `domain.Team` gains `Record {Wins, Losses, Ties}` and `Rank` (1-based; 0 when unknown). `domain.League` gains `PlayoffStartWeek` (0 when unknown) and `PlayoffTeams`.
- ESPN provider: read the team record and standing from the team data it already fetches (`mTeam`), and playoff settings from `mSettings`.
- Sleeper provider: records from the rosters call it already makes; playoff start week and team count from the league settings.
- Viewer league page: show the owner's rank and record (the team with `Mine`), a "Playoffs" tag when `week >= PlayoffStartWeek`, and a "current" marker on the API's current week in the week picker and nav.
- Viewer rooting guide: `appearance` gains a `Playoff` bool, set from the league's `PlayoffStartWeek`; the template renders a badge. Playoff appearances sort no differently; this is context only.
- When playoff or record data is unavailable (zero values), the viewer omits the indicator rather than guessing.

## Left to the builder

- Exact JSON field names and the visual styling of badges.
- How ESPN and Sleeper report consolation-bracket matchups in playoff weeks. The default is to treat any matchup at or after the playoff start week as a playoff matchup unless the provider data distinguishes the winners' bracket cheaply.
- How the viewer learns the current week (the matchups response `meta.week`, or the season state), and whether to shorten the league cache.
- Tests: extend the existing provider fixtures and viewer tests.
