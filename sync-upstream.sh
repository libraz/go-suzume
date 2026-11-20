#!/bin/bash
# Sync the C++ source used for CGO builds.
#
# Usage:
#   ./sync-upstream.sh                    # Fetch the pinned Suzume commit
#   ./sync-upstream.sh --local [path]     # Copy tracked files from a checkout
#   ./sync-upstream.sh --ensure           # Internal: keep an explicit local copy

set -euo pipefail

DEST_NAME="csuzume"
REPO="https://github.com/libraz/suzume.git"
UPSTREAM_REVISION="8515849f97c71fabbb3c1a1a11dcd41ecc635a0e"
ROOT_DIR=$(CDPATH= cd -- "$(dirname -- "$0")" && pwd)
DEST="$ROOT_DIR/$DEST_NAME"

mode="upstream"
local_src=""
case "${1:-}" in
  "") ;;
  --local)
    mode="local"
    local_src="${2:-$ROOT_DIR/../suzume}"
    ;;
  --ensure)
    mode="ensure"
    ;;
  *)
    echo "usage: $0 [--local [path] | --ensure]" >&2
    exit 2
    ;;
esac

if [ "$mode" = "ensure" ] && [ -f "$DEST/.sync-id" ]; then
  current_id=$(cat "$DEST/.sync-id")
  case "$current_id" in
    local)
      echo "Keeping the explicitly selected local Suzume checkout."
      exit 0
      ;;
    "upstream:$UPSTREAM_REVISION")
      echo "Pinned Suzume source is already present."
      exit 0
      ;;
  esac
fi

if [ "$mode" = "local" ]; then
  if [ ! -d "$local_src/src" ]; then
    echo "error: $local_src/src not found" >&2
    exit 1
  fi
  if ! git -C "$local_src" rev-parse --show-toplevel >/dev/null 2>&1; then
    echo "error: $local_src must be a Git checkout so only tracked source files are copied" >&2
    exit 1
  fi

  local_root=$(git -C "$local_src" rev-parse --show-toplevel)
  local_src="$local_root"
  sync_id="local"
else
  sync_id="upstream:$UPSTREAM_REVISION"
fi

tmp_dir=$(mktemp -d "$ROOT_DIR/.${DEST_NAME}.sync.XXXXXX")
cleanup() {
  rm -rf "$tmp_dir"
}
trap cleanup EXIT

stage="$tmp_dir/tree"
mkdir -p "$stage"

copy_tracked_sources() {
  source_root=$1

  git -C "$source_root" ls-files -z -- CMakeLists.txt LICENSE src include data tools | while IFS= read -r -d '' path; do
    source_file="$source_root/$path"
    if [ ! -f "$source_file" ]; then
      continue
    fi
    mkdir -p "$stage/$(dirname "$path")"
    cp "$source_file" "$stage/$path"
  done
}

if [ "$mode" = "local" ]; then
  echo "Syncing tracked source files from $local_src ..."
  copy_tracked_sources "$local_src"
else
  echo "Fetching Suzume $UPSTREAM_REVISION from $REPO ..."
  git init -q "$tmp_dir/repo"
  git -C "$tmp_dir/repo" fetch --quiet --depth 1 "$REPO" "$UPSTREAM_REVISION"
  git -C "$tmp_dir/repo" checkout --quiet --detach FETCH_HEAD
  actual_revision=$(git -C "$tmp_dir/repo" rev-parse HEAD)
  if [ "$actual_revision" != "$UPSTREAM_REVISION" ]; then
    echo "error: fetched $actual_revision, expected $UPSTREAM_REVISION" >&2
    exit 1
  fi
  copy_tracked_sources "$tmp_dir/repo"
fi

if [ ! -f "$stage/CMakeLists.txt" ] || [ ! -d "$stage/src" ] || [ ! -d "$stage/include" ] || [ ! -d "$stage/data" ]; then
  echo "error: synchronized source tree is missing required files" >&2
  exit 1
fi

printf '%s\n' "$sync_id" > "$stage/.sync-id"

# Prepare and validate the replacement before moving the current source tree.
old_tree="$tmp_dir/previous"
if [ -e "$DEST" ]; then
  mv "$DEST" "$old_tree"
fi
if ! mv "$stage" "$DEST"; then
  if [ -e "$old_tree" ]; then
    mv "$old_tree" "$DEST"
  fi
  echo "error: could not install synchronized source tree" >&2
  exit 1
fi

echo "Done. Run 'make lib' to build."
