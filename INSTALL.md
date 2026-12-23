# What Dumbstack installs

Choose [one installer](README.md#download-one-installer) and download the matching SHA256SUMS from the same release. On the intended Linux host, verify the selected file before running it. This example uses LAN. Replace `dumbstack-lan` with your filename for other editions.

```sh
grep '  dumbstack-lan$' SHA256SUMS | sha256sum -c - && chmod +x dumbstack-lan && ./dumbstack-lan install --plan
```

Server setup installs the chosen executable as `/opt/mynode-managed/dumbstack`. Client mode prints instructions and makes no changes.

See the [setup guide](docs/NATIVE.md) for deployment options. The package plan covers dependencies. The tables below cover Dumbstack’s own changes.

## Files on the host

Dumbstack keeps the original `mynode` names for service accounts and paths.

| Path | Purpose |
| --- | --- |
| `/usr/local/bin/dumbstack` | Local command link for [app removal](README.md#uninstall-dumbstack-local) since v0.3.2 |
| `/opt/mynode-managed/dumbstack` | Application executable |
| `/opt/mynode-managed/native` | Native installation marker |
| `/etc/mynode/admin` | Administrator password salt and verifier |
| `/etc/mynode/host` | Portal address and access configuration |
| `/etc/mynode/uplink` | Network interface used for guest traffic |
| `/etc/mynode-guard.nft` | [Guest isolation rules](install/mynode.nft) with host-specific settings |
| `/var/lib/mynode/cloud.db` | Dashboard database, public keys and activity |
| `/var/lib/mynode-helper/cloud.db` | VM inventory, operations and backup metadata |
| `/var/lib/mynode-helper/` | Local exports and configured `backups/<folder>/` directories when used |
| `/run/mynode-helper.sock` | Runtime socket between the dashboard and VM helper |
| `/run/mynode-quota/ready` | Runtime CPU quota readiness marker |

## Files that depend on the mode

| Mode | Additional files |
| --- | --- |
| Local only | No LAN certificate or Tailscale credentials |
| Private LAN | `/etc/mynode/lan.crt` and `/etc/mynode/lan.key` |
| Remote with individual VM enrollment | `/etc/mynode/client` and `/etc/mynode/secret` for the scoped OAuth client |

Keep credential files, private keys, databases and VM exports private. Do not upload them with a support request.

## Services

Setup installs these units in `/etc/systemd/system/`. The links open the source templates. Setup adjusts credentials and dependencies for the selected mode.

| Unit | Role |
| --- | --- |
| [mynode.service](install/systemd/mynode.service) | Dashboard and API |
| [mynode-helper.service](install/systemd/mynode-helper.service) | Incus operations |
| [mynode-helper.socket](install/systemd/mynode-helper.socket) | Local helper connection |
| [mynode-guard.service](install/systemd/mynode-guard.service) | Network isolation |
| [mynode-quota.service](install/systemd/mynode-quota.service) | VM CPU limits |

## Other host changes

- Creates the `mynode` and `mynode-helper` system users and groups. The helper has privileged Incus access.
- Starts and enables Incus. Creates the `mynode` project and directory storage pool, the `mynode` and `mynode-offline` profiles and the `mynode0` NAT bridge on `172.31.255.0/24`. Incus manages disk images and VM storage.
- Applies scoped nftables rules. Private LAN adds interface and subnet restrictions. Remote configures Tailscale Serve.
- Native updates retain the previous executable under `/opt/mynode-managed/`.

Distribution packages and systemd also manage their own files and enablement links. Setup creates zero VMs. If setup stops partway through, inspect the existing installation before retrying.

[Installer source](app/installer.go) · [Setup wizard](app/setup.go) · [LAN configuration](app/lan.go)
