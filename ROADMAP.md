# Development plan

Baseline: v0.5.4, Linux amd64, Go 1.27.5, SQLite, systemd and Incus/KVM. The React portal already supports instance search, status filters, serial consoles, snapshots, daily exports, login limits and separate Local, LAN and Tailscale access. The helper owns Incus access. Keep these boundaries across all releases.

1. **v0.6 reliability**. Version and back up both databases first. Persist VM jobs, serialize conflicting requests, expose progress and reconcile interrupted work. Then harden installation preflight, inventory and rollback, expand redacted diagnostics, add independent sessions and certificate renewal. Gate release on CI and disposable KVM testing.
2. **v0.7 networking**. Inventory existing NAT and Tailscale connections before adding isolated networks, Ethernet bridges, DHCP reservations, firewall rules, scoped forwarding and topology. Require an isolation test for each change.
3. **v0.8 automation and recovery**. Reviewable guest templates and cloud-init, tags, bulk controls, startup policy, complete volume-aware exports, remote destinations, retention, verified restores, historical metrics, notifications, scoped API and CLI. Keep root-only exports clearly labeled.
4. **v0.9 multi-host**. Register and revoke authenticated agents, add per-host inventories, dry-run provisioning and verified offline moves. Preserve the source VM.
5. **v1.0**. Validate upgrade and disaster recovery, review privileges, roles, authentication and audit coverage. Publish compatibility results and signed release procedures.

For each phase update user guides, migration notes, contribution and security guidance. Test Ubuntu 22.04 and 24.04 LTS and Arch across all three editions with real KVM. Exercise installation, console, networking, snapshots, backup restoration, upgrades and removal. Include disk exhaustion, interrupted jobs, network failures and corrupt archives. Mock tests alone cannot establish compatibility.
