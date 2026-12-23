if command -v rc-service >/dev/null; then
    if [ -f /etc/init.d/tailscale ]; then svc=tailscale; else svc=tailscaled; fi
    if [ -f "/etc/init.d/$svc" ]; then rc-service "$svc" stop; fi
    echo "$1" > /etc/hostname
    hostname "$1"
else
    if systemctl cat tailscaled.service >/dev/null 2>&1; then systemctl mask --runtime --now tailscaled.service; fi
    hostnamectl set-hostname "$1"
fi
rm -rf /var/lib/tailscale
rm -f /etc/ssh/ssh_host_* /var/lib/dbus/machine-id
truncate -s 0 /etc/machine-id
ssh-keygen -A
cloud-init clean --logs
test ! -e /var/lib/tailscale/tailscaled.state
