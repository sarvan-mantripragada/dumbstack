# Dumbstack

Manage KVM virtual machines from a private dashboard on your Linux laptop or server.

## Download for Linux x86-64

| File | What it does |
| --- | --- |
| **[⬇ dumbstack](https://github.com/sarvan-mantripragada/dumbstack/releases/latest/download/dumbstack)** | Runs setup and includes the dashboard, VM manager and console. |
| **[⬇ dumbstack.sha256](https://github.com/sarvan-mantripragada/dumbstack/releases/latest/download/dumbstack.sha256)** | Checks that the executable matches the release. |

[All releases](https://github.com/sarvan-mantripragada/dumbstack/releases) · [What gets installed](INSTALL.md) · [Setup guide](docs/NATIVE.md)

## Get started

Use a fresh Ubuntu or Arch Linux machine with KVM and systemd. Download both files above into the same folder. Open a terminal in that folder on your Linux laptop or server and run as your regular user.

```sh
sha256sum -c dumbstack.sha256 && chmod +x dumbstack && ./dumbstack
```

Choose where to run your VMs. Setup asks before installing packages or configuring the host. You create the first VM from the dashboard.

| Mode | Open the dashboard | VM access |
| --- | --- | --- |
| **Local only** | [localhost:8788](http://localhost:8788) on this machine | Browser console |
| **Private LAN** | Server’s private HTTPS address on port 9443 | Browser console from the selected subnet |
| **Remote** | Private Tailscale Serve URL | Browser console and optional SSH over Tailscale |

For LAN, verify the certificate fingerprint shown by setup before signing in. Remote requires a personal Tailscale login with MagicDNS and HTTPS enabled. Existing installations need a separate migration. Review [testing and limitations](docs/STATUS.md) before using a production host.

## What gets installed

The executable lives at `/opt/mynode-managed/dumbstack`. Configuration goes in `/etc/mynode/`, service units in `/etc/systemd/system/`, and application data in `/var/lib/mynode/` and `/var/lib/mynode-helper/`. The [full file list](INSTALL.md) covers credentials, firewall rules, backups and mode-specific files.

## Explore the project

| Folder | Contents |
| --- | --- |
| [app](app) | Go installer, dashboard API, VM management and tests |
| [web](web) | React dashboard, browser console and UI tests |
| [install](install) | [Service units](install/systemd), [firewall rules](install/mynode.nft) and [guest scripts](install/guest) |
| [docs](docs) | [Setup](docs/NATIVE.md), [optional Headscale pairing](docs/PAIRING.md) and [project status](docs/STATUS.md) |

### Build from source

On a Linux x86-64 development machine with [Go](go.mod), GCC, Node.js and npm, run from the repository root.

```sh
(cd web && npm ci)
bash build.sh
(cd web && npm test)
```

The [build script](build.sh) compiles the dashboard, runs Go tests and writes both release files to `dist/`.

[MIT license](LICENSE)
