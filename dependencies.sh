#!/usr/bin/env bash
# Run on the Linux VM host as a regular user, never on a dashboard-only client.
set -euo pipefail
die() { echo "$*" >&2; exit 1; }
if [[ $# -lt 1 || $# -gt 2 || ${2:---plan} != --plan && ${2:-} != --apply ]]; then
  die "Usage: bash dependencies.sh local|lan|tailscale [--plan|--apply]"
fi
edition=$1
action=${2:---plan}
case "$edition" in
  local) digest=b022c4b434fb9727eebd63cff060e92809b68a41019ac230d16b8d110d7eb1de ;;
  lan) digest=9bad5174f297c389fa7a40f4e2329a8d5b638c68005779788f38b544485270c3 ;;
  tailscale) digest=aea39d417236f8705b2dd61f8d52d4aed55e9e5571b134e0884251446cb9042e ;;
  *) die "Choose local, lan or tailscale." ;;
esac
[[ $(uname -sm) == "Linux x86_64" ]] || die "Linux x86-64 required."
if [[ $action == --apply ]]; then
  [[ $EUID != 0 && -t 0 ]] || die "Run as a regular user in an interactive terminal."
  command -v sudo >/dev/null || die "Install sudo first."
fi
work=$(mktemp -d "$HOME/.dumbstack-deps.XXXXXXXX")
trap 'rm -f -- "$work/setup"; rmdir -- "$work"' EXIT
url=https://github.com/sarvan-mantripragada/dumbstack/releases/download/v0.5.0
curl --proto '=https' --proto-redir '=https' -fsSL "$url/dumbstack-$edition" -o "$work/setup"
(cd "$work" && echo "$digest  setup" | sha256sum -c -)
chmod 700 "$work/setup"
"$work/setup" dependencies
extra=()
if [[ $edition == tailscale ]] && ! command -v tailscale >/dev/null; then
  if command -v pacman >/dev/null; then
    extra=(pacman -S --needed tailscale)
  elif apt-cache show tailscale >/dev/null 2>&1; then
    extra=(apt-get install --no-upgrade --no-remove tailscale)
  else
    die "Tailscale isn't in the configured repositories. Follow https://tailscale.com/download/linux and rerun this command."
  fi
  echo "Additional package command: ${extra[*]}"
fi
[[ $action == --apply ]] || exit 0
sudo "$work/setup" dependencies --apply
if (( ${#extra[@]} )); then sudo "${extra[@]}"; fi
for tool in incus qemu-system-x86_64 qemu-img mkisofs nft ip dnsmasq; do
  PATH="/usr/sbin:/sbin:$PATH" command -v "$tool" >/dev/null || die "Missing command: $tool"
done
if [[ $edition == tailscale ]]; then
  command -v tailscale >/dev/null || die "Tailscale client missing."
  echo "Check your Tailscale sign-in before server setup."
fi
echo "Host dependencies installed. No Dumbstack setup or VM creation was run."
