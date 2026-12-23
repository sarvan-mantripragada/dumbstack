conf=/etc/ssh/sshd_config
test -f "$conf" && test ! -L "$conf"
tmp=$(mktemp /etc/ssh/.dumbstack.XXXXXX)
trap 'rm -f "$tmp"' EXIT
cat > "$tmp"
cat "$conf" >> "$tmp"
/usr/sbin/sshd -t -f "$tmp"
mv "$tmp" "$conf"
if command -v restorecon >/dev/null; then restorecon "$conf"; fi
if command -v rc-service >/dev/null; then rc-service "$1" reload; else systemctl reload "$1"; fi
