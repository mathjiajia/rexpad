#!/usr/bin/env bash
set -euo pipefail

source_id=$(basename "$(nix eval --raw .#rexpad-source.src)")
if [[ $(jq -r .source prebuilt.json) == "$source_id" ]]; then
  echo "This source already has a published binary."
  exit 0
fi

tag="build-$GITHUB_SHA"
asset=rexpad-aarch64-darwin.tar.gz
archive="$RUNNER_TEMP/$asset"
url="$GITHUB_SERVER_URL/$GITHUB_REPOSITORY/releases/download/$tag/$asset"

if ! draft=$(gh release view "$tag" --json isDraft --jq .isDraft 2>/dev/null); then
  gh release create "$tag" "$archive" --target "$GITHUB_SHA" \
    --title "rexpad for Apple Silicon (${GITHUB_SHA:0:8})" --notes "Built from $GITHUB_SHA."
elif [[ $draft == true ]]; then
  gh release upload "$tag" "$archive" --clobber
  gh release edit "$tag" --draft=false
else
  # A retry must pin the exact binary that was already published.
  gh release download "$tag" --pattern "$asset" --dir "$RUNNER_TEMP" --clobber
fi

unpacked=$(mktemp -d)
tar -xzf "$archive" -C "$unpacked"
hash=$(nix hash path "$unpacked/rexpad")
jq -n --arg source "$source_id" --arg url "$url" --arg hash "$hash" \
  '{source: $source, url: $url, hash: $hash}' > prebuilt.json

test "$(nix eval --raw .#rexpad.url)" = "$url"
profile="$RUNNER_TEMP/rexpad-profile"
nix profile add --profile "$profile" .
printf '# Rex\n- [~] Test the release\n' | "$profile/bin/rexpad" --list ci set
"$profile/bin/rexpad" --list ci render -o "$RUNNER_TEMP/rexpad.png"

if [[ $(git ls-remote origin refs/heads/main | cut -f1) != "$GITHUB_SHA" ]]; then
  echo "A newer revision is on main and will publish its own binary."
  exit 0
fi

git config user.name 'github-actions[bot]'
git config user.email '41898282+github-actions[bot]@users.noreply.github.com'
git add prebuilt.json
git commit -m "Pin Apple Silicon binary for ${GITHUB_SHA:0:8}"
gh auth setup-git
git push origin HEAD:main
