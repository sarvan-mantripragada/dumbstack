# dumbstack

Run KVM virtual machines on a Linux laptop or server and manage them from a private web dashboard.

**Linux x86-64 · Preview**  |  [Download](https://github.com/sarvan-mantripragada/dumbstack/releases)  |  [Installation](docs/NATIVE.md)  |  [Pairing](docs/PAIRING.md)  |  [Status](STATUS.md)

## Get started

Download `dumbstack` and `dumbstack.sha256` from the same release. On your Linux laptop, open a terminal in the download folder.

```sh
sha256sum -c dumbstack.sha256
chmod +x dumbstack
./dumbstack install --plan
./dumbstack
```

Choose the deployment mode in the terminal. The installer creates no VMs.

| Mode | Dashboard | VM access |
| --- | --- | --- |
| 1 · Local only | http://localhost:8788 on this laptop | Browser console |
| 2 · Private LAN | HTTPS on the selected server IPv4 address, port 9443 | Browser console on the same subnet |
| 3 · Remote | Private HTTPS through Tailscale Serve | Browser console, optionally private SSH through Tailscale |

For modes 2 and 3, run setup directly on the server or select an existing SSH alias from your Linux laptop. Use a fresh x86-64 Ubuntu or Arch host with KVM. Review [requirements and host changes](docs/NATIVE.md) before approving installation. Existing managed installs require separate migration.

LAN uses a self-signed certificate. Compare its SHA-256 fingerprint with the installer output on each client before entering a password. Remote requires an existing signed-in personal Tailscale device with MagicDNS and HTTPS. No public dashboard or port forwarding is needed.

## What you can do

- Provision Ubuntu, Debian or Alpine VMs through Incus and cloud-init.
- Allocate CPU, RAM and disk space, monitor usage and open a browser serial console.
- Manage SSH keys, snapshots, scheduled backups and restores.
- Pair a laptop over the LAN using three words, a fingerprint check and administrator approval.

The optional Tailscale mode uses the host’s existing Tailscale login. The optional [Headscale pairing preview](docs/PAIRING.md) requires a reachable Headscale server and uses a separate device identity. Run `./dumbstack mesh --help` for commands.

## Build from source

On a Linux amd64 development machine, install Go matching [go.mod](go.mod), GCC, Node.js and npm. Run from the repository root.

```sh
(cd web && npm ci)
bash deploy/build-go.sh
(cd web && npm test)
```

The build compiles the UI before running Go tests because the Go binary embeds the frontend assets. It writes the executable and checksum to `dist/`.

## Repository map

| Path | Contents |
| --- | --- |
| Root Go files | Portal, host agent, setup, pairing and tests |
| [web](web) | React, TypeScript, Vite and browser tests |
| [guest](guest) | Guest provisioning scripts |
| [native](native) | systemd service templates |
| [deploy](deploy) | Build script, local socket and network isolation |
| [docs](docs) | Installation and pairing guides |

## Security

Keep the Incus socket local and use restrictive tailnet policies. Keep credentials and backup files out of Git. Never share a pairing code or approve a mismatched device fingerprint. Review the [known limitations](STATUS.md) before hosting sensitive workloads.

[MIT license](LICENSE)
