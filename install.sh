#!/bin/sh
# Installe codable (macOS, Linux). Réglages facultatifs :
#   CODABLE_VERSION=1.0.0          version précise (par défaut, la dernière)
#   CODABLE_INSTALL_DIR=<dossier>  par défaut ~/.local/bin
#   CODABLE_DOWNLOAD_URL=<adresse> dossier des fichiers (tests)
set -eu

REPO="__REPO__" # rempli à la publication (scripts/build.sh)

fail() { echo "Erreur : $1" >&2; exit 1; }

main() {
  if [ -n "${CODABLE_DOWNLOAD_URL:-}" ]; then
    base="$CODABLE_DOWNLOAD_URL"
  else
    case "$REPO" in */*) ;; *) fail "ce script se télécharge depuis une Release GitHub" ;; esac
    if [ -n "${CODABLE_VERSION:-}" ]; then
      base="https://github.com/$REPO/releases/download/v${CODABLE_VERSION#v}"
    else
      base="https://github.com/$REPO/releases/latest/download"
    fi
  fi

  case "$(uname -s)" in
    Darwin) os=darwin ;;
    Linux) os=linux ;;
    *) fail "système non pris en charge : $(uname -s)" ;;
  esac
  case "$(uname -m)" in
    x86_64 | amd64) arch=amd64 ;;
    arm64 | aarch64) arch=arm64 ;;
    *) fail "processeur non pris en charge : $(uname -m)" ;;
  esac
  file="codable_${os}_${arch}"
  dir="${CODABLE_INSTALL_DIR:-$HOME/.local/bin}"

  if command -v curl >/dev/null 2>&1; then
    get() { curl -fsSL "$1" -o "$2"; }
  elif command -v wget >/dev/null 2>&1; then
    get() { wget -qO "$2" "$1"; }
  else
    fail "curl ou wget est nécessaire"
  fi

  tmp="$(mktemp -d)"
  trap 'rm -rf "$tmp"' EXIT
  echo "Téléchargement de ${file}…"
  get "$base/$file" "$tmp/codable" || fail "téléchargement impossible : $base/$file"
  get "$base/checksums.txt" "$tmp/checksums.txt" || fail "téléchargement impossible : $base/checksums.txt"

  want="$(awk -v f="$file" '$2 == f || $2 == "*" f { print $1 }' "$tmp/checksums.txt")"
  if command -v sha256sum >/dev/null 2>&1; then
    got="$(sha256sum "$tmp/codable" | awk '{ print $1 }')"
  elif command -v shasum >/dev/null 2>&1; then
    got="$(shasum -a 256 "$tmp/codable" | awk '{ print $1 }')"
  else
    fail "sha256sum ou shasum est nécessaire pour vérifier le fichier"
  fi
  if [ -z "$want" ] || [ "$want" != "$got" ]; then fail "empreinte incorrecte, rien n'est installé"; fi

  mkdir -p "$dir"
  chmod 755 "$tmp/codable"
  # Copie à côté puis renommage : remplace sans risque une version en cours d'usage.
  cp "$tmp/codable" "$dir/.codable.new"
  mv -f "$dir/.codable.new" "$dir/codable"
  echo "Installé : $dir/codable ($("$dir/codable" version))"

  case ":$PATH:" in
    *":$dir:"*) echo "Pour commencer : codable login" ;;
    *)
      echo "Ajoutez ce dossier à votre PATH (~/.zshrc ou ~/.bashrc), puis rouvrez le terminal :"
      echo "  export PATH=\"$dir:\$PATH\""
      echo "Pour commencer : codable login"
      ;;
  esac
}

# Appelé à la fin : un téléchargement coupé du script n'exécute rien.
main
