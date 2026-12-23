# What Dumbstack installs

Choose [one installer](README.md#download-one-installer) and download the matching SHA256SUMS from the same release. On the intended Linux host, verify the selected file before running it. This example uses LAN. Replace `dumbstack-lan` with your filename for other editions.

```sh
grep '  dumbstack-lan$' SHA256SUMS | sha256sum -c - && chmod +x dumbstack-lan && ./dumbstack-lan install --plan
```

Server setup installs the chosen executable as `/opt/dumbstack-managed/dumbstack`. Client mode prints instructions and makes no changes.

See the [setup guide](docs/NATIVE.md) for deployment options. The package plan covers dependencies. The tables below cover Dumbstack’s own changes.

## Files on the host

These paths apply to fresh installations starting with v0.5.0. Earlier releases require a separate migration.

| Path | Purpose |
| --- | --- |
| `/usr/local/bin/dumbstack` | [Host management commands](README.md#manage-dumbstack) for all editions |
| `/opt/dumbstack-managed/dumbstack` | Application executable |
| `/opt/dumbstack-managed/native` | Native installation marker |
| `/etc/dumbstack/admin` | Administrator password salt and verifier |
| `/etc/dumbstack/host` | Portal address and access configuration |
| `/etc/dumbstack/uplink` | Network interface used for guest traffic |
| `/etc/dumbstack-guard.nft` | [Guest isolation rules](install/dumbstack.nft) with host-specific settings |
| `/var/lib/dumbstack/cloud.db` | Dashboard database, public keys and activity |
| `/var/lib/dumbstack-helper/cloud.db` | VM inventory, operations and backup metadata |
| `/var/lib/dumbstack-helper/` | Local exports and configured `backups/<folder>/` directories when used |
| `/run/dumbstack-helper.sock` | Runtime socket between the dashboard and VM helper |
| `/run/dumbstack-quota/ready` | Runtime CPU quota readiness marker |

## Files that depend on the mode

| Mode | Additional files |
| --- | --- |
| Local only | No LAN certificate or Tailscale credentials |
| Private LAN | `/etc/dumbstack/lan.crt` and `/etc/dumbstack/lan.key` |
| Remote with individual VM enrollment | `/etc/dumbstack/client` and `/etc/dumbstack/secret` for the scoped OAuth client |

Keep credential files, private keys, databases and VM exports private. Do not upload them with a support request.

## Services

Setup installs these units in `/etc/systemd/system/`. The links open the source templates. Setup adjusts credentials and dependencies for the selected mode.

| Unit | Role |
| --- | --- |
| [dumbstack.service](install/systemd/dumbstack.service) | Dashboard and API |
| [dumbstack-helper.service](install/systemd/dumbstack-helper.service) | Incus operations |
| [dumbstack-helper.socket](install/systemd/dumbstack-helper.socket) | Local helper connection |
| [dumbstack-guard.service](install/systemd/dumbstack-guard.service) | Network isolation |
| [dumbstack-quota.service](install/systemd/dumbstack-quota.service) | VM CPU limits |

## Other host changes

- Creates the `dumbstack` and `dumbstack-helper` system users and groups. The helper has privileged Incus access.
- Starts and enables Incus. Creates the `dumbstack` project and directory storage pool, the `dumbstack` and `dumbstack-offline` profiles and the `dumbstack0` NAT bridge on `172.31.255.0/24`. Incus manages disk images and VM storage.
- Applies scoped nftables rules. Private LAN adds interface and subnet restrictions. Remote configures Tailscale Serve.
- Native updates retain the previous executable under `/opt/dumbstack-managed/`.

Distribution packages and systemd also manage their own files and enablement links. Setup creates zero VMs. If setup stops partway through, inspect the existing installation before retrying.

[Installer source](app/installer.go) · [Setup wizard](app/setup.go) · [LAN configuration](app/lan.go)
