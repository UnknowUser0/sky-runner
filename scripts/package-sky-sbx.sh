#!/usr/bin/env bash
# Membuat paket sky-sbx dari binary di <dist>: .deb dan repo apt (diunggah ke rilis GitHub yang sama),
# formula Homebrew, dan manifest winget. Dipakai pipeline rilis.
#   scripts/package-sky-sbx.sh <versi> <dist> <out>
# Repo apt hanya dibuat bila kunci GPG untuk APT_KEY_ID ada; apt menolak repo tanpa tanda tangan.
set -euo pipefail

v=$1 dist=$2 out=$3
base=https://github.com/UnknowUser0/sky-runner/releases/download/v$v
desc="SSH dan penerusan port ke sandbox sky-runner"
[[ $v =~ ^[0-9]+\.[0-9]+\.[0-9]+$ ]] || { echo "versi tidak valid: $v" >&2; exit 1; }
sum() { sha256sum "$dist/$1" | cut -d' ' -f1; }

for a in amd64 arm64; do
  d=$(mktemp -d)
  install -D -m 0755 "$dist/sky-sbx-linux-$a" "$d/usr/bin/sky-sbx"
  mkdir "$d/DEBIAN"
  cat > "$d/DEBIAN/control" <<EOF
Package: sky-sbx
Version: $v
Architecture: $a
Maintainer: sky-runner <noreply@github.com>
Depends: openssh-client
Section: net
Priority: optional
Homepage: https://github.com/UnknowUser0/sky-runner
Description: $desc
EOF
  dpkg-deb --build --root-owner-group -Zxz "$d" "$dist/sky-sbx_${v}_$a.deb" >/dev/null
  rm -rf "$d"
done

if [[ -n ${APT_KEY_ID:-} ]]; then
  (
    cd "$dist"
    r=$(mktemp -d)
    apt-ftparchive packages . > "$r/Packages"
    (cd "$r" && apt-ftparchive -o APT::FTPArchive::Release::Origin=sky-runner -o APT::FTPArchive::Release::Label=sky-sbx \
      -o APT::FTPArchive::Release::Architectures="amd64 arm64" release . > "$r.release")
    mv "$r/Packages" .
    gpg --batch --yes --local-user "$APT_KEY_ID" --clearsign -o InRelease "$r.release"
    gpg --batch --yes --armor --export "$APT_KEY_ID" > sky-sbx.asc
    rm -rf "$r" "$r.release"
  )
fi

mkdir -p "$out/Formula" "$out/winget"
formula_os() { # <os brew> <os go>
  cat <<EOF
  on_$1 do
    on_arm do
      url "$base/sky-sbx-$2-arm64"
      sha256 "$(sum "sky-sbx-$2-arm64")"
    end
    on_intel do
      url "$base/sky-sbx-$2-amd64"
      sha256 "$(sum "sky-sbx-$2-amd64")"
    end
  end
EOF
}
cat > "$out/Formula/sky-sbx.rb" <<EOF
class SkySbx < Formula
  desc "SSH and port forwarding to sky-runner sandboxes"
  homepage "https://github.com/UnknowUser0/sky-runner"
  version "$v"
  license "Apache-2.0"

$(formula_os macos darwin)
$(formula_os linux linux)

  def install
    bin.install Dir["sky-sbx-*"].first => "sky-sbx"
  end

  test do
    assert_match version.to_s, shell_output("#{bin}/sky-sbx version")
  end
end
EOF

id=UnknowUser0.sky-sbx m=1.10.0
cat > "$out/winget/$id.yaml" <<EOF
PackageIdentifier: $id
PackageVersion: $v
DefaultLocale: id-ID
ManifestType: version
ManifestVersion: $m
EOF
cat > "$out/winget/$id.locale.id-ID.yaml" <<EOF
PackageIdentifier: $id
PackageVersion: $v
PackageLocale: id-ID
Publisher: UnknowUser0
PackageName: sky-sbx
PackageUrl: https://github.com/UnknowUser0/sky-runner
License: Apache-2.0
ShortDescription: $desc
ManifestType: defaultLocale
ManifestVersion: $m
EOF
cat > "$out/winget/$id.installer.yaml" <<EOF
PackageIdentifier: $id
PackageVersion: $v
InstallerType: portable
Commands:
- sky-sbx
Installers:
- Architecture: x64
  InstallerUrl: $base/sky-sbx-windows-amd64.exe
  InstallerSha256: $(sum sky-sbx-windows-amd64.exe | tr a-f A-F)
- Architecture: arm64
  InstallerUrl: $base/sky-sbx-windows-arm64.exe
  InstallerSha256: $(sum sky-sbx-windows-arm64.exe | tr a-f A-F)
ManifestType: installer
ManifestVersion: $m
EOF
