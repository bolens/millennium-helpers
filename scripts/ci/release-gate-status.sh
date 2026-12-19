#!/usr/bin/env bash
# Report whether a commit passes the release CD pre-build gate, without waiting.
# The required workflow list is read from .github/workflows/release.yml so this
# check cannot drift from the gate the tag push will run.
#
# Usage: scripts/ci/release-gate-status.sh [SHA]   (default: HEAD)
# Exit:  0 all green, 1 something failed, 2 something still pending or missing.
set -euo pipefail

ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/../.." && pwd)"
cd "$ROOT"

SHA="$(git rev-parse "${1:-HEAD}^{commit}")"
REPO="${GH_REPO:-bolens/millennium-helpers}"
RELEASE_WORKFLOW=".github/workflows/release.yml"

mapfile -t workflows < <(
  sed -n '/REQUIRED_WORKFLOWS=(/,/)/p' "$RELEASE_WORKFLOW" | grep -oE '[A-Za-z0-9_.-]+\.ya?ml'
)
if ((${#workflows[@]} == 0)); then
  echo "error: could not read REQUIRED_WORKFLOWS from $RELEASE_WORKFLOW" >&2
  exit 1
fi

failed=0
pending=0
report() { printf '  %-28s %s\n' "$1" "$2"; }

# push_path_filtered reports whether a workflow's on.push trigger has a paths
# filter. Such workflows skip main pushes that miss their paths but always run
# on v* tag pushes (GitHub ignores path filters for tags).
push_path_filtered() {
  awk '/^on:/{on=1;next} on&&/^[^ #]/{exit} on&&/^  push:/{p=1;next}
       p&&/^  [a-z_]+:/{exit} p&&/^    paths:/{found=1;exit} END{exit !found}' \
    ".github/workflows/$1"
}

# Before the tag exists, a path-filtered workflow with no run on this commit is
# expected: the tag push starts it and the CD gate waits for it. Once a v* tag
# points here, every workflow must have run.
tagged=false
if grep -q '^v' <<<"$(git tag --points-at "$SHA")"; then
  tagged=true
fi

echo "Release gate for $SHA ($REPO), tagged=$tagged:"

woodpecker="$(gh api "repos/$REPO/commits/$SHA/status" \
  --jq '[.statuses[] | select(.context == "ci/woodpecker/push/woodpecker")][0].state // "missing"')"
report "woodpecker (main push)" "$woodpecker"
case "$woodpecker" in
  success) ;;
  failure | error) failed=1 ;;
  *) pending=1 ;;
esac

for wf in "${workflows[@]}"; do
  latest="$(gh run list --repo "$REPO" --workflow "$wf" --commit "$SHA" --limit 20 \
    --json status,conclusion,createdAt \
    --jq 'sort_by(.createdAt) | last | if . == null then "missing" elif .status == "completed" then .conclusion else .status end')"
  if [[ "$latest" == missing && "$tagged" == false ]] && push_path_filtered "$wf"; then
    report "$wf" "not run (path filter; runs on tag push)"
    continue
  fi
  report "$wf" "$latest"
  case "$latest" in
    success) ;;
    missing | queued | in_progress | pending | waiting | requested) pending=1 ;;
    *) failed=1 ;;
  esac
done

if ((failed)); then
  echo "Gate: FAILED. Do not tag; inspect with: gh run view <run-id> --log-failed"
  exit 1
fi
if ((pending)); then
  echo "Gate: PENDING. Re-run this check once the runs above finish."
  exit 2
fi
if [[ "$tagged" == true ]]; then
  echo "Gate: GREEN. The release workflow's CI gate is satisfied for $SHA."
else
  echo "Gate: GREEN. Safe to tag $SHA; the tag push runs any workflow marked 'runs on tag push'."
fi
