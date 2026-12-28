#!/usr/bin/env bash
# Laat wijzigingen op main alleen toe via een pull request met geslaagde controles.
# Op een privé-repository vraagt dit GitHub Pro; op een openbare repository is het gratis.
# Nodig: gh, aangemeld als eigenaar van de repository. Opnieuw draaien werkt de regel bij.
set -euo pipefail
repo=${1:-$(gh repo view --json nameWithOwner --jq .nameWithOwner)}
regel=$(cat <<'J'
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
      "required_status_checks": [{"context": "geslaagd"}]}}
  ]
}
J
)
id=$(gh api "repos/$repo/rulesets" --jq '.[] | select(.name == "main") | .id')
if [[ -n $id ]]; then
    gh api -X PUT "repos/$repo/rulesets/$id" --input - <<<"$regel" --jq '"bijgewerkt: " + ._links.html.href'
else
    gh api -X POST "repos/$repo/rulesets" --input - <<<"$regel" --jq '"aangemaakt: " + ._links.html.href'
fi
