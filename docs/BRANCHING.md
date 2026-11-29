# Branches and workflows

| Branch | Purpose | What happens on push |
|---|---|---|
| `main` | Default branch, what the public repo shows. Tracks `prod`. | CI, Relate tests, security scan |
| `dev` | Integration. Feature branches merge here. | CI, Relate tests, Docker build, security scan, deploy to the **dev** environment |
| `prod` | Releases. Only changed by merging `dev` into it. | Same as dev, deploy to the **production** environment (needs reviewer approval) |

Flow: `feature/*` -> pull request into `dev` -> run **Promote dev to prod** (Actions tab) -> merge that pull request -> production deploys -> fast-forward `main` to `prod`.

## Workflows

| File | Trigger | Does |
|---|---|---|
| `ci.yml` | push and pull request on main, dev, prod | Go, Python, Rust tests; web build, unit tests, bundle budget, 7-viewport Playwright and axe |
| `relate.yml` | same | Go tests with the native Relate library (`-tags relate`) |
| `docker-build.yml` | dev, prod | Builds all 8 service images (nothing is pushed) |
| `deploy.yml` | push to dev or prod, or manual | Re-runs the checks, then deploys over SSH and health-checks. Skipped with a notice until secrets exist |
| `promote.yml` | manual | Opens the dev -> prod pull request |
| `security.yml` | push, pull request, weekly | gitleaks secret scan and CodeQL (Go, JS/TS, Python) |
| `dependabot.yml` | weekly | Dependency updates, targeted at `dev` |

## One-time setup in GitHub (needs repository admin)

1. Settings > Environments: create `dev` and `production`. On `production`, add **required reviewers**, and restrict deployment branches to `prod`.
2. Add secrets to each environment: `DEPLOY_HOST`, `DEPLOY_USER`, `DEPLOY_SSH_KEY`, `DEPLOY_PATH` (repository path on that server), and optionally `DEPLOY_HEALTH_URL`. The server needs Docker, a clone of this repository, and its own `.env` (never committed).
3. Settings > Branches: protect `dev` and `prod` (require pull requests and the CI checks; for `prod`, no direct pushes).
4. Add `GEMINI_API_KEY` on the server's `.env`, then run `make live-check` there.

The deploy workflow has not run against a real server. Until step 2 is done it only runs the checks.
