#!/usr/bin/env bash
# Offline plan tests. Never invoke a package manager or sudo.
set -euo pipefail
cd "$(dirname "$0")/.."
tmp=$(mktemp -d)
trap 'PATH=/usr/bin:/bin rm -rf -- "$tmp"' EXIT
export HOME="$tmp"
for tool in bash uname mktemp chmod rm rmdir; do ln -s "$(command -v "$tool")" "$tmp/$tool"; done
cat > "$tmp/curl" <<'MOCK'
#!/bin/bash
printf '#!/bin/bash\n[[ "$*" == dependencies ]] || exit 1\necho planned\n' > "${!#}"
MOCK
printf '#!/bin/bash\nexit "${BAD_HASH:-0}"\n' > "$tmp/sha256sum"
chmod +x "$tmp/curl" "$tmp/sha256sum"
export PATH="$tmp"
if bash dependencies.sh unknown; then exit 1; fi
if BAD_HASH=1 bash dependencies.sh local; then exit 1; fi
for mode in local lan; do
  [[ $(bash dependencies.sh "$mode") == planned ]]
done
if bash dependencies.sh tailscale 2>/dev/null; then exit 1; fi
/bin/ln -s /bin/true "$tmp/apt-cache"
[[ $(bash dependencies.sh tailscale) == *'apt-get install --no-upgrade --no-remove tailscale' ]]
/bin/ln -s /bin/true "$tmp/pacman"
[[ $(bash dependencies.sh tailscale) == *'pacman -S --needed tailscale' ]]
/bin/ln -s /bin/true "$tmp/tailscale"
[[ $(bash dependencies.sh tailscale) == planned ]]
echo "Dependency checks passed"
