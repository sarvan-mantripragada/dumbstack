# Dumbstack

Dumbstack is a lightweight, open-source VM service for Linux laptops and servers. It uses KVM to run virtual machines. Use the web interface to create VMs, open a console, take snapshots and schedule backups.

[Setup guide](docs/NATIVE.md) · [Host changes](INSTALL.md) · [Downloads](https://github.com/sarvan-mantripragada/dumbstack/releases/latest) · [Known limits](docs/STATUS.md)

## Install

Run this command as a regular user in an interactive Bash terminal.

```bash
bash <(curl -fsS https://dumbstack.dev/install.sh)
```

Choose where to run Dumbstack.

| Choice | Access |
| --- | --- |
| 1 · This computer | Local only at `http://localhost:8788` |
| 2 · Server on my LAN | Private HTTPS on the same subnet |
| 3 · Remote server | Private HTTPS through the Tailscale client |
| 4 · Client | Connection instructions only. No installation. |

For self-hosted coordination, follow the [Headscale pairing guide](docs/PAIRING.md). Option 3 uses the hosted control service.

VM hosts require Ubuntu or Arch Linux on x86-64 with KVM and systemd. Setup requests sudo for host changes, installs missing packages and asks for a website password. It creates no VMs. Review the [setup guide](docs/NATIVE.md) first. Hosts on v0.4.1 or earlier require migration.

## Single-file Local mode (v0.6.6-rc.1)

New Local installs from the [release candidate](https://github.com/sarvan-mantripragada/dumbstack/releases/tag/v0.6.6-rc.1) place one executable at `/usr/local/bin/dumbstack`. Run `sudo dumbstack` in a terminal and leave it open. Ctrl+C stops the app. Deleting the executable also stops a running foreground session. VM storage, credentials and the network guard survive file deletion. Backups and CPU quota reconciliation run only while the app is open.

The published v0.6.4 installer still uses background services. LAN, remote and existing managed hosts keep that layout. The removal options below require the preview. On v0.6.4, uninstall keeps the configuration and `--all` is unavailable. [Removal details](INSTALL.md#removal).

For the preview, append ` --preview` to the install command. Test on a spare host. Live deletion and migration checks are pending.

## Manage Dumbstack

Run these commands on the VM host. **Removal changes require v0.6.6-rc.1.** On v0.6.4, uninstall keeps settings and there is no `--all` option. Let VM operations finish before interrupting services. The service controls apply to managed installations. Stop a foreground session before updating.

| Command | Effect |
| --- | --- |
| `sudo dumbstack status` | Show the web interface URL and service states |
| `dumbstack update --check` | Check for a newer stable release without installing it |
| `sudo dumbstack refresh-uplinks` | [Add connected adapters](docs/NATIVE.md#wi-fi-and-ethernet) for Local VM traffic |
| `sudo dumbstack update` | Update the installed edition and restart services |
| `sudo dumbstack doctor` | Check KVM and the installation |
| `sudo dumbstack start` | Start the VM service and VM helper |
| `sudo dumbstack stop` | Stop the VM service and helper. VMs, isolation and CPU limits stay active |
| `sudo dumbstack restart` | Restart the VM service, helper and socket |
| `sudo dumbstack reinstall` | Repair services using the installed executable |
| `sudo dumbstack uninstall` | Remove the app, login credentials and portal settings. Keep VM data, backups and network isolation |
| `sudo dumbstack uninstall --all` | Permanently delete Dumbstack VMs, disks, snapshots, local backups and app data after confirmation |

In remote mode, stopping or uninstalling removes the VM service’s Serve route. Starting restores it. If the route has changed, review it before retrying. VM enrollment stays intact.

### Reinstall

After ordinary removal, rerun the matching preview build and set a new password. Keep the VM inventory, Incus resources and firewall guard in place. Setup stops if the edition differs or service units have changed.

### Upgrade

Back up host data and wait for VM operations to finish.

**v0.5.2 and later:** Run `sudo dumbstack update` on the VM host. It reads the release manifest from GitHub, downloads the matching edition and verifies its SHA-256 checksum. Review the version and type `UPDATE` to restart services. If already current, it exits without changes.

**v0.5.0 and v0.5.1:** Upgrade manually once. Download the [matching binary and SHA256SUMS](https://github.com/sarvan-mantripragada/dumbstack/releases/latest) to one folder on the host. Select the correct filename below and run the commands from that folder. This method also works for offline updates.

```bash
file=dumbstack-local  # or dumbstack-lan or dumbstack-tailscale
digest=$(awk -v f="$file" '$2 == f { print $1 }' SHA256SUMS)
echo "$digest  $file" | sha256sum -c - && chmod +x "$file" && sudo "./$file" update "$digest"
```

Updates restart services. If checks fail, Dumbstack attempts to restore the previous binary. It cannot roll back databases or migrate service units.

## Project

[Go backend](app) · [React web interface](web) · [Build and test](docs/NATIVE.md#build-and-test) · [Headscale pairing](docs/PAIRING.md) · [MIT license](LICENSE)

## Development

See the [roadmap](ROADMAP.md), [test instructions](docs/NATIVE.md#build-and-test) and [schema upgrade rehearsal](docs/UPGRADE.md). Real-host upgrade validation is pending.
