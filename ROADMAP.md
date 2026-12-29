# Development plan

Baseline: v0.6.4, Linux amd64, Go 1.27.5, SQLite, systemd and Incus/KVM. The React portal already supports instance search, status filters, serial consoles, snapshots, daily exports, login limits and separate Local, LAN and Tailscale access. The helper owns Incus access. Keep these boundaries across all releases.

1. **v0.7 provisioning reliability**. Validate cloud image reuse, guest package setup, actionable failures, safe retries and network diagnostics on real hosts. Measure cold and cached deployments. Evaluate prepared images only after demonstrating that guest identities and credentials stay separate.
2. **v0.8 simpler setup**. Unify setup for Local, LAN and Tailscale. Simplify navigation and offer resource presets constrained by available capacity. Keep custom controls available.
3. **v0.9 private services and recovery**. Evaluate file transfers, explicitly authorized private port forwarding, and volume-aware backups with verified restores.
4. **v1.0 stability**. Validate upgrades, rollback and disaster recovery. Review privileges, authentication and audit coverage. Publish compatibility results and signed release procedures.

For each phase update user guides, migration notes, contribution and security guidance. Test Ubuntu 22.04 and 24.04 LTS and Arch across all three editions with real KVM. Exercise installation, console, networking, snapshots, backup restoration, upgrades and removal. Include disk exhaustion, interrupted jobs, network failures and corrupt archives. Mock tests alone cannot establish compatibility.
