# Dumbstack setup

The Linux x86-64 executable embeds the React frontend, Go portal, host worker, SQLite driver, quota reconciler, installer and systemd templates. The application services have no Python interpreter or virtual environment dependency. Guests still use distribution cloud-init and shell scripts. Keep distribution dependencies installed.

## Local development on Linux

Run from the repository root with Go matching go.mod, GCC, Node and npm installed.

```sh
(cd web && npm ci)
bash build.sh
go test -race -timeout 120s ./...
go vet ./...
(cd web && npm test)
(cd dist && sha256sum -c SHA256SUMS)
dist/dumbstack-local install --plan
```

The three builds share the same source. Their setup mode is compiled in. See [downloads](../README.md) and [file verification](../INSTALL.md).

## Local only · T1

On a fresh Ubuntu or Arch x86-64 laptop with systemd, KVM, an active default route and Internet access for downloads, run these commands from the download folder as a normal user.

```sh
grep "  dumbstack-local$" SHA256SUMS | sha256sum -c -
chmod +x dumbstack-local
./dumbstack-local doctor
./dumbstack-local install --plan
./dumbstack-local
```

Review the host changes before running setup. Local setup proceeds automatically through package and service configuration subject to sudo and package manager prompts. Set and repeat a website login password of 8–128 characters. Open http://localhost:8788 on this laptop. The portal binds IPv4 loopback only and checks the exact localhost hostname. Use the browser console with the guest password. No Tailscale client, Headscale, remote pairing, SSH alias or OAuth credentials are required. Guest outbound access is subject to the host firewall. The bridge guard drops new forwarded connections to guests. Do not forward the portal or guest ports. Use a trusted single-user laptop since other local software can reach loopback.

For an existing v0.5.0 or later native host, run the matching installer and choose [Reinstall](../README.md#reinstall). This also works after app-only removal when the original host configuration, Incus resources and network guard are present. Setup stops for review on an edition mismatch, legacy installation or modified application unit.

## Private LAN · T2

Run `./dumbstack-lan` on the server and choose **1**. Run it on the client and choose **2** for connection instructions. A browser alone is sufficient for access.

Setup detects one eligible private IPv4 address. If multiple addresses qualify, run `./dumbstack-lan setup-host lan PRIVATE_IP` on the server with the intended address. Use an active physical network adapter and a private IPv4 address with a /16 through /30 prefix. Reserve that address in DHCP or use a stable address before setup. The selected address and subnet are fixed at installation. The portal binds only that address on TCP 9443. The firewall guard rejects traffic arriving on other adapters and from outside the selected subnet. The application checks client addresses before TLS and requires administrator login. Existing firewall restrictions still apply. If a firewall blocks access, review a narrowly scoped exception for that interface and subnet. Never port-forward or reverse-proxy this listener.

Open the printed HTTPS address on a device on that subnet. Inspect the self-signed server certificate and compare the complete SHA-256 fingerprint against the trusted installation terminal. Stop on a mismatch. Trust only the verified certificate. The certificate lasts one year. Automatic renewal and address changes are not supported yet. The private key stays on the server. VM access uses the authenticated browser console. Direct LAN forwarding to guests stays blocked. No Tailscale or Headscale setup is needed.

## Remote · T3

Run `./dumbstack-tailscale` on the server and choose **1**. For console-only guests without OAuth, run `./dumbstack-tailscale install --console` on the server instead. On a client, choose **2** to view the connection steps. Sign in to Tailscale with the server administrator identity and open the printed Serve URL.

Use an unused Ubuntu or Arch Linux amd64 systemd host with KVM and a personal Tailscale login, working MagicDNS, HTTPS enabled and no existing Serve or Funnel configuration. Review Tailscale grants and tag:dumbstack first. If private guest access is enabled, provide a scoped OAuth client for Auth Keys Write and Devices Core Write at the hidden prompts. A password verifier and the OAuth credentials are installed in root-only files. Guest passwords are passed to the guest over standard input and excluded from SQLite, cloud-init and audit events. The guest maintains its own password verifier.

On the fresh host, check the binary against a separately trusted release digest. Run these read-only previews.

```sh
./dumbstack-tailscale dependencies
./dumbstack-tailscale install --plan
```

## Shared host changes

All editions use the [same host commands](../README.md#manage-dumbstack). Review the installation plan before launching setup. Setup proceeds after system authorization and credential entry.

The installer creates dumbstack and dumbstack-helper users, root-owned credentials under /etc/dumbstack, units under /etc/systemd/system and an executable under /opt/dumbstack-managed. Local and Remote use loopback. Private LAN uses the selected LAN address. The agent uses a local socket and has privileged Incus access. The quota service requires root. Installation creates an Incus project and directory pool, private NAT bridge 172.31.255.0/24 and scoped nftables rules. It creates zero VMs. Review existing firewall forwarding, DHCP and DNS rules before approving. Existing firewall defaults remain in force. Unsupported topologies may block guest connectivity. The installation is not transactional. After a partial failure inspect completed steps before retrying. The installer has yet to be exercised on a fresh host.

On a **v0.5.0 or later native** installation, during a maintenance window with idle queues, the separately approved `sudo ./MATCHING_INSTALLER update TRUSTED_SHA256` command verifies the supplied digest, replaces the binary, restarts the three application services and attempts binary rollback on failed service checks. It does not migrate unit files or roll back databases. Back up state first.
