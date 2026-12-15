# Contributing to VeloCost

Thank you for your interest in contributing to **VeloCost**!

## Development Workflow

1. **Fork** the repository (`https://github.com/georgpad/velocost`) to your own GitHub account.
2. **Clone** your fork locally and create a feature/fix branch off **`develop`** (not `main`):
   ```bash
   git checkout develop
   git checkout -b feat/my-feature
   ```
3. **Follow Conventional Commits** so automated SemVer releases work cleanly:
   - `feat:` / `feat(scope):` — new feature (Minor bump `vX.+1.0`)
   - `fix:` / `perf:` / `security:` / `refactor:` / `build:` — bug/perf/security fix (Patch bump `vX.Y.+1`)
   - `feat!:` or `BREAKING CHANGE:` — breaking change (Major bump `v+1.0.0`)
   - `docs:` / `chore:` / `ci:` / `test:` / `style:` — non-release changes
4. **Verify locally** before opening a PR:
   - Go tests pass in `agent/` and `engine/` (`go test ./...`)
   - Helm chart lints cleanly (`helm lint deploy/helm/velocost`)
   - UI builds cleanly (`docker compose build ui` or `npm run build` in `ui/`)
5. **Open a Pull Request targeting `develop`**:
   - Fill out the PR template checklist.
   - CI (`test-and-lint`) runs automatically on every PR.
   - All PRs require review and approval from the maintainer (`@georgpad`).

## Release Promotion

- Only the repository maintainer promotes tested changes from **`develop` → `main`**.
- Merging into `main` automatically runs CI, bumps the SemVer version, publishes multi-arch GHCR images, and creates the GitHub Release.

## License

By contributing to VeloCost, you agree that your contributions will be licensed under the [Apache License 2.0](./LICENSE).
