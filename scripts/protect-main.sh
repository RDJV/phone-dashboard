#!/usr/bin/env bash
# Allows changes to main only through a pull request with passed checks.
# On a private repository this needs GitHub Pro; on a public repository it is free.
# Needs gh, signed in as the owner of the repository. Running it again updates the rule.
set -euo pipefail
repo=${1:-$(gh repo view --json nameWithOwner --jq .nameWithOwner)}
rule=$(cat <<'J'
{
  "name": "main",
  "target": "branch",
  "enforcement": "active",
  "conditions": {"ref_name": {"include": ["~DEFAULT_BRANCH"], "exclude": []}},
  "rules": [
    {"type": "deletion"},
    {"type": "non_fast_forward"},
    {"type": "pull_request", "parameters": {
      "required_approving_review_count": 0, "dismiss_stale_reviews_on_push": false,
      "require_code_owner_review": false, "require_last_push_approval": false,
      "required_review_thread_resolution": false}},
    {"type": "required_status_checks", "parameters": {
      "strict_required_status_checks_policy": false,
      "required_status_checks": [{"context": "passed"}]}}
  ]
}
J
)
id=$(gh api "repos/$repo/rulesets" --jq '.[] | select(.name == "main") | .id')
if [[ -n $id ]]; then
    gh api -X PUT "repos/$repo/rulesets/$id" --input - <<<"$rule" --jq '"updated: " + ._links.html.href'
else
    gh api -X POST "repos/$repo/rulesets" --input - <<<"$rule" --jq '"created: " + ._links.html.href'
fi
