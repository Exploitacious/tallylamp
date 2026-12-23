#!/usr/bin/env bash
# Delete old versions of the container package. Dry run unless DRY_RUN=false.
#
# A tagged multi-platform image points at untagged manifests (one per platform,
# plus attestations). Deleting those breaks the tag, so every manifest a tagged
# version references is kept. Any failed read stops the run before a delete.
set -euo pipefail

: "${OWNER:?}" "${PACKAGE:?}"
DRY_RUN=${DRY_RUN:-true}
OLDER_THAN_DAYS=${OLDER_THAN_DAYS:-14}
KEEP_TAGGED=${KEEP_TAGGED:-0}
owner=${OWNER,,}
package=${PACKAGE,,}
[[ $OLDER_THAN_DAYS =~ ^[0-9]+$ && $KEEP_TAGGED =~ ^[0-9]+$ ]] || {
	echo "older_than_days and keep_tagged must be whole numbers" >&2
	exit 2
}

kind=$(gh api "users/$owner" --jq .type)
scope=users
[[ $kind == Organization ]] && scope=orgs
versions_path="$scope/$owner/packages/container/$package/versions"

versions=$(gh api --paginate "$versions_path?per_page=100" --jq '.[]' | jq -s '.')
total=$(jq length <<<"$versions")
if ((total == 0)); then
	echo "No versions listed. Nothing to do."
	exit 0
fi

# Tagged versions beyond the newest KEEP_TAGGED, never the one tagged latest.
drop_tagged='[]'
if ((KEEP_TAGGED > 0)); then
	drop_tagged=$(jq --argjson keep "$KEEP_TAGGED" '
		[.[] | select(.metadata.container.tags | length > 0)]
		| sort_by(.created_at) | reverse | .[$keep:]
		| map(select(.metadata.container.tags | index("latest") | not) | .id)' <<<"$versions")
fi

# Digests that tagged versions we keep refer to.
protected='[]'
while IFS= read -r digest; do
	manifest=$(docker buildx imagetools inspect --raw "ghcr.io/$owner/$package@$digest")
	children=$(jq '[.manifests[]?.digest]' <<<"$manifest")
	protected=$(jq -n --argjson a "$protected" --argjson b "$children" '$a + $b')
done < <(jq -r --argjson drop "$drop_tagged" '
	.[] | select(.metadata.container.tags | length > 0)
	| select(.id as $id | $drop | index($id) | not) | .name' <<<"$versions")

cutoff=$(date -u -d "-$OLDER_THAN_DAYS days" +%Y-%m-%dT%H:%M:%SZ)
doomed=$(jq -c --argjson keep "$protected" --argjson drop "$drop_tagged" --arg cutoff "$cutoff" '
	.[]
	| select(
		(.id as $id | $drop | index($id))
		or ((.metadata.container.tags | length == 0)
			and .updated_at < $cutoff
			and (.name as $d | $keep | index($d) | not)))
	| {id, name, updated: .updated_at, tags: .metadata.container.tags}' <<<"$versions")

count=$(grep -c . <<<"$doomed" || true)
echo "$total versions, $(jq length <<<"$protected") referenced manifests kept, $count to delete."
[[ -z $doomed ]] && exit 0
jq -r '"  \(.id)  \(.updated)  \(.name[0:19])  \(.tags | join(","))"' <<<"$doomed"

if [[ $DRY_RUN != false ]]; then
	echo "Dry run: nothing was deleted."
	exit 0
fi
while IFS= read -r id; do
	gh api --method DELETE "$versions_path/$id"
	echo "deleted $id"
done < <(jq -r .id <<<"$doomed")
