set -eu
getty=$(command -v agetty)
if [ "$1" != root ]; then
mkdir -p /etc/sudoers.d
printf '%s ALL=(ALL) NOPASSWD: ALL\n' "$1" > /etc/sudoers.d/dumbstack
chmod 0440 /etc/sudoers.d/dumbstack
visudo -c
fi
if [ "$2" = key ]; then
    # A locked account can block public-key authentication on non-PAM OpenSSH.
    usermod -p '*' "$1"
fi
sed -i '/^ttyS0:/d' /etc/inittab
if [ "$1" = root ]; then
    printf '\nttyS0::respawn:%s --noclear ttyS0 115200 linux\n' "$getty" >> /etc/inittab
    if [ -f /etc/securetty ]; then grep -qx ttyS0 /etc/securetty || echo ttyS0 >> /etc/securetty; fi
else
printf '\nttyS0::respawn:%s --autologin %s --noclear ttyS0 115200 linux\n' "$getty" "$1" >> /etc/inittab
fi
kill -HUP 1
ssh-keygen -A
services=sshd
if [ "$3" = true ]; then
    if [ -f /etc/init.d/tailscale ]; then svc=tailscale; else svc=tailscaled; fi
    services="sshd $svc"
fi
for name in $services; do
    rc-update add "$name" default
    rc-service "$name" restart
    rc-service "$name" status
done
