#!/bin/sh
# Regenerates testdata/vectors.json from the published TypeScript SDKs.
#
# The SDKs are installed into a scratch directory rather than the repo, so the
# committed fixtures are the only copy and CI never needs npm. Run this after a
# dependency bump and review the diff: the Go tests are only as good as these
# vectors being reference output.
set -euo pipefail

here=$(cd "$(dirname "$0")" && pwd)
repo=$(dirname "$here")
work=$(mktemp -d)
trap 'rm -rf "$work"' EXIT

cd "$work"
npm init -y >/dev/null
npm install --silent \
  @uniswap/v4-sdk@2.4.7 \
  @uniswap/universal-router-sdk@5.17.0 \
  @uniswap/sdk-core@7.22.0 \
  @uniswap/v3-sdk@3.31.11 \
  ethers@5.7.2 jsbi@3.2.5

# genvectors.js writes to <cwd>/testdata; run it from the scratch dir and copy.
cp "$here/genvectors.js" ./genvectors.js
node genvectors.js
mkdir -p "$repo/testdata"
cp testdata/vectors.json "$repo/testdata/vectors.json"

echo "wrote $repo/testdata/vectors.json"
