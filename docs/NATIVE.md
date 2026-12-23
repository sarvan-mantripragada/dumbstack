# dumbstack native release candidate

The Linux x86-64 executable embeds the React frontend, Go portal, host worker, SQLite driver, quota reconciler, installer and systemd templates. The application services have no Python interpreter or virtual environment dependency. Guests still use distribution cloud-init and shell scripts. Keep distribution dependencies installed.

## Local development on Linux

Run from the repository root with Go matching go.mod, GCC, Node and npm installed.

```sh
(cd web && npm ci)
bash deploy/build-go.sh
go test -race -timeout 120s .
go vet .
(cd web && npm test)
sha256sum -c dist/dumbstack.sha256
dist/dumbstack install --plan
```

The single executable is `dist/dumbstack`. The older portal-only tarball and Python deployment scripts belong to the previous release. Do not use them for a new native installation.

## Fresh host only

Use an unused Ubuntu or Arch Linux amd64 systemd host with KVM and a personal Tailscale login, working MagicDNS, HTTPS enabled and no existing Serve or Funnel configuration. Review Tailscale grants and tag:mynode first. If private guest access is enabled, provide a scoped OAuth client for Auth Keys Write and Devices Core Write at the hidden prompts. A password verifier and the OAuth credentials are installed in root-only files. Guest passwords are passed to the guest over standard input and excluded from SQLite, cloud-init and audit events. The guest maintains its own password verifier.

On the fresh host, check the binary against a separately trusted release digest. Run these read-only previews.

```sh
./dumbstack dependencies
./dumbstack install --plan
```

On the laptop, launch `./dumbstack` as your normal user. The terminal asks where VMs should run and whether new VMs need their own Tailscale connections. For a server, supply its existing SSH alias. After confirmation, the wizard copies the binary to a private temporary directory on that server, verifies the checksum and continues there. The laptop controls the server through its private portal. Both options install one host. Review package installation and host changes separately before accepting.

The host always uses Tailscale Serve. No Headscale server is required. Selecting No skips guest OAuth credentials, guest Tailscale installation and enrollment. Use the authenticated browser console. SSH password access stays disabled in this mode. Outbound guest traffic still works if host networking permits it. Selecting Yes gives each new VM a private identity subject to tailnet policy. Neither option enables public ingress.

The installer creates mynode and mynode-helper users, root-owned credentials under /etc/mynode, units under /etc/systemd/system and an executable under /opt/mynode-managed. The portal listens on loopback through Serve. The agent uses a local socket and has privileged Incus access. The quota service requires root. Installation creates an Incus project and directory pool, private NAT bridge 172.31.255.0/24 and scoped nftables rules. It creates zero VMs. Review existing firewall forwarding, DHCP and DNS rules before approving. Existing firewall defaults remain in force. Unsupported topologies may block guest connectivity. The installation is not transactional. After a partial failure inspect completed steps before retrying. The installer has yet to be exercised on a fresh host.

On an existing **native-only** installation, during a maintenance window with idle queues, the separately approved `sudo ./dumbstack update TRUSTED_SHA256` command verifies the supplied digest, replaces the binary, restarts the three application services and attempts binary rollback on failed service checks. It does not migrate unit files or roll back databases. Back up state first.
