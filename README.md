# Dumbstack

Manage KVM virtual machines from a private dashboard on your Linux laptop or server.

## Download one installer

For Linux x86-64. Choose the file that matches where you want to connect.

| Download | Where to run it |
| --- | --- |
| **[dumbstack-local](https://github.com/sarvan-mantripragada/dumbstack/releases/download/v0.3.0/dumbstack-local)** | One computer. Opens setup directly for a localhost dashboard. |
| **[dumbstack-lan](https://github.com/sarvan-mantripragada/dumbstack/releases/download/v0.3.0/dumbstack-lan)** | Server and client on the same private subnet. |
| **[dumbstack-tailscale](https://github.com/sarvan-mantripragada/dumbstack/releases/download/v0.3.0/dumbstack-tailscale)** | Private remote access over Tailscale. |

[Checksums](https://github.com/sarvan-mantripragada/dumbstack/releases/download/v0.3.0/SHA256SUMS) · [What gets installed](INSTALL.md) · [Setup guide](docs/NATIVE.md)

## Run it

On your Linux computer, open a terminal in the download folder. Run **one** command as a regular user.

| Edition | Command |
| --- | --- |
| Local | `chmod +x dumbstack-local && ./dumbstack-local` |
| Private LAN | `chmod +x dumbstack-lan && ./dumbstack-lan` |
| Tailscale | `chmod +x dumbstack-tailscale && ./dumbstack-tailscale` |

Local starts setup immediately. For LAN or Tailscale, run the matching file on your server first and choose **1 · Server**. On your laptop, **2 · Client** shows browser connection instructions without installing services. You can also open the printed dashboard URL directly.

Use a fresh Ubuntu or Arch Linux host with KVM and systemd. Setup requests approval for privileged changes and prompts privately for credentials. It creates no VMs. Existing deployments need separate migration.

For LAN, compare the certificate fingerprint with the server output before signing in. Tailscale requires a signed-in personal server with MagicDNS and HTTPS. The default Tailscale server setup also requires a scoped OAuth client for automatic VM enrollment.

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

The [build script](build.sh) compiles the dashboard, runs Go tests and writes three executables and SHA256SUMS to `dist/`.

[MIT license](LICENSE)
