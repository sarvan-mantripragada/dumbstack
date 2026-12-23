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

Choose **1 · Local only** or run `./dumbstack install --local` on a fresh Linux x86-64 laptop. Set an administrator password when prompted. Open [localhost:8788](http://localhost:8788) on that computer and use the browser console for VM access. No Tailscale or Headscale account is needed. Installation creates zero VMs.

Review the [host changes](docs/NATIVE.md) before approving installation. The local dashboard uses loopback HTTP. Keep port 8788 out of reverse proxies and tunnels. Guest downloads need outbound connectivity. Existing installations are preserved and require separate migration. Run `./dumbstack doctor` for a read-only check.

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
