#!/usr/bin/env bash
# finish.sh <issue-number> <branch> <pr-title>
# Pushes branch (if not pushed), opens a PR, merges it (squash), closes the issue.
set -euo pipefail
ISSUE="$1"; BRANCH="$2"; TITLE="$3"
cd /mnt/d/ochi/gomote
TOKEN=$(grep url .git/config | sed 's/.*https:\/\/troke12://' | sed 's/@github.*//')

git push origin "$BRANCH" >/dev/null 2>&1 || echo "note: push skipped or already pushed"

RESP=$(curl -sf -X POST "https://api.github.com/repos/troke12/gomote/pulls" \
  -H "Authorization: Bearer $TOKEN" -H "Accept: application/vnd.github+json" \
  -d "{\"title\":\"$TITLE\",\"head\":\"$BRANCH\",\"base\":\"main\",\"body\":\"$TITLE. Closes #$ISSUE.\"}")
PRNUM=$(echo "$RESP" | python3 -c "import json,sys; print(json.load(sys.stdin)['number'])")
echo "PR #$PRNUM created"

curl -sf -X PUT "https://api.github.com/repos/troke12/gomote/pulls/$PRNUM/merge" \
  -H "Authorization: Bearer $TOKEN" -H "Accept: application/vnd.github+json" \
  -d '{"merge_method":"squash"}' >/dev/null && echo "PR #$PRNUM merged"

sleep 2
curl -sf -X PATCH "https://api.github.com/repos/troke12/gomote/issues/$ISSUE" \
  -H "Authorization: Bearer $TOKEN" -H "Accept: application/vnd.github+json" \
  -d '{"state":"closed"}' -o /dev/null && echo "issue #$ISSUE closed"
