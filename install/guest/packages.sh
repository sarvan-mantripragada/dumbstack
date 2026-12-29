# Keep repository URLs, credentials and arbitrary package output in the guest.
# Only a fixed failure category crosses the VM boundary.
set -eu
log=$(umask 077; mktemp)
trap 'rm -f "$log"' EXIT
export LC_ALL=C
if "$@" >"$log" 2>&1; then
    printf 'ok'
elif grep -Eqi 'no space left|not enough free space' "$log"; then
    printf 'space'
elif grep -Eqi 'failure resolving|could not resolve|name resolution|bad address' "$log"; then
    printf 'dns'
elif grep -Eqi 'could not get lock|unable to acquire.*lock|unable to lock' "$log"; then
    printf 'lock'
elif grep -Eqi 'signature|NO_PUBKEY|not signed|certificate verification|untrusted' "$log"; then
    printf 'trust'
elif grep -Eqi 'timed out|network is unreachable|could not connect|connection failed|temporary error' "$log"; then
    printf 'network'
elif grep -Eqi 'unable to locate package|no installation candidate|no such package' "$log"; then
    printf 'unavailable'
else
    printf 'unknown'
fi
