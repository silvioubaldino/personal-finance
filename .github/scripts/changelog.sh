#!/usr/bin/env bash
# Helpers de release sobre o CHANGELOG.md (fonte da verdade da versão).
#
#   changelog.sh current                   -> versão do primeiro "## Release - vX.Y.Z" (ex.: 1.24.0)
#   changelog.sh unreleased-count          -> nº de linhas "- " sob "## Unreleased"
#   changelog.sh next <auto|patch|minor|major> [x.y.z]
#                                          -> próxima versão (x.y.z explícito vence o bump)
#   changelog.sh notes <x.y.z>            -> linhas da seção "## Release - vX.Y.Z"
#   changelog.sh close <x.y.z> <dd-MM-yyyy> -> move o Unreleased para "## Release - vX.Y.Z - data"
#
# Bump "auto": só linhas "Fixed ..." -> patch; qualquer outra coisa -> minor. Major só explícito.
set -euo pipefail

FILE="${CHANGELOG_FILE:-CHANGELOG.md}"
SEMVER='^[0-9]+\.[0-9]+\.[0-9]+$'

die() { echo "error: $*" >&2; exit 1; }

current() {
  local v
  v=$(grep -m1 -oE '^## Release - v[0-9]+\.[0-9]+\.[0-9]+' "$FILE" | sed 's/^## Release - v//') || true
  [[ -n "$v" ]] || die "nenhum '## Release - vX.Y.Z' em $FILE"
  echo "$v"
}

unreleased_lines() {
  awk '/^## Unreleased/{u=1; next} /^## /{u=0} u && /^- /' "$FILE"
}

next() {
  local bump="${1:-auto}" explicit="${2:-}"
  if [[ -n "$explicit" ]]; then
    explicit="${explicit#v}"
    [[ "$explicit" =~ $SEMVER ]] || die "versão inválida: $explicit"
    local cur; cur=$(current)
    [[ "$explicit" != "$cur" && $(printf '%s\n%s\n' "$cur" "$explicit" | sort -V | tail -1) == "$explicit" ]] \
      || die "versão $explicit não é maior que a atual ($cur)"
    echo "$explicit"; return
  fi
  local cur major minor patch
  cur=$(current)
  IFS=. read -r major minor patch <<<"$cur"
  if [[ "$bump" == auto ]]; then
    if unreleased_lines | grep -qvE '^- Fixed '; then bump=minor; else bump=patch; fi
  fi
  case "$bump" in
    patch) echo "$major.$minor.$((patch + 1))" ;;
    minor) echo "$major.$((minor + 1)).0" ;;
    major) echo "$((major + 1)).0.0" ;;
    *) die "bump inválido: $bump" ;;
  esac
}

close() {
  local version="${1#v}" date="$2"
  [[ "$version" =~ $SEMVER ]] || die "versão inválida: $version"
  [[ $(unreleased_lines | wc -l) -gt 0 ]] || die "## Unreleased está vazio — nada a lançar"
  grep -qE "^## Release - v${version//./\\.} " "$FILE" && die "v$version já existe no $FILE"
  awk -v v="$version" -v d="$date" '
    !done && /^## Unreleased/ { print; print ""; print "## Release - v" v " - " d; done=1; next }
    { print }
  ' "$FILE" >"$FILE.tmp" && mv "$FILE.tmp" "$FILE"
}

cmd="${1:-}"; shift || true
case "$cmd" in
  current) current ;;
  unreleased-count) unreleased_lines | wc -l | tr -d ' ' ;;
  next) next "$@" ;;
  close) close "$@" ;;
  notes) awk -v h="## Release - v${1#v} " 'index($0,h)==1{r=1; next} /^## /{r=0} r && NF' "$FILE" ;;
  *) die "uso: $0 {current|unreleased-count|next|close|notes}" ;;
esac
