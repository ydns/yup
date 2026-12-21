#!/usr/bin/env bash
# Run from the repository root on a clean checkout.
set -euo pipefail
export LC_ALL=C

tag=${1:?expected a tag such as v1.2.3}
number='(0|[1-9][0-9]*)'
identifier="($number|[0-9]*[A-Za-z-][0-9A-Za-z-]*)"
prerelease="(-$identifier(\\.$identifier)*)?"
metadata='(\+[0-9A-Za-z-]+(\.[0-9A-Za-z-]+)*)?'
if ! [[ "$tag" =~ ^v$number\.$number\.$number$prerelease$metadata$ ]]; then
    echo "Expected a SemVer tag such as v1.2.3 or v1.2.3-rc.1" >&2
    exit 1
fi

version=${tag#v}
mkdir release
sh build.sh "$version"
cd dist
for binary in yup-"$version"-*; do
    case "$binary" in
        *.exe) zip -qr "../release/${binary%.exe}.zip" "$binary" LICENSE README.md yup.conf.example examples ;;
        *) tar -czf "../release/$binary.tar.gz" "$binary" LICENSE README.md yup.conf.example examples ;;
    esac
done

cd ../release
sha256sum *.tar.gz *.zip > SHA256SUMS
sha256sum --check SHA256SUMS
for archive in *.zip; do unzip -tq "$archive"; done
for archive in *.tar.gz; do tar -tzf "$archive" >/dev/null; done

# Verify the embedded version from the package matching the build runner.
native="yup-$version-$(go env GOOS)-$(go env GOARCH)"
tmp=$(mktemp -d)
trap 'rm -rf "$tmp"' EXIT
tar -xzf "$native.tar.gz" -C "$tmp"
test "$("$tmp/$native" -version)" = "$version"
