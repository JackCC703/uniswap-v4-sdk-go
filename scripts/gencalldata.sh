#!/bin/sh
# Regenerates testdata/swap_calldata.json from the reference TypeScript SDKs.
#
# Versions are pinned to the ones the fixture was produced with: the vector is
# the ground truth for the whole request path, so a silent upstream change
# should show up as a reviewed diff rather than as floating "latest".
#
# The SDKs are installed into a scratch directory, so the repo keeps no
# node_modules and CI needs no npm.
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
  ethers@5.7.2

cp "$here/gencalldata.js" ./gencalldata.js
mkdir -p testdata
node gencalldata.js
cp testdata/swap_calldata.json testdata/route_calldata.json \
  testdata/exact_out_calldata.json testdata/exact_out_route3.json \
  testdata/exact_in_route3.json testdata/hooked_pool_hookdata.json "$repo/testdata/"

echo "wrote $repo/testdata/swap_calldata.json"
echo "wrote $repo/testdata/route_calldata.json"
echo "wrote $repo/testdata/exact_out_calldata.json"
echo "wrote $repo/testdata/exact_out_route3.json"
echo "wrote $repo/testdata/exact_in_route3.json"
echo "wrote $repo/testdata/hooked_pool_hookdata.json"
