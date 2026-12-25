# Dumbstack

Run KVM virtual machines on a Linux laptop or server. Use the web dashboard to create VMs, open a console, take snapshots and schedule backups.

[Setup guide](docs/NATIVE.md) · [Host changes](INSTALL.md) · [Downloads](https://github.com/sarvan-mantripragada/dumbstack/releases/latest) · [Known limits](docs/STATUS.md)

## Install

Use Ubuntu or Arch Linux on x86-64 with KVM, systemd, Bash and curl. Run **one** command as a regular user on the VM host. Setup requests sudo, installs missing virtualization packages and prompts for a website password. It creates no VMs.

**Running v0.4.1 or earlier?** Keep your current release until migration is available.

### Local only

On a single computer, open `http://localhost:8788` after setup.

```bash
bash <(curl -fsS https://dumbstack.dev/local.sh)
```

### Private LAN

On the server, choose **Server**. Before signing in from the same subnet, match the browser certificate fingerprint to the one in the server terminal.

```bash
bash <(curl -fsS https://dumbstack.dev/lan.sh)
```

### Tailscale

On a signed-in server, check the [Tailscale requirements](docs/NATIVE.md#tailscale) and choose **Server**.

```bash
bash <(curl -fsS https://dumbstack.dev/tailscale.sh)
```

## Manage Dumbstack

Run these commands on the VM host. Let VM operations finish before interrupting services.

| Command | Effect |
| --- | --- |
| `sudo dumbstack status` | Show the dashboard URL and service states |
| `sudo dumbstack doctor` | Check KVM and the installation |
| `sudo dumbstack start` | Start the dashboard and VM helper |
| `sudo dumbstack stop` | Stop the dashboard and helper. VMs, isolation and CPU limits stay active |
| `sudo dumbstack restart` | Restart the dashboard, helper and socket |
| `sudo dumbstack reinstall` | Repair services using the installed executable |
| `sudo dumbstack uninstall` | Immediately remove the app and CPU quota service. Keep VMs, backups, configuration and network isolation |

On Tailscale, stopping or uninstalling removes the dashboard’s Serve route. Starting restores it. If the route has changed, review it before retrying. VM enrollment stays intact.

### Reinstall

After app removal, run the [matching installer](#install) and select **Reinstall**. Keep the original configuration, Incus resources and firewall guard in place. Setup stops if the edition differs or service units have changed.

### Upgrade

For v0.5.0 or later, back up host data and wait for idle VMs. Save the [release binary and SHA256SUMS](https://github.com/sarvan-mantripragada/dumbstack/releases/latest) in one folder. On the host, run this from that folder with the correct filename.

```bash
file=dumbstack-local  # or dumbstack-lan or dumbstack-tailscale
digest=$(awk -v f="$file" '$2 == f { print $1 }' SHA256SUMS)
echo "$digest  $file" | sha256sum -c - && chmod +x "$file" && sudo "./$file" update "$digest"
```

Updates restart services. If checks fail, Dumbstack attempts to restore the previous binary. It cannot roll back databases or migrate service units.

## Project

[Go backend](app) · [React dashboard](web) · [Build and test](docs/NATIVE.md#build-and-test) · [Headscale pairing](docs/PAIRING.md) · [MIT license](LICENSE)
