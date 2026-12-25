# Project status

**Linux amd64 preview**

- v0.5.1 updates one terminal line during host setup. Password prompts, errors and the final connection details remain visible.

- Copy SSH credentials copies the SSH command from the instance list or details without storing passwords.

- The application binary embeds the production frontend, portal, VM worker, CPU quota manager and interactive setup wizard.
- The optional pairing commands use mDNS, certificate verification, one-use codes and independent Tailscale identities. A separate Headscale deployment is required.
- Local tests cover the Go API, VM resource reservations, guest access modes, backup safeguards, pairing limits and browser interactions.
- A loopback integration test with Headscale 0.29.9 enrolled two devices and verified that revoking a device closed its encrypted connection.

- All three dependency plans were verified on Arch. Offline tests cover Tailscale package selection and checksum failures. Privileged package installation remains untested.

## Remaining validation

- Fresh installation and rollback on clean Ubuntu and Arch hosts.
- Real LAN discovery and remote access behind different NAT configurations.
- Full guest lifecycle, backup recovery and SSH forwarding on disposable VMs.
- Migration of existing installations with live workloads.

### Local-only preview 2

- Local administrator sessions on localhost:8788, local VM console, no mesh dependencies. The separate Tailscale path checks the exact host identity before installing packages.
- Go tests, browser suite and Chromium login/logout against the packaged loopback portal passed. No live host installation, firewall validation or VM boot performed. Fresh-host acceptance testing remains pending.
- Existing managed paths are protected. The read-only doctor command reports KVM and installation markers. No automatic migration.

## Three-mode installer

Local, Private LAN and Remote are available for fresh hosts. T2 supports a single private IPv4 subnet with a pinned self-signed certificate. T3 uses existing Tailscale Serve integration with optional guest enrollment. Fresh privileged installs, real LAN firewall tests, end-to-end remote enrollment, certificate rotation and topology migration remain unverified or pending.
All 23 Go tests and browser checks passed. Verified LAN TLS and subnet filtering using isolated loopback sockets.

## Separate installers · v0.3.0

Local starts directly. LAN and Tailscale ask for the device role once. Client guidance makes no host changes. The Go suite and client terminal checks passed. Fresh privileged setup and live VM access remain pending.

## v0.3.1 · Local setup

Local setup skips typed setup confirmations and asks for a website password. Frontend build, Go tests and the read-only installation plan passed. Fresh privileged installation is pending.

## v0.3.2 · Local application removal

Fresh Local installs create the command link. Removal preserves the Incus guard, VMs and application data. Temporary filesystem tests passed with simulated systemd commands. Live privileged removal and reinstalling over retained data remain unverified.

## v0.4.0 · Host management

All editions provide status, start, stop, restart and app-only uninstall. Tests cover each edition using simulated service commands and temporary files. Live systemd and Tailscale Serve changes still need fresh-host validation.

## v0.4.1 · Reinstall

Matching native installations and retained app-only removals offer reinstall or exit. Tests cover all editions, console-only access, modified units, preserved state and simulated startup failures. Live privileged reinstall remains pending.

## v0.5.0 · Dumbstack service and storage names

All editions use Dumbstack paths, service accounts, Incus resources, environment variables and guest markers. Tailscale guest enrollment uses `tag:dumbstack`. Hosts through v0.4.1 require migration before upgrading. Fresh privileged installation and migration testing remain pending.
