# Dumbstack

Manage KVM virtual machines from a private dashboard on your Linux laptop or server.

## One-line install

Run **one** command as a regular user on Linux x86-64 with Bash and curl. It downloads v0.4.1 into a new folder in your home directory, verifies the checksum and starts setup.

### Local only

```bash
(d=$(mktemp -d "$HOME/dumbstack.XXXXXXXX") && cd "$d" && curl -fsSL https://github.com/sarvan-mantripragada/dumbstack/releases/download/v0.4.1/dumbstack-local -o setup && echo "b264e729ddf270252cb117291b03f4572c329c3cefa7e10542e56b6195ef19e1  setup" | sha256sum -c - && chmod +x setup && ./setup)
```

### Private LAN

```bash
(d=$(mktemp -d "$HOME/dumbstack.XXXXXXXX") && cd "$d" && curl -fsSL https://github.com/sarvan-mantripragada/dumbstack/releases/download/v0.4.1/dumbstack-lan -o setup && echo "6d36c56ecfaef4a3fea3720f6c48c18705b9e5d07834ba2980094cd413472229  setup" | sha256sum -c - && chmod +x setup && ./setup)
```

### Remote via Tailscale

```bash
(d=$(mktemp -d "$HOME/dumbstack.XXXXXXXX") && cd "$d" && curl -fsSL https://github.com/sarvan-mantripragada/dumbstack/releases/download/v0.4.1/dumbstack-tailscale -o setup && echo "af51d2661cc1c48ca20a7570ff2ca740a07e4626d8af8bcd27df9b620d963e50  setup" | sha256sum -c - && chmod +x setup && ./setup)
```

## Manage Dumbstack

Run these commands on the VM host for Local, Private LAN and Tailscale. Fresh installs and native updates from v0.4.0 create `/usr/local/bin/dumbstack`.

| Command | What it does |
| --- | --- |
| `sudo dumbstack status` | Show the dashboard URL and service states |
| `sudo dumbstack start` | Start the dashboard and VM helper |
| `sudo dumbstack stop` | Stop the dashboard, helper and socket while VMs, isolation and CPU limits stay active |
| `sudo dumbstack restart` | Restart the dashboard, helper and socket |
| `sudo dumbstack doctor` | Check the installation and KVM |
| `sudo dumbstack reinstall` | Reinstall the current version and restore missing app services |
| `sudo dumbstack uninstall` | Remove the app and CPU quota service immediately, keeping VMs, backups, configuration and network isolation |

Wait for VM operations to finish before stopping, restarting or removing the app. Stop is temporary. On Tailscale, stop and uninstall also turn off the dedicated dashboard Serve route. Start restores it. Commands stop for review if the Serve configuration differs. VM enrollment and connected devices are preserved.

### Reinstall

Wait for VM operations to finish. Run the matching installer on the VM host. For LAN or Tailscale, choose **Server**. When setup detects a native installation, choose **1 · Reinstall** or **2 · Exit**. Reinstall restarts the application services and keeps VMs, backups, credentials and network settings.

After an app-only uninstall or on a version older than v0.4.1, use the [one-line installer](#one-line-install) to restore the app with the downloaded version. On v0.4.1 and later, `sudo dumbstack reinstall` uses the version already on disk. Legacy MyNode installations and incomplete host configurations need separate review.

### Upgrade an existing host

On an existing native installation, download the matching edition and [SHA256SUMS](https://github.com/sarvan-mantripragada/dumbstack/releases/download/v0.4.1/SHA256SUMS) into one folder. Back up the host state and wait for idle VM operations. Run the following in that folder, replacing `dumbstack-local` with the matching filename for LAN or Tailscale.

```bash
file=dumbstack-local
digest=$(awk -v f="$file" '$2 == f { print $1 }' SHA256SUMS)
echo "$digest  $file" | sha256sum -c - && chmod +x "$file" && sudo "./$file" update "$digest"
```

The update restarts application services and creates the shared command link.

## Download one installer

For Linux x86-64. Choose the file that matches where you want to connect.

| Download | Where to run it |
| --- | --- |
| **[dumbstack-local](https://github.com/sarvan-mantripragada/dumbstack/releases/download/v0.4.1/dumbstack-local)** | One computer. Opens setup directly for a localhost dashboard. |
| **[dumbstack-lan](https://github.com/sarvan-mantripragada/dumbstack/releases/download/v0.4.1/dumbstack-lan)** | Server and client on the same private subnet. |
| **[dumbstack-tailscale](https://github.com/sarvan-mantripragada/dumbstack/releases/download/v0.4.1/dumbstack-tailscale)** | Private remote access over Tailscale. |

[Checksums](https://github.com/sarvan-mantripragada/dumbstack/releases/download/v0.4.1/SHA256SUMS) · [What gets installed](INSTALL.md) · [Setup guide](docs/NATIVE.md)

Local starts setup immediately. Review [host changes](INSTALL.md) before running it. After system permission prompts, set and repeat your website password. For LAN or Tailscale, run the matching file on your server first and choose **1 · Server**. On your laptop, **2 · Client** shows browser connection instructions without installing services. You can also open the printed dashboard URL directly.

Use a fresh Ubuntu or Arch Linux host with KVM and systemd. All editions use system privilege prompts and ask you to set a website password. Setup creates no VMs.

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
