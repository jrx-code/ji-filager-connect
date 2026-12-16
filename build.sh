#!/usr/bin/env bash
# Builds either the Marketplace UI bundle or local release archives.
# Requires a Prusa Connect checkout in .core.
set -euo pipefail
cd "$(dirname "$0")"
export CI=true

if [[ ${1:-} != ui ]]; then
    go vet .
    go test .
fi

(cd .core/packages/typescript && pnpm install --frozen-lockfile && pnpm run build)
(cd .core/packages/svelte && pnpm install --frozen-lockfile && pnpm run build)
(cd client && pnpm install --frozen-lockfile && pnpm run build)
(cd ui && pnpm install --frozen-lockfile && pnpm run lint &&
    node --experimental-strip-types --test test/*.test.mts && pnpm run build)

if [[ ${1:-} == ui ]]; then
    exit 0
fi

version=$(awk '/^version:/{print $2}' module.yaml)
platforms=$(awk '/^platforms:/{platforms=1; next} platforms && /^  - /{print $2; next} platforms{exit}' module.yaml)
files=(module.yaml ui)
for platform in $platforms; do
    binary="ji-filager_${platform}"
    CGO_ENABLED=0 GOOS="${platform%_*}" GOARCH="${platform#*_}" \
        go build -trimpath -ldflags='-s -w' -o "ui/dist/$binary" .
    files+=("$binary")
done
chmod -R u=rwX,go=rX ui/dist
(cd ui/dist && find "${files[@]}" -type f -print0 | LC_ALL=C sort -z | xargs -0 sha256sum >checksums.txt)
mkdir -p release
archive="release/ji-filager-$version.tar.gz"
tar czf "$archive" --owner=0 --group=0 -C ui/dist checksums.txt "${files[@]}"
tar tzf "$archive" >release/contents.txt
grep -qx 'ui/index.js' release/contents.txt
sha256sum "$archive"

cp marketplace/cover.jpg release/cover.jpg
