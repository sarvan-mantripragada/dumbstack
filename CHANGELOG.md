# Changelog

## v0.6.0 · December 28, 2026

- Add a host-local operation journal, power request cancellation and read-only power state checks.
- Back up recognized SQLite databases before upgrading them to schema 1.
- Report local diagnostics in JSON and check disk space before staging an executable.
- Restore Copy credentials for console-only VMs.

See the [upgrade rehearsal](docs/UPGRADE.md) and [validation matrix](docs/VALIDATION.md). Real-host validation is pending. Rehearse upgrades on disposable copies first.

## Published releases

See [GitHub releases](https://github.com/sarvan-mantripragada/dumbstack/releases) for version-specific artifacts and release notes.
