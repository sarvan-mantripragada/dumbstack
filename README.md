# Dumbstack

Manage KVM virtual machines from a private dashboard on your Linux laptop or server.

## One-line install

**Existing hosts through v0.4.1** use an earlier storage and service layout. Keep using your installed release until migration is available. The v0.5.1 commands below target fresh hosts and installations that already use the new layout.

Run **one** command as a regular user on Linux x86-64 with Bash and curl. It downloads v0.5.1 into a new folder in your home directory, verifies the checksum and starts setup.

### Local only

```bash
(d=$(mktemp -d "$HOME/dumbstack.XXXXXXXX") && cd "$d" && curl -fsSL https://github.com/sarvan-mantripragada/dumbstack/releases/download/v0.5.1/dumbstack-local -o setup && echo "95f9ca1874ab58a8264e52bf6b651ed1d615e30bb2d97323e79abc9670bbd80c  setup" | sha256sum -c - && chmod +x setup && ./setup)
```

### Private LAN

```bash
(d=$(mktemp -d "$HOME/dumbstack.XXXXXXXX") && cd "$d" && curl -fsSL https://github.com/sarvan-mantripragada/dumbstack/releases/download/v0.5.1/dumbstack-lan -o setup && echo "721a7c9044077262552bc0d459850dc0fc9fbcced57cb4121a22b43dadcbf659  setup" | sha256sum -c - && chmod +x setup && ./setup)
```

### Remote via Tailscale

```bash
(d=$(mktemp -d "$HOME/dumbstack.XXXXXXXX") && cd "$d" && curl -fsSL https://github.com/sarvan-mantripragada/dumbstack/releases/download/v0.5.1/dumbstack-tailscale -o setup && echo "8fe098432795fe7d59791535c718b7c50ccada6153fe59f80a30e57f9dd7105e  setup" | sha256sum -c - && chmod +x setup && ./setup)
```

## Dependencies only

The normal installers already handle missing virtualization packages. To prepare a **VM host** separately, run one command in a regular user's terminal. Dashboard-only clients need no packages. The [script](dependencies.sh) verifies the selected installer and invokes its package manager step with sudo. It creates no VMs or portal configuration. Replace `--apply` with `--plan` to preview.

### Local laptop

```bash
(f=$(mktemp) && trap 'rm -f -- "$f"' EXIT && curl -fsSL https://raw.githubusercontent.com/sarvan-mantripragada/dumbstack/main/dependencies.sh -o "$f" && echo "a14fa3be5102ef194fd05f04809510db2f957c53f08c0fc1f824e7ca44b6fb17  $f" | sha256sum -c - && bash "$f" local --apply)
```

### Private LAN server

```bash
(f=$(mktemp) && trap 'rm -f -- "$f"' EXIT && curl -fsSL https://raw.githubusercontent.com/sarvan-mantripragada/dumbstack/main/dependencies.sh -o "$f" && echo "a14fa3be5102ef194fd05f04809510db2f957c53f08c0fc1f824e7ca44b6fb17  $f" | sha256sum -c - && bash "$f" lan --apply)
```

### Tailscale server

```bash
(f=$(mktemp) && trap 'rm -f -- "$f"' EXIT && curl -fsSL https://raw.githubusercontent.com/sarvan-mantripragada/dumbstack/main/dependencies.sh -o "$f" && echo "a14fa3be5102ef194fd05f04809510db2f957c53f08c0fc1f824e7ca44b6fb17  $f" | sha256sum -c - && bash "$f" tailscale --apply)
```

Packages include Incus, QEMU with SPICE, disk utilities, UEFI firmware, dnsmasq, nftables, IP tools and ISO creation tools. Packages may start distribution services. KVM requires host virtualization support. Tailscale mode also checks for the client and installs it from configured repositories if available. If unavailable, follow [Tailscale's Linux instructions](https://tailscale.com/download/linux) first. Sign in separately.

## Manage Dumbstack

Run these commands on the VM host for Local, Private LAN and Tailscale. Fresh installs and native updates from v0.5.0 create `/usr/local/bin/dumbstack`.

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

After an app-only uninstall on v0.5.0 or later, use the [one-line installer](#one-line-install) to restore the app. The command `sudo dumbstack reinstall` uses the executable already on disk.

### Upgrade an existing host

On a native installation using the v0.5.0 layout, download the matching edition and [SHA256SUMS](https://github.com/sarvan-mantripragada/dumbstack/releases/download/v0.5.1/SHA256SUMS) into one folder. Back up the host state and wait for idle VM operations. Run the following in that folder, replacing `dumbstack-local` with the matching filename for LAN or Tailscale.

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
| **[dumbstack-local](https://github.com/sarvan-mantripragada/dumbstack/releases/download/v0.5.1/dumbstack-local)** | One computer. Opens setup directly for a localhost dashboard. |
| **[dumbstack-lan](https://github.com/sarvan-mantripragada/dumbstack/releases/download/v0.5.1/dumbstack-lan)** | Server and client on the same private subnet. |
| **[dumbstack-tailscale](https://github.com/sarvan-mantripragada/dumbstack/releases/download/v0.5.1/dumbstack-tailscale)** | Private remote access over Tailscale. |

[Checksums](https://github.com/sarvan-mantripragada/dumbstack/releases/download/v0.5.1/SHA256SUMS) · [What gets installed](INSTALL.md) · [Setup guide](docs/NATIVE.md)

Local starts setup immediately. Review [host changes](INSTALL.md) before running it. After system permission prompts, set and repeat your website password. For LAN or Tailscale, run the matching file on your server first and choose **1 · Server**. On your laptop, **2 · Client** shows browser connection instructions without installing services. You can also open the printed dashboard URL directly.

Use a fresh Ubuntu or Arch Linux host with KVM and systemd. All editions use system privilege prompts and ask you to set a website password. Setup creates no VMs.

For LAN, compare the certificate fingerprint with the server output before signing in. Tailscale requires a signed-in personal server with MagicDNS and HTTPS. The default Tailscale server setup also requires a scoped OAuth client for automatic VM enrollment.

## What gets installed

The executable lives at `/opt/dumbstack-managed/dumbstack`. Configuration goes in `/etc/dumbstack/`, service units in `/etc/systemd/system/`, and application data in `/var/lib/dumbstack/` and `/var/lib/dumbstack-helper/`. The [full file list](INSTALL.md) covers credentials, firewall rules, backups and mode-specific files.

## Explore the project

| Folder | Contents |
| --- | --- |
| [app](app) | Go installer, dashboard API, VM management and tests |
| [web](web) | React dashboard, browser console and UI tests |
| [install](install) | [Service units](install/systemd), [firewall rules](install/dumbstack.nft) and [guest scripts](install/guest) |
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
