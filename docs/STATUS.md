# Project status

Dumbstack is a Linux x86-64 preview. Use a spare host for testing.

## Provisioning reliability on main

These changes are pending live verification and are outside the v0.6.4 release.

- The helper remembers the exact Incus cloud image fingerprint for up to six hours. Before reuse it checks the local image type, architecture, fingerprint and expiry. A missing image, expired pin, failed deployment or helper restart leads to another catalog lookup.
- Only the original image is reused. Each VM still gets its own disk and guest setup. No configured guest is saved as a template. Packages and the Tailscale client can still need internet access.
- Alpine checks installed packages before downloading missing ones. APT and APK failures report a fixed category when recognized. Raw package logs stay inside the guest.
- On the VM host, `dumbstack doctor` compares IPv4 default routes with saved VM adapters when readable. Missing permissions are reported as unavailable. This check cannot prove that live firewall rules, DNS or NAT work. It makes no changes.

## Verified

- Local web interface tests exercise loopback listeners. Adapter tests cover adding a second route and refusing customized guard files.

- Go tests cover resource reservations, guest access, backups and pairing.
- Guest setup tests cover missing packages, skipping APT on prepared Debian and Ubuntu images, and identifying failed setup steps. A live Debian 13 retry on a dual-adapter host is pending.
- Browser tests cover login, VM controls, responsive layouts, local dashboard empty states and failed-instance filtering.
- Retry tests cover prefilled settings, password re-entry, conflicting VMs and duplicate submissions. A live retry on Incus is pending.
- Clipboard tests verify SSH commands and console usernames in the instance list and detail view.
- All three release binaries passed checksum and read-only package checks.
- Loopback tests covered LAN TLS, subnet filtering and device revocation with Headscale 0.29.9.
- Update tests cover edition selection, version checks and checksum rejection.

## Still to verify

- Fresh installs, upgrades, rollback, removal and reinstall on Ubuntu and Arch. Service tests use simulated system commands.
- Wi-Fi and Ethernet failover on a physical host. Route selection and adapter validation have automated tests.
- Physical LAN discovery, firewall isolation, NAT traversal and remote guest enrollment.
- End-to-end VM creation, SSH access and backup recovery on real hosts.

## Compatibility

Hosts on v0.4.1 or earlier need a storage and service migration. Automatic migration and LAN certificate renewal are unavailable.

## Reliability in v0.6.0

- Schema 1 introduces role checks and pre-migration snapshots for the two service databases. Tests use representative unversioned databases.
- The SQLite job queue tracks admission, start, progress and outcomes. A worker keeps request arguments only in memory. Restart interrupts unfinished jobs. Power actions support queued cancellation and ownership-checked reconciliation.
- Activity includes a collapsible operation history with up to 100 entries. Diagnostics support local JSON output. See the [upgrade rehearsal](UPGRADE.md).
- Pending work includes broader recovery actions, installer inventory and interruption handling, full guard verification, certificate renewal, session changes and the real-host test matrix. See the [roadmap](../ROADMAP.md).
