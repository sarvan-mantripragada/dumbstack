# Dumbstack

Manage KVM virtual machines from a private dashboard on your Linux laptop or server.

## One-line install

Run **one** command as a regular user on Linux x86-64 with Bash and curl. It downloads v0.4.0 into a new folder in your home directory, verifies the checksum and starts setup.

### Local only

```bash
(d=$(mktemp -d "$HOME/dumbstack.XXXXXXXX") && cd "$d" && curl -fsSL https://github.com/sarvan-mantripragada/dumbstack/releases/download/v0.4.0/dumbstack-local -o setup && echo "67f5122d9d3842789f022c1158398b578e2874fd30c73a2af2881c002c8e97c6  setup" | sha256sum -c - && chmod +x setup && ./setup)
```

### Private LAN

```bash
(d=$(mktemp -d "$HOME/dumbstack.XXXXXXXX") && cd "$d" && curl -fsSL https://github.com/sarvan-mantripragada/dumbstack/releases/download/v0.4.0/dumbstack-lan -o setup && echo "946e2484c9378afc1b5806af83aa27129e54bcb9a3ee8e919bb77cd3e13dd562  setup" | sha256sum -c - && chmod +x setup && ./setup)
```

### Remote via Tailscale

```bash
(d=$(mktemp -d "$HOME/dumbstack.XXXXXXXX") && cd "$d" && curl -fsSL https://github.com/sarvan-mantripragada/dumbstack/releases/download/v0.4.0/dumbstack-tailscale -o setup && echo "2bef1bb350d96c94ee592308ca7198889ba1a725b78f13b69db73fb2c9c5f711  setup" | sha256sum -c - && chmod +x setup && ./setup)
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
| `sudo dumbstack uninstall` | Remove the app and CPU quota service immediately, keeping VMs, backups, configuration and network isolation |

Wait for VM operations to finish before stopping, restarting or removing the app. Stop is temporary. On Tailscale, stop and uninstall also turn off the dedicated dashboard Serve route. Start restores it. Commands stop for review if the Serve configuration differs. VM enrollment and connected devices are preserved.

### Upgrade an existing host

On an existing native installation, download the matching edition and [SHA256SUMS](https://github.com/sarvan-mantripragada/dumbstack/releases/download/v0.4.0/SHA256SUMS) into one folder. Back up the host state and wait for idle VM operations. Run the following in that folder, replacing `dumbstack-local` with the matching filename for LAN or Tailscale.

```bash
file=dumbstack-local
digest=$(awk -v f="$file" '$2 == f { print $1 }' SHA256SUMS)
echo "$digest  $file" | sha256sum -c - && chmod +x "$file" && sudo "./$file" update "$digest"
```

The update restarts application services and creates the shared command link. An earlier app-only uninstall leaves retained state that requires separate recovery.

## Download one installer

For Linux x86-64. Choose the file that matches where you want to connect.

| Download | Where to run it |
| --- | --- |
| **[dumbstack-local](https://github.com/sarvan-mantripragada/dumbstack/releases/download/v0.4.0/dumbstack-local)** | One computer. Opens setup directly for a localhost dashboard. |
| **[dumbstack-lan](https://github.com/sarvan-mantripragada/dumbstack/releases/download/v0.4.0/dumbstack-lan)** | Server and client on the same private subnet. |
| **[dumbstack-tailscale](https://github.com/sarvan-mantripragada/dumbstack/releases/download/v0.4.0/dumbstack-tailscale)** | Private remote access over Tailscale. |

[Checksums](https://github.com/sarvan-mantripragada/dumbstack/releases/download/v0.4.0/SHA256SUMS) · [What gets installed](INSTALL.md) · [Setup guide](docs/NATIVE.md)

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
