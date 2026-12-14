#!/bin/sh
# Publishes a zimmer version: git tag, GitHub release, Homebrew formula.
# Usage: scripts/release.sh 0.2.0
# Safe to run again with the same version when a step failed.
set -eu

repository="anchietajunior/zimmer"
tap_repository="anchietajunior/homebrew-tap"

fail() {
  echo "release: $*" >&2
  exit 1
}

write_formula() {
  archive_url="$1"
  archive_sha256="$2"
  cat <<EOF
class Zimmer < Formula
  desc "Conduct the AI agents on your machine from the terminal"
  homepage "https://github.com/$repository"
  url "$archive_url"
  sha256 "$archive_sha256"
  head "https://github.com/$repository.git", branch: "main"

  depends_on "go" => :build

  def install
    system "go", "build", *std_go_args(ldflags: "-X main.version=#{version}")
  end

  def caveats
    <<~TEXT
      Create ~/.zimmer with example agents and workflows:
        zimmer init
      Then give zimmer access to a git repository:
        zimmer project add <path>
    TEXT
  end

  test do
    assert_match "zimmer #{version}", shell_output("#{bin}/zimmer version")
  end
end
EOF
}

version="${1:-}"
echo "$version" | grep -Eq '^[0-9]+\.[0-9]+\.[0-9]+$' || fail "usage: scripts/release.sh <version>, for example 0.2.0"
tag="v$version"

cd "$(git rev-parse --show-toplevel)"
[ "$(git branch --show-current)" = "main" ] || fail "switch to the main branch first"
[ -z "$(git status --porcelain)" ] || fail "commit or stash your changes first"
git fetch --quiet --tags origin main
[ "$(git rev-parse HEAD)" = "$(git rev-parse origin/main)" ] || fail "main and origin/main differ: push or pull first"

go vet ./...
go test ./...

if git rev-parse --quiet --verify "refs/tags/$tag" >/dev/null; then
  [ "$(git rev-list -n 1 "$tag")" = "$(git rev-parse HEAD)" ] || fail "tag $tag already exists on another commit"
  echo "tag $tag exists on HEAD"
else
  git tag -a "$tag" -m "zimmer $version"
fi
git push --quiet origin "$tag"

if gh release view "$tag" --repo "$repository" >/dev/null 2>&1; then
  echo "release $tag exists"
else
  gh release create "$tag" --repo "$repository" --title "zimmer $version" --generate-notes --verify-tag
fi

archive_url="https://github.com/$repository/archive/refs/tags/$tag.tar.gz"
archive_sha256="$(curl -fsSL "$archive_url" | shasum -a 256 | cut -d ' ' -f 1)"

tap_dir="$(mktemp -d)"
trap 'rm -rf "$tap_dir"' EXIT
gh repo clone "$tap_repository" "$tap_dir" -- --quiet --depth 1
mkdir -p "$tap_dir/Formula"
write_formula "$archive_url" "$archive_sha256" >"$tap_dir/Formula/zimmer.rb"
git -C "$tap_dir" add Formula/zimmer.rb
if git -C "$tap_dir" diff --cached --quiet; then
  echo "formula is already at $version"
else
  git -C "$tap_dir" commit --quiet -m "zimmer $version"
  git -C "$tap_dir" push --quiet
fi

echo "released zimmer $version: https://github.com/$repository/releases/tag/$tag"
echo "install: brew install anchietajunior/tap/zimmer"
echo "upgrade: brew update && brew upgrade zimmer"
