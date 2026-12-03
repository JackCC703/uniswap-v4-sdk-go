#!/bin/sh
# Regenerates testdata/position_calldata.json from the reference TypeScript SDK.
#
# Like gencalldata.sh, this installs the pinned SDKs into a scratch directory so
# the repo keeps no node_modules, and the fixture is reviewable output rather
# than something CI generates.
set -euo pipefail

here=$(cd "$(dirname "$0")" && pwd)
repo=$(dirname "$here")
work=$(mktemp -d)
trap 'rm -rf "$work"' EXIT

cd "$work"
npm init -y >/dev/null
npm install --silent \
  @uniswap/v4-sdk@2.4.7 \
  @uniswap/sdk-core@7.22.0

cp "$here/genpositions.js" ./genpositions.js
mkdir -p testdata
node genpositions.js
cp testdata/position_calldata.json "$repo/testdata/"

echo "wrote $repo/testdata/position_calldata.json"
