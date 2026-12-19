# Release Runbook

Checklist for cutting a `vX.Y.Z` release of Millennium Helpers. Follow in order; do not tag until the preflight gates pass locally.

For packaging/automation background, see [CONTRIBUTING.md](../CONTRIBUTING.md#versioning).
Full docs index: [README.md](README.md). Licensing / release payload notice:
[licensing.md](licensing.md) (Linux/Windows assets must include
`third_party/MILLENNIUM-LICENSE.md`).

---

## 0. Preconditions

- [ ] Working tree is clean except for intentional release changes
- [ ] Release branch is based on the latest `origin/main`
- [ ] You know the target version (semver; bump minor for features, patch for fixes)
- [ ] GitHub CLI authentication works: `gh auth status`
- [ ] CodeQL default setup is disabled when `.github/workflows/codeql.yml` is present:
  `gh api repos/bolens/millennium-helpers/code-scanning/default-setup`
  must report `"state": "not-configured"` (advanced and default setup cannot run together)
- [ ] `PACKAGING_PAT` is configured in repo secrets (required for auto packaging PR + publish).
  Verify (repo admin): Settings → Secrets and variables → Actions → `PACKAGING_PAT` exists.
  Optional smoke: `gh workflow run "CD: Deployment & Release Automation" -f tag_name=v-draft -f skip_ci_gate=true`
  and confirm the packaging job does not fail with a missing-secret error (cancel after that check if desired).
- [ ] Dev tools installed per [CONTRIBUTING.md § Development requirements](../CONTRIBUTING.md#development-requirements)
  (`make setup`, plus **`pwsh`** for Windows tests; **Docker** if you will run `make test-all-distros`)

---

## 1. Local preflight (required)

Run these from the repo root. **Do not skip lint/shellcheck.**

```bash
# Install shellcheck + ruff if needed (see CONTRIBUTING for pwsh / Docker / shells)
make setup

# ShellCheck + ruff + VERSION/man/completions gates
make lint

# Go unit tests + dispatcher smokes (also in check-all)
make test-go

# Full local Bash unit + behavioral suite
make test

# Windows Pester (requires pwsh + Pester module; not part of check-all)
make test-windows

# Optional but recommended before a major/minor release:
# Dockerized Debian / Ubuntu / Fedora runs (needs Docker)
make test-all-distros
```

`make lint` includes govulncheck. A new Go standard-library advisory can fail it on
an unchanged `main`; when the report says `Fixed in: <pkg>@go1.X.Y`, land a
[Go toolchain bump](#go-toolchain-bumps) first and release after it.

If hooks fail with `No module named pre_commit`, or a `make` target cannot import
`yaml`, see [CONTRIBUTING.md § Local tooling problems](../CONTRIBUTING.md#local-tooling-problems).

`make check-all` is shorthand for `make lint` + `make test-go` + `make test`. Prefer running `make test-windows` as well before tagging. If `pwsh` or Docker is missing, install them (or use the Dev Container) rather than skipping those gates for a release.

Extra packaging gates (also covered by some CI workflows):

```bash
make check-version         # VERSION ↔ Scoop / Winget / Homebrew / Arch / Nix / deb / rpm / Chocolatey / .SRCINFO
make check-packaging       # Scoop/Winget/Chocolatey/deb/rpm/Formula structural matrix
make check-man             # every command has a man page
make check-docs            # docs index / Related footers / man / licensing cross-links
make check-licensing       # alias for check-docs
make check-winget          # Winget manifest structure
make check-completions
```

Arch packaging helpers (also run via pre-commit when relevant):

```bash
make sync-git-srcinfo      # -git .SRCINFO from PKGBUILD (recipe changes only)
make sync-stable-srcinfo   # from-source package .SRCINFO from PKGBUILD
make sync-bin-srcinfo      # -bin package .SRCINFO from PKGBUILD
```

With `pre-commit install` + `pre-commit install --hook-type pre-push`, from-source/`-bin`
`.SRCINFO` (and `-git` when that recipe changes) sync on commit, and `make lint`
(includes `check-version`) runs on every push (see [CONTRIBUTING.md § Versioning](../CONTRIBUTING.md#versioning)).
Do **not** bump Arch `-git` `pkgver` on every commit — `pkgver()` is authoritative at `makepkg` time.

---

## 2. Version bump

Use the automated pre-tag bump — do **not** hand-edit packaging version fields or `.SRCINFO`.

```bash
make bump-version VERSION=X.Y.Z
# then edit CHANGELOG.md under ## [X.Y.Z] - YYYY-MM-DD
make check-version
```

Details (what each file gets, hash timing, tip-of-main exclusions):
[CONTRIBUTING.md § Versioning](../CONTRIBUTING.md#versioning).

| File | What changes |
| --- | --- |
| `VERSION` | `X.Y.Z` (via `bump-version`) |
| `pyproject.toml` | `version = "X.Y.Z"` (via `bump-version`) |
| `CHANGELOG.md` | Move notes under `## [X.Y.Z] - YYYY-MM-DD` (**manual**) |
| `Formula/millennium-helpers.rb` | tag archive URL (sha256 later via packaging PR) |
| `Formula/millennium-helpers-bin.rb` | Linux release tarball URL (sha256 later) |
| `packaging/scoop/millennium-helpers.json` | `version` + tag zip URL |
| `packaging/scoop/millennium-helpers-bin.json` | `version` + Windows zip URL |
| `packaging/winget/*.yaml` | `PackageVersion` + installer URL / `ReleaseDate` |
| `packaging/winget-git/*.yaml` | Tip-of-main only (`0.0.0-git`); **not** bumped with `VERSION` |
| `packaging/millennium-helpers/{PKGBUILD,.SRCINFO}` | from-source `pkgver` + tag archive |
| `packaging/millennium-helpers-bin/{PKGBUILD,.SRCINFO}` | `-bin` `pkgver` + Linux tarball |
| `packaging/deb/**`, `packaging/rpm/**`, `packaging/chocolatey/**` | package versions (hashes later where pinned) |
| `nix/release-info.nix` | `version` (`srcAssetHash` / `srcGitHash` later via packaging PR) |

Hashes stay on the previous release until the tag’s packaging PR runs
`update-packaging-versions.sh`. Nix/Arch CI may notice “Release asset not published yet” and
skip the `-bin` tarball build until after the tag — that is expected.

---

## 3. Open and merge the release PR

```bash
git add -A
git status   # review: no secrets, no build artifacts
git commit -m "$(cat <<'EOF'
release: vX.Y.Z <short summary>

EOF
)"
git push -u origin HEAD
gh pr create --base main --fill
gh pr merge --auto --squash --delete-branch
```

Queue squash auto-merge after opening the PR. GitHub merges only after the
required PR checks pass (Go tests on Linux, Windows, and macOS, plus Woodpecker).
Do not push the release commit directly to `main` or bypass branch protection.
Wait for the merge instead of merging again by hand:

```bash
gh event listen --resource "$(gh pr view --json url --jq .url)" \
  --event com.github.pull_request.state.changed.v1 --timeout 2h
gh pr view --json state --jq .state   # MERGED
git switch main
git pull --ff-only origin main
```

---

## 4. Wait for CI on the merged release commit

Before tagging, confirm the merged commit on `main` is green. PR checks alone are
not sufficient because the release gate queries runs for the exact tag SHA.

```bash
make release-gate            # or: make release-gate SHA=<commit>
```

[`scripts/ci/release-gate-status.sh`](../scripts/ci/release-gate-status.sh) reads the
required workflow list from `release.yml`, so it cannot drift from the real gate. It
exits `0` when green, `1` when a run failed, and `2` while runs are pending. Run it
again until it reports green; inspect failures with `gh run view <run-id> --log-failed`.

Every gate workflow filters `main` pushes by path, so a release commit that touches
only versions and packaging may show some of them as
`not run (path filter; runs on tag push)`. That is expected: GitHub ignores path
filters for tag pushes, and the CD gate waits for those runs on the tag SHA. Before
tagging, Woodpecker must be green and every workflow that did run must be green.

Packaging installs and audits that need published assets (`homebrew.yml`,
`pkgbuild.yml`, `package-install-windows.yml`, and similar) are checked later, when
the release is finalized, not by this gate.

Critical workflows for a release commit (**CD pre-build gate** — all must pass on the tag SHA):

- **CI: Cross-Platform Test Suite**
- **Woodpecker** on the exact main commit: portable quality, contracts, workflow audits, Nix, and source policy
- **CI: Shell Completions Validation**
- **CI: Go**
- **CI: Package Manifests Validation**
- **CI: PowerShell Script Analysis**
- **CI: CodeQL**

`skip_ci_gate` on workflow_dispatch is allowed only for `tag_name=v-draft`. Real `vX.Y.Z` tags always wait for the gate before building assets.

Do **not** tag while `make release-gate` reports a failure or pending run.

---

## 5. Tag and push

```bash
git tag -s "vX.Y.Z" -m "vX.Y.Z"
git push origin "vX.Y.Z"
```

This starts **CD: Deployment & Release Automation**, which:

1. Waits for the Woodpecker main-push status and the latest completed run of every
   workflow in `REQUIRED_WORKFLOWS` (Test Suite, Completions, Go, Package Manifests,
   PowerShell Script Analysis, CodeQL) to succeed on that commit SHA
2. Builds versioned OS/arch bin packs, `-src` archives, standalone Go binaries, checksums, and an SPDX JSON SBOM
3. Creates GitHub build-provenance attestations for real-tag release assets
4. Creates a **draft** GitHub release
5. Opens a packaging PR with real SHA256s
6. Auto-merges the packaging PR and publishes the draft when packaging CI is green

The workflow carries release hashes into the packaging update. A normal release
does not require a second, manual hash pass.

Monitor:

```bash
gh run list --workflow release.yml --limit 5
make release-gate SHA=vX.Y.Z   # after the tag push, every workflow must be green
gh release list --limit 3
gh pr list --search "packaging" --state open
```

---

## 6. After packaging PR merges

- [ ] Draft release is **published** (not still draft)
- [ ] `gh release view vX.Y.Z` shows both archives and `.sha256` sidecars
- [ ] SPDX SBOM and `.sha256` sidecar are attached; `gh attestation verify <asset> --repo bolens/millennium-helpers` succeeds
- [ ] `main` Formula / Scoop / Winget / versioned Arch hashes match the published assets (`make check-version`)
- [ ] Spot-check: piped installer dry-run or `brew audit` / Scoop manifest sanity

---

## 7. If something fails mid-release

| Failure | Action |
| --- | --- |
| Local lint/tests fail | Fix before tagging |
| govulncheck reports a Go standard-library advisory | Land a [Go toolchain bump](#go-toolchain-bumps) on `main` first |
| Pre-push hook fails before running checks | Repair local tooling ([CONTRIBUTING.md § Local tooling problems](../CONTRIBUTING.md#local-tooling-problems)); do not skip hooks for release commits |
| CI red on `main` after bump | Fix forward on `main`; do not tag yet |
| Tag already pushed, CI red | Fix on `main` and publish a new patch release. Do not move a published tag. |
| Draft exists, packaging PR CI fails | Fix packaging on the PR branch; merge manually; publish draft with `gh release edit vX.Y.Z --draft=false` |
| `PACKAGING_PAT` missing | Draft assets may still upload; finish packaging PR + publish manually |

Never force-push `main`. Prefer a new patch tag (`vX.Y.Z+1`) if the draft was already published with bad assets.

---

## Go toolchain bumps

The Go patch version is pinned in eight places that must move together, or CI,
Woodpecker, Nix, and local scans disagree:

| File | Field |
| --- | --- |
| `go/go.mod` | `toolchain go1.X.Y` |
| `.github/workflows/go.yml` | `GO_VERSION` (and its comment) |
| `.github/workflows/release.yml` | `go-version` |
| `.github/workflows/package-manifests.yml` | `go-version` |
| `.github/workflows/package-install-windows.yml` | `go-version` |
| `.woodpecker.yml` | `golang:1.X.Y-trixie@sha256:<digest>` |
| `nix/go.nix` | `version`, `src` URL, and `hash` |
| `scripts/ci/check-govulncheck.sh` | `GOTOOLCHAIN` default (and its comment) |

Get the pinned values from upstream rather than copying them from an advisory:

```bash
# Confirm the new toolchain clears the scan before editing anything
GOTOOLCHAIN=go1.X.Y bash scripts/ci/check-govulncheck.sh
# Woodpecker image digest
docker buildx imagetools inspect docker.io/library/golang:1.X.Y-trixie | grep -m1 Digest
# Nix source hash (SRI form)
nix --extra-experimental-features nix-command store prefetch-file https://go.dev/dl/go1.X.Y.src.tar.gz
```

Then search for the old version, for example
`grep -rnF '1.X.OLD' --exclude-dir=.git .`, to catch prose references. Leave
`CHANGELOG.md` history and `specs/` records as they are. Add a `### Security`
changelog entry naming the advisories, and run `make lint test-go` before opening
the PR.

---

## Quick copy-paste (happy path)

```bash
# Tools: see CONTRIBUTING.md#development-requirements (pwsh, Docker, shellcheck, …)
make setup
make check-all
make test-windows
# make test-all-distros   # optional cross-distro Docker

# Pre-tag packaging bump (see CONTRIBUTING.md#versioning):
make bump-version VERSION=X.Y.Z
# edit CHANGELOG.md under ## [X.Y.Z] - YYYY-MM-DD

make check-version
make lint
make test

git add -A && git commit -m "release: vX.Y.Z …"
git push -u origin HEAD
gh pr create --base main --fill
gh pr merge --auto --squash --delete-branch
gh event listen --resource "$(gh pr view --json url --jq .url)" \
  --event com.github.pull_request.state.changed.v1 --timeout 2h
git switch main && git pull --ff-only origin main
make release-gate   # repeat until it reports green (exit 0)

git tag -s vX.Y.Z -m vX.Y.Z && git push origin vX.Y.Z
gh run list --workflow release.yml --limit 3
```

## Related

- **Docs index:** [README.md](README.md)
- **Project:** [README.md](../README.md) · [CONTRIBUTING.md](../CONTRIBUTING.md) · [SECURITY.md](../SECURITY.md) · [CHANGELOG.md](../CHANGELOG.md)
- **Guides:** [licensing.md](licensing.md) · [mcp.md](mcp.md) · [security_troubleshooting.md](security_troubleshooting.md)
