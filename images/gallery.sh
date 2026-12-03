#!/usr/bin/env bash
set -euo pipefail

SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
TARGET="$SCRIPT_DIR"
FORMAT="json"
SORT="name"
DESCENDING=0
PRETTY=0
INTERACTIVE=0
EXCLUDES=()

usage() {
  cat <<'EOF'
Usage: gallery.sh [OPTIONS]

Generates images.json and/or images.js manifests for gallery.html.

Options:
  -p, --path DIR        Folder to scan (default: script directory)
  -f, --format FMT      Manifest format: json | js | both (default: json)
  -s, --sort KEY        Sort order: name | date | size (default: name)
  -d, --descending      Reverse the sort order
  -P, --pretty          Pretty-print JSON with indentation
  -e, --exclude PAT     Wildcard pattern to exclude (repeatable or comma-separated)
  -i, --interactive     Prompt interactively for options
  -h, --help            Show this help message and exit

Examples:
  ./gallery.sh
  ./gallery.sh -f both -s date -d -P
  ./gallery.sh -p /var/www/html/images -e 'thumb_*' -e '*.ico'
EOF
}

while [[ $# -gt 0 ]]; do
  case "$1" in
    -p|--path)       TARGET="${2:?Missing value for $1}"; shift 2 ;;
    -f|--format)     FORMAT="${2:?Missing value for $1}"; shift 2 ;;
    -s|--sort)       SORT="${2:?Missing value for $1}"; shift 2 ;;
    -d|--descending) DESCENDING=1; shift ;;
    -P|--pretty)     PRETTY=1; shift ;;
    -e|--exclude)
      IFS=',' read -ra _pats <<< "${2:?Missing value for $1}"
      for _p in "${_pats[@]}"; do
        _p="${_p#"${_p%%[![:space:]]*}"}"
        _p="${_p%"${_p##*[![:space:]]}"}"
        [[ -n "$_p" ]] && EXCLUDES+=("$_p")
      done
      shift 2
      ;;
    -i|--interactive) INTERACTIVE=1; shift ;;
    -h|--help)        usage; exit 0 ;;
    *) echo "Unknown option: $1" >&2; usage >&2; exit 1 ;;
  esac
done

if [[ $INTERACTIVE -eq 1 ]]; then
  echo "Gallery Manifest Builder"
  read -r -p "Folder path [$TARGET]: " in_path
  [[ -n "${in_path// }" ]] && TARGET="$in_path"

  read -r -p "Format: (1) images.json [HTTP], (2) images.js [file://], (3) both [1]: " in_fmt
  case "${in_fmt,,}" in
    2|js)   FORMAT="js" ;;
    3|both) FORMAT="both" ;;
    *)      FORMAT="json" ;;
  esac

  read -r -p "Sort by: (1) name, (2) date, (3) size [1]: " in_sort
  case "${in_sort,,}" in
    2|date) SORT="date" ;;
    3|size) SORT="size" ;;
    *)      SORT="name" ;;
  esac

  read -r -p "Descending order? (y/N): " in_desc
  [[ "${in_desc,,}" =~ ^(y|yes)$ ]] && DESCENDING=1 || DESCENDING=0

  read -r -p "Pretty-print JSON? (y/N): " in_pretty
  [[ "${in_pretty,,}" =~ ^(y|yes)$ ]] && PRETTY=1 || PRETTY=0

  read -r -p "Exclude patterns (comma-separated, e.g. thumb_*,*.ico) [none]: " in_excl
  if [[ -n "${in_excl// }" ]]; then
    IFS=',' read -ra _pats <<< "$in_excl"
    for _p in "${_pats[@]}"; do
      _p="${_p#"${_p%%[![:space:]]*}"}"
      _p="${_p%"${_p##*[![:space:]]}"}"
      [[ -n "$_p" ]] && EXCLUDES+=("$_p")
    done
  fi
fi

case "$FORMAT" in
  json|js|both) ;;
  *) echo "Invalid format: $FORMAT (expected json, js, or both)" >&2; exit 1 ;;
esac

case "$SORT" in
  name|date|size) ;;
  *) echo "Invalid sort: $SORT (expected name, date, or size)" >&2; exit 1 ;;
esac

if [[ ! -d "$TARGET" ]]; then
  echo "Directory not found: $TARGET" >&2
  exit 1
fi
TARGET="$(cd "$TARGET" && pwd)"

is_image() {
  local lower="${1,,}"
  [[ "$lower" =~ \.(jpe?g|jfif|pjpeg|pjp|png|apng|gif|webp|avif|bmp|svg|ico|tiff?)$ ]]
}

is_excluded() {
  local name="$1" pat
  for pat in "${EXCLUDES[@]+"${EXCLUDES[@]}"}"; do
    # shellcheck disable=SC2053
    [[ "$name" == $pat ]] && return 0
  done
  return 1
}

RECORDS=()
while IFS= read -r -d '' file; do
  name="$(basename "$file")"
  is_image "$name" || continue
  is_excluded "$name" && continue

  case "$SORT" in
    date)
      mtime="$(stat -c '%Y' "$file" 2>/dev/null || stat -f '%m' "$file")"
      RECORDS+=("$(printf '%015d\t%s' "$mtime" "$name")")
      ;;
    size)
      fsize="$(stat -c '%s' "$file" 2>/dev/null || stat -f '%z' "$file")"
      RECORDS+=("$(printf '%015d\t%s' "$fsize" "$name")")
      ;;
    name)
      RECORDS+=("$name")
      ;;
  esac
done < <(find "$TARGET" -maxdepth 1 -type f -print0)

NAMES=()
if [[ ${#RECORDS[@]} -gt 0 ]]; then
  SORT_FLAGS=(-f)
  [[ "$SORT" == "date" || "$SORT" == "size" ]] && SORT_FLAGS=(-n)
  [[ $DESCENDING -eq 1 ]] && SORT_FLAGS+=(-r)

  while IFS= read -r line; do
    if [[ "$SORT" == "name" ]]; then
      NAMES+=("$line")
    else
      NAMES+=("${line#*$'\t'}")
    fi
  done < <(printf '%s\n' "${RECORDS[@]}" | LC_ALL=C sort "${SORT_FLAGS[@]}")
fi

if [[ ${#NAMES[@]} -eq 0 ]]; then
  echo "Warning: No matching image files found in '$TARGET'." >&2
fi

json_escape() {
  local s="$1"
  s="${s//\\/\\\\}"
  s="${s//\"/\\\"}"
  s="${s//$'\t'/\\t}"
  s="${s//$'\r'/\\r}"
  s="${s//$'\n'/\\n}"
  printf '%s' "$s"
}

build_json() {
  if [[ ${#NAMES[@]} -eq 0 ]]; then
    printf '[]'
    return
  fi
  local i esc
  if [[ $PRETTY -eq 1 ]]; then
    printf '[\n'
    for i in "${!NAMES[@]}"; do
      esc="$(json_escape "${NAMES[$i]}")"
      if [[ $i -lt $((${#NAMES[@]} - 1)) ]]; then
        printf '  "%s",\n' "$esc"
      else
        printf '  "%s"\n' "$esc"
      fi
    done
    printf ']'
  else
    printf '['
    for i in "${!NAMES[@]}"; do
      esc="$(json_escape "${NAMES[$i]}")"
      [[ $i -gt 0 ]] && printf ','
      printf '"%s"' "$esc"
    done
    printf ']'
  fi
}

JSON_OUT="$(build_json)"

if [[ "$FORMAT" == "json" || "$FORMAT" == "both" ]]; then
  printf '%s\n' "$JSON_OUT" > "$TARGET/images.json"
  echo "Wrote ${#NAMES[@]} image(s) to $TARGET/images.json"
fi

if [[ "$FORMAT" == "js" || "$FORMAT" == "both" ]]; then
  printf 'window.GALLERY_IMAGES = %s;\n' "$JSON_OUT" > "$TARGET/images.js"
  echo "Wrote ${#NAMES[@]} image(s) to $TARGET/images.js"
fi
