#!/usr/bin/env bash
# Changelog релиза из Conventional Commits между предыдущим тегом v* и указанным.
#   scripts/changelog.sh v0.2.0 > notes.md
# Без предыдущего тега берётся вся история до указанного.
set -euo pipefail

tag="${1:?usage: scripts/changelog.sh <tag>}"
prev="$(git describe --tags --abbrev=0 --match 'v*' "${tag}^" 2>/dev/null || true)"
range="${prev:+${prev}..}${tag}"
repo_url="${GITHUB_SERVER_URL:-https://github.com}/${GITHUB_REPOSITORY:-arrrrtur/migryonok}"

# Тема и короткий хэш, без merge-коммитов.
log="$(git log --no-merges --format='%s%x09%h' "${range}")"

section() {
  local title="$1" pattern="$2" lines
  lines="$(grep -E "^(${pattern})(\([^)]*\))?!?: " <<<"${log}" || true)"
  [[ -z "${lines}" ]] && return 0

  echo "### ${title}"
  echo
  while IFS=$'\t' read -r subject hash; do
    echo "- ${subject} (${hash})"
  done <<<"${lines}"
  echo
}

breaking="$(grep -E '^[a-z]+(\([^)]*\))?!: ' <<<"${log}" || true)"
if [[ -n "${breaking}" ]]; then
  echo "### ⚠️ Ломающие изменения"
  echo
  while IFS=$'\t' read -r subject hash; do
    echo "- ${subject} (${hash})"
  done <<<"${breaking}"
  echo
fi

section "Новое" "feat"
section "Исправления" "fix"
section "Производительность" "perf"
section "Рефакторинг" "refactor"
section "Документация" "docs"
section "Сборка, CI и обслуживание" "build|ci|chore|style|test"

other="$(grep -vE '^[a-z]+(\([^)]*\))?!?: ' <<<"${log}" || true)"
if [[ -n "${other}" ]]; then
  echo "### Прочее"
  echo
  while IFS=$'\t' read -r subject hash; do
    echo "- ${subject} (${hash})"
  done <<<"${other}"
  echo
fi

if [[ -n "${prev}" ]]; then
  echo "**Все изменения:** ${repo_url}/compare/${prev}...${tag}"
fi
