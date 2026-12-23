. /etc/os-release
test "$ID" = alpine
if [ "$1" = root ]; then test "$(id -u root)" = 0; else test "$(id -u "$1")" -ge 1000; fi
command -v rc-service >/dev/null
if ! grep -Eq '^[^#[:space:]].*/community/?$' /etc/apk/repositories; then
    sed -n 's|^\(https://[^ ]*\)/main$|\1/community|p' /etc/apk/repositories > /run/dumbstack-community
    test -s /run/dumbstack-community
    cat /run/dumbstack-community >> /etc/apk/repositories
fi
