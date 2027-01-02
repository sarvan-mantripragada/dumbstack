# Setup by mode

Use a Linux x86-64 host running Ubuntu or Arch with systemd, hardware virtualization, KVM and a working internet connection. Check that `172.31.255.0/24` is unused. Review [host changes](../INSTALL.md) before setup.

Run the [installer](../README.md#install) and choose **1** for this computer, **2** for a LAN server or **3** for a remote server using the Tailscale client. Set a website password of 8–128 characters and open the printed URL. Choose **4** on a client to see connection instructions without installing anything. Press **q** to cancel before downloading.

## Wi-Fi and Ethernet

For new installs starting with v0.5.3, connect both adapters before setup if guests should use either connection. Setup records physical adapters with IPv4 default routes. Linux selects the outgoing route. A VPN or virtual adapter alongside another default route requires manual review.

An application update preserves the existing network guard. It does not add new adapters. If guests lose internet after a route change, compare the devices in `ip -4 route show default` with the saved list in `/etc/dumbstack/uplink` on the VM host.

For Local installs on v0.5.4 or later, connect both adapters and run `sudo dumbstack refresh-uplinks` on the host. Review the listed adapters before typing `APPLY`. This replaces the Dumbstack inet guard and saves the adapter list. It requires the original guard file and all previously configured links. Network counters pick up the change after the helper restarts.

## Local only

**v0.6.6-rc.1** runs new Local installations in the foreground. Keep the terminal open. Press Ctrl+C to stop and run `sudo dumbstack` to reopen. Deleting `/usr/local/bin/dumbstack` stops this mode and preserves credentials, VMs and backups. Use the uninstall command to clear settings. Existing managed hosts and v0.6.4 use background services. Do not delete their command shortcut.

Open `http://localhost:8788` on the host. The VM service binds to IPv4 and available IPv6 loopback addresses and checks the hostname. Use a trusted computer because other local software can reach loopback. Access guests through the browser console. Keep VM service and guest ports private.

## Private LAN

1. Reserve a private IPv4 address on a physical interface with a /16 to /30 prefix. Setup fixes the address and subnet. If several addresses qualify, choose one at the network address prompt. Keep that interface connected. The VM service stays on that address even when the guest internet route changes.
2. Allow TCP 9443 only from that subnet on the selected interface. Keep port forwarding and reverse proxies disabled. LAN clients use the browser console for guests.
3. Compare the full SHA-256 certificate fingerprint with the server terminal before signing in. **Stop if it differs.** The self-signed certificate expires after one year. Renewal and address changes are manual.

## Headscale

Use the [Headscale pairing guide](PAIRING.md) with an existing Headscale server. The pairing gateway uses its own identity and leaves the system client connected.

## Remote access with the Tailscale client

Option 3 uses the hosted control service. Sign in to the Tailscale client on the server with a personal account. Enable MagicDNS and HTTPS. Setup requires an unused Serve configuration and no Funnel routes.

- **VM service and guest access:** Review grants for `tag:dumbstack`. Scope an OAuth client to that tag with **Auth Keys Write** and **Devices Core Write**. Enter credentials only at the hidden prompts.
- **VM service with console-only guests:** Run the verified binary on the server with `./dumbstack-tailscale install --console`. This skips guest enrollment and OAuth.

On the client, sign in to the Tailscale client with the same account and open the printed Serve URL. Guest passwords go directly to the guest over standard input. Dumbstack excludes them from SQLite, cloud-init and audit logs.

## Build and test

On a Linux x86-64 development machine, install [Go](../go.mod), GCC, Node.js and npm. From the repository root run

```sh
(cd web && npm ci)
bash build.sh
go test -race -timeout 120s ./...
go vet ./...
(cd web && npm test)
(cd dist && sha256sum -c SHA256SUMS)
```

The build writes three executables and checksums to `dist/`. Each binary embeds the web interface, Go services, SQLite driver and installer. Guests use cloud-init and shell scripts.
