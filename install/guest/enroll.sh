umask 077
f=$(mktemp /run/dumbstack.XXXXXX)
trap 'rm -f "$f"' EXIT
cat > "$f"
tailscale up --auth-key="file:$f" --hostname="$1" --timeout=60s
