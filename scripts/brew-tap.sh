#!/usr/bin/env bash
# Обновляет формулу kuberfix в vasyakrg/homebrew-tap после релиза.
#
#   scripts/brew-tap.sh X.Y.Z [--tap-dir DIR] [--dry-run]
#
# Нужен gh. Без --tap-dir тап клонируется во временный каталог.
set -euo pipefail

REPO="${KUBERFIX_REPO:-vasyakrg/kuberfix}"
TAP_REPO="${KUBERFIX_TAP_REPO:-vasyakrg/homebrew-tap}"
TAP_BRANCH="${KUBERFIX_TAP_BRANCH:-main}"

VERSION=""
TAP_DIR=""
DRY_RUN=0
while [ $# -gt 0 ]; do
  case "$1" in
    --tap-dir) shift; [ $# -gt 0 ] || { echo "--tap-dir требует путь" >&2; exit 2; }; TAP_DIR="$1" ;;
    --tap-dir=*) TAP_DIR="${1#*=}" ;;
    --dry-run) DRY_RUN=1 ;;
    -h|--help) sed -n '2,8p' "$0" >&2; exit 0 ;;
    -*) echo "неизвестный флаг: $1" >&2; exit 2 ;;
    *) [ -n "$VERSION" ] && { echo "лишний аргумент: $1" >&2; exit 2; }; VERSION="$1" ;;
  esac
  shift
done
[[ "$VERSION" =~ ^[0-9]+\.[0-9]+\.[0-9]+$ ]] || { echo "некорректная версия: $VERSION" >&2; exit 2; }
command -v gh >/dev/null || { echo "нужен gh CLI" >&2; exit 1; }

TMP="$(mktemp -d)"
trap 'rm -rf "$TMP"' EXIT

echo "релиз: $REPO v$VERSION"
gh release download "v$VERSION" -R "$REPO" -p checksums.txt -D "$TMP" --clobber
sum() {
  local file="$1" value
  value="$(awk -v f="$file" '$2 == f { print $1 }' "$TMP/checksums.txt")"
  [ -n "$value" ] || { echo "в checksums.txt нет $file" >&2; exit 1; }
  printf '%s' "$value"
}
mac_arm="$(sum "kuberfix_${VERSION}_darwin_arm64.tar.gz")"
mac_intel="$(sum "kuberfix_${VERSION}_darwin_amd64.tar.gz")"
linux_arm="$(sum "kuberfix_${VERSION}_linux_arm64.tar.gz")"
linux_intel="$(sum "kuberfix_${VERSION}_linux_amd64.tar.gz")"
url_base="https://github.com/$REPO/releases/download/v$VERSION"

cat > "$TMP/kuberfix.rb" <<RUBY
class Kuberfix < Formula
  desc "Local browser UI for troubleshooting Kubernetes"
  homepage "https://github.com/$REPO"

  on_macos do
    on_arm do
      url "$url_base/kuberfix_${VERSION}_darwin_arm64.tar.gz"
      sha256 "$mac_arm"
    end
    on_intel do
      url "$url_base/kuberfix_${VERSION}_darwin_amd64.tar.gz"
      sha256 "$mac_intel"
    end
  end

  on_linux do
    on_arm do
      url "$url_base/kuberfix_${VERSION}_linux_arm64.tar.gz"
      sha256 "$linux_arm"
    end
    on_intel do
      url "$url_base/kuberfix_${VERSION}_linux_amd64.tar.gz"
      sha256 "$linux_intel"
    end
  end

  def install
    bin.install "kuberfix"
  end

  test do
    assert_match version.to_s, shell_output("#{bin}/kuberfix --version")
  end
end
RUBY

if [ "$DRY_RUN" = "1" ]; then
  cat "$TMP/kuberfix.rb"
  exit 0
fi

if [ -z "$TAP_DIR" ]; then
  TAP_DIR="$TMP/tap"
  gh repo clone "$TAP_REPO" "$TAP_DIR" -- --depth 1 --branch "$TAP_BRANCH" >/dev/null
fi
mkdir -p "$TAP_DIR/Formula"
cp "$TMP/kuberfix.rb" "$TAP_DIR/Formula/kuberfix.rb"

if [ -n "$(git -C "$TAP_DIR" status --porcelain -- Formula/kuberfix.rb)" ]; then
  git -C "$TAP_DIR" add Formula/kuberfix.rb
  git -C "$TAP_DIR" -c user.name="kuberfix release" -c user.email="kuberfix@users.noreply.github.com" \
    commit -q -m "kuberfix $VERSION"
  git -C "$TAP_DIR" push -q origin "$TAP_BRANCH"
  echo "тап обновлён: https://github.com/$TAP_REPO/blob/$TAP_BRANCH/Formula/kuberfix.rb"
else
  echo "формула уже описывает $VERSION — изменений нет"
fi
