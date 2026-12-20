# CLAUDE.md

This file provides guidance to Claude Code (claude.ai/code) when working with code in this repository.

## Overview

Personal fantasy football API (Go) that unifies ESPN and Sleeper leagues, plus Sleeper player stats/game logs and a scoring engine. It runs locally via `net/http` or on AWS Lambda behind an API Gateway HTTP API. The README has the endpoint table, deploy setup, and ESPN cookie rotation; design specs and plans live in `docs/superpowers/`.

## Commands

```bash
make test                      # go test ./...
go test ./internal/scoring -run TestName   # single test
API_KEY=dev SLEEPER_USERNAME=you make run  # API on :8080 (add ESPN_LEAGUE_IDS/ESPN_S2/ESPN_SWID for ESPN)
make build                     # linux/arm64 Lambda zip at dist/bootstrap.zip (reproducible: trimpath, fixed mtime)
make viewer-env && make viewer # local league viewer on 127.0.0.1:8081 (needs .env with API_URL, API_KEY)
make scoreaudit ARGS='-league espn:<id>'   # compare engine points vs ESPN's; needs ESPN cookies
make smoke                     # scripts/smoke.sh against a deployed API (needs API_URL, API_KEY, curl, jq)
scripts/test-ci-scripts.sh     # tests for the CI helper scripts
```

Deploys happen in GitHub Actions (`.github/workflows/deploy.yml`): PRs run tests + `terraform plan`; merge to `main` runs `terraform apply` + smoke. Terraform lives in `deploy/terraform` (app) and `deploy/bootstrap` (state bucket, OIDC, CI roles; `iam.tf` trust policies are tied to the repo's default OIDC subject). CI runs `terraform fmt -check`.

## Architecture

Three binaries in `cmd/`: `api` (the server/Lambda), `viewer` (local HTML UI that calls the *deployed* API with the key kept server-side), and `scoreaudit`. `cmd/api/main.go` is the composition root: it loads config (env, falling back to SSM for secrets), builds providers, and serves via `lambda.Start` when `AWS_LAMBDA_FUNCTION_NAME` is set, else `http.ListenAndServe`.

Layering under `internal/` (dependencies point down):

- `httpapi`: routes, `X-API-Key` middleware, JSON responses, structured logging. Thin; delegates to `service`.
- `service`: the core. Defines the provider interfaces (`LeagueProvider`, `StatsProvider`, `StateProvider`, `PlayerIndex`), joins league data with player identities, stats and scoring, enforces league ownership checks, and holds per-resource TTL caches (`internal/cache`, in-memory, lives only as long as a warm Lambda container).
- `providers/espn`, `providers/sleeper`: platform clients implementing those interfaces and translating to `domain` types. ESPN carries its own scoring/stat-ID tables (`tables.go`) and translates league rules into the engine's Sleeper-keyed stat model; rules it can't translate surface as `unsupportedRules`. `providers/httpx` is the shared HTTP client wrapper.
- `scoring`: computes points from **Sleeper-keyed** stat lines, with per-position replacement rules and derived (tier/step) stats. Matchup points are `pointsSource: "platform"` for ESPN-reported numbers and `"computed"` otherwise.
- `players`: Sleeper player index (~5MB dump) used to normalize IDs across platforms; lazy load with memory → S3 (`players.Store`) → Sleeper fallback, refreshed daily.
- `domain`: platform-neutral types and errors shared by all layers. League IDs are namespaced (`espn:123`, `sleeper:987`).
- `viewer`: embedded `templates/*.html` plus handlers and an API client; includes the cross-league "rooting guide" aggregation. `scoreaudit` backs the audit command.

Tests use hand-written fakes (`internal/service/fakes_test.go`) rather than a mocking library; provider tests run against fixtures/`httptest`.

## Notes

- `.env` is gitignored; copy `.env.example` or use `make viewer-env`.
- `.claude/worktrees/` holds a git worktree (`viewer-github-pages`) with in-progress work; it contains duplicate copies of the source. Search and edit the main tree unless told otherwise.
- Lambda secrets (API key, ESPN cookies) live in SSM under `/sports-api/`; the Lambda permissions boundary only allows that path.
