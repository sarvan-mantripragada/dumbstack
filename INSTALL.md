# Host changes

These paths apply to v0.5.0 and later. Client mode changes nothing. On the VM host, setup installs missing packages and enables Incus.

To preview packages, save the [release binary and SHA256SUMS](https://github.com/sarvan-mantripragada/dumbstack/releases/latest) together. In that folder on the host, select your edition and run

```sh
file=dumbstack-lan  # or dumbstack-local or dumbstack-tailscale
grep "  $file$" SHA256SUMS | sha256sum -c - && chmod +x "$file" && "./$file" install --plan
```

## Files on the host

| Path | Purpose |
| --- | --- |
| `/usr/local/bin/dumbstack` | [Host management commands](README.md#manage-dumbstack) for all editions |
| `/opt/dumbstack-managed/dumbstack` | Application executable |
| `/opt/dumbstack-managed/native` | Native installation marker |
| `/etc/dumbstack/admin` | Administrator password salt and verifier |
| `/etc/dumbstack/host` | Portal address and access configuration |
| `/etc/dumbstack/uplink` | Network interface used for guest traffic |
| `/etc/dumbstack-guard.nft` | [Guest isolation rules](install/dumbstack.nft) with host-specific settings |
| `/var/lib/dumbstack/cloud.db` | Portal database, public keys and activity |
| `/var/lib/dumbstack-helper/cloud.db` | VM inventory, operations and backup metadata |
| `/var/lib/dumbstack-helper/` | Local exports and configured `backups/<folder>/` directories when used |
| `/run/dumbstack-helper.sock` | Runtime socket between the web portal and VM helper |
| `/run/dumbstack-quota/ready` | Runtime CPU quota readiness marker |

## Access credentials

| Mode | Additional files |
| --- | --- |
| Local only | No LAN certificate or Tailscale credentials |
| Private LAN | `/etc/dumbstack/lan.crt` and `/etc/dumbstack/lan.key` |
| Remote with individual VM enrollment | `/etc/dumbstack/client` and `/etc/dumbstack/secret` for the scoped OAuth client |

Keep credential files, private keys, databases and VM exports private. Do not upload them with a support request.

## Services

Systemd units live in `/etc/systemd/system/`. Credentials and dependencies vary by edition.

| Unit | Role |
| --- | --- |
| [dumbstack.service](install/systemd/dumbstack.service) | Web interface and API |
| [dumbstack-helper.service](install/systemd/dumbstack-helper.service) | Incus operations |
| [dumbstack-helper.socket](install/systemd/dumbstack-helper.socket) | Local helper connection |
| [dumbstack-guard.service](install/systemd/dumbstack-guard.service) | Network isolation |
| [dumbstack-quota.service](install/systemd/dumbstack-quota.service) | VM CPU limits |

## Accounts and networking

- Setup creates the `dumbstack` and `dumbstack-helper` users and groups. The helper has privileged Incus access.
- Incus uses the `dumbstack` project and directory pool, the `dumbstack` and `dumbstack-offline` profiles, and the `dumbstack0` NAT bridge on `172.31.255.0/24`.
- nftables isolates guests. LAN mode restricts the interface and subnet. Remote mode configures Tailscale Serve.

Review forwarding, DHCP and DNS rules before installation. If setup fails, inspect the changes before retrying. Setup does not automatically undo partial changes.
