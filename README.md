# Dumbstack

Manage KVM virtual machines from a private dashboard on your Linux laptop or server.

## One-line install

Run **one** command as a regular user on Linux x86-64 with Bash and curl. It downloads v0.3.2 into a new folder in your home directory, verifies the checksum and starts setup.

### Local only

```bash
(d=$(mktemp -d "$HOME/dumbstack.XXXXXXXX") && cd "$d" && curl -fsSL https://github.com/sarvan-mantripragada/dumbstack/releases/download/v0.3.2/dumbstack-local -o setup && echo "1c53664d6e142cc20d3f1c4c655207e309b033ac3b73abb3eaea0300777d4d3d  setup" | sha256sum -c - && chmod +x setup && ./setup)
```

### Private LAN

```bash
(d=$(mktemp -d "$HOME/dumbstack.XXXXXXXX") && cd "$d" && curl -fsSL https://github.com/sarvan-mantripragada/dumbstack/releases/download/v0.3.2/dumbstack-lan -o setup && echo "340ba1b67e55466091e2869b64449475b3c41dff2c1dfd8514a2738d93676d23  setup" | sha256sum -c - && chmod +x setup && ./setup)
```

### Remote via Tailscale

```bash
(d=$(mktemp -d "$HOME/dumbstack.XXXXXXXX") && cd "$d" && curl -fsSL https://github.com/sarvan-mantripragada/dumbstack/releases/download/v0.3.2/dumbstack-tailscale -o setup && echo "0b0cc15c0db91750c6b3e7a0dbd70266b7a99ab4550af6833be8e28900f1ab89  setup" | sha256sum -c - && chmod +x setup && ./setup)
```

## Uninstall Dumbstack Local

On the Local host, wait for active VM operations to finish. For fresh installations from v0.3.2 onward, run this once.

```sh
sudo dumbstack uninstall
```

This immediately removes the dashboard, helper, CPU quota service and installed executable. Existing VMs can keep running. Incus, network isolation, configuration, databases and backups stay on the host. Fresh setup will still detect the retained state.

**Already installed v0.3.1 or earlier?** Download the [new Local executable](https://github.com/sarvan-mantripragada/dumbstack/releases/download/v0.3.2/dumbstack-local) into an empty folder on that host. Verify it against [SHA256SUMS](https://github.com/sarvan-mantripragada/dumbstack/releases/download/v0.3.2/SHA256SUMS) and run from that folder.

```sh
chmod +x dumbstack-local && sudo ./dumbstack-local uninstall
```

## Download one installer

For Linux x86-64. Choose the file that matches where you want to connect.

| Download | Where to run it |
| --- | --- |
| **[dumbstack-local](https://github.com/sarvan-mantripragada/dumbstack/releases/download/v0.3.2/dumbstack-local)** | One computer. Opens setup directly for a localhost dashboard. |
| **[dumbstack-lan](https://github.com/sarvan-mantripragada/dumbstack/releases/download/v0.3.2/dumbstack-lan)** | Server and client on the same private subnet. |
| **[dumbstack-tailscale](https://github.com/sarvan-mantripragada/dumbstack/releases/download/v0.3.2/dumbstack-tailscale)** | Private remote access over Tailscale. |

[Checksums](https://github.com/sarvan-mantripragada/dumbstack/releases/download/v0.3.2/SHA256SUMS) · [What gets installed](INSTALL.md) · [Setup guide](docs/NATIVE.md)

Local starts setup immediately. Review [host changes](INSTALL.md) before running it. After system permission prompts, set and repeat your website password. For LAN or Tailscale, run the matching file on your server first and choose **1 · Server**. On your laptop, **2 · Client** shows browser connection instructions without installing services. You can also open the printed dashboard URL directly.

Use a fresh Ubuntu or Arch Linux host with KVM and systemd. LAN and Tailscale setup request confirmation for privileged changes. It creates no VMs. Existing deployments need separate migration.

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
