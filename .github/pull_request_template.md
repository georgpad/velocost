## Summary
<!-- Describe what this PR changes and why -->

## Affected Components
- [ ] `agent/` (Go in-cluster collector)
- [ ] `engine/` (Go allocation engine, ClickHouse store & REST/gRPC API)
- [ ] `ui/` (Next.js + Tailwind + ECharts dashboard)
- [ ] `deploy/helm/` (Helm chart / ArgoCD)
- [ ] `.github/` / Docs / CI

## Release Impact (Conventional Commits)
<!-- Highest commit prefix merged into `main` determines the automatic SemVer release -->
- [ ] **No release** (`docs:`, `chore:`, `ci:`, `test:`, `style:`, or `[skip release]`)
- [ ] **Patch (`vX.Y.+1`)** (`fix:`, `perf:`, `security:`, `refactor:`, `build:`, `revert:`)
- [ ] **Minor (`vX.+1.0`)** (`feat:`)
- [ ] **Major (`v+1.0.0`)** (`feat!:` / `BREAKING CHANGE:`)

## Verification
- [ ] Go unit tests pass (`agent/` & `engine/`)
- [ ] Helm chart lints cleanly (`helm lint deploy/helm/velocost`)
- [ ] UI builds cleanly (`npm run build` / `docker compose build ui`)
- [ ] Tested locally via Docker Compose or on a Kubernetes cluster

## Breaking Changes / Deployment Notes
<!-- Note any Helm values, ClickHouse migration, or env var changes (or "None") -->
None
