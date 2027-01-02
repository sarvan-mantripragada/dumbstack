# Changelog

## [v0.6.6-rc.1](https://github.com/sarvan-mantripragada/dumbstack/releases/tag/v0.6.6-rc.1) · Preview

New Local installs use a single foreground executable. All editions add separate options to remove settings or erase local VM data. Instance charts round long readings. Test on a spare host while live removal checks are pending. [Review removal options](https://github.com/sarvan-mantripragada/dumbstack/blob/v0.6.6-rc.1/INSTALL.md#removal).

## v0.6.4 · December 29, 2026

Use **Try again** on a failed instance after cleanup finishes. Review the previous settings, re-enter the password or confirm an available SSH key, and submit a new deployment. Failed clones, restores and operations needing manual review are excluded.

## v0.6.3 · December 29, 2026

Removed Instance updates from the dashboard and Operations from the sidebar. Expand Operation history in Activity to review requests, cancel queued power actions or check interrupted operations. Existing Operations links still work.

## v0.6.2 · December 29, 2026

Debian and Ubuntu guests now skip APT when the required packages are installed. Otherwise, setup downloads only missing packages and their dependencies over IPv4. Separate progress steps identify package, serial console, SSH and Tailscale failures. Alpine setup also reports more specific steps.

## v0.6.1 · December 29, 2026

- Redesign the seven main app pages with compact resource charts, instance updates and responsive navigation.
- Filter failed instances, review activity by machine and copy the portal address from Settings.
- Keep existing VM, authentication and backup behavior.

## v0.6.0 · December 28, 2026

- Add a host-local operation journal, power request cancellation and read-only power state checks.
- Back up recognized SQLite databases before upgrading them to schema 1.
- Report local diagnostics in JSON and check disk space before staging an executable.
- Restore Copy credentials for console-only VMs.

See the [upgrade rehearsal](docs/UPGRADE.md) and [validation matrix](docs/VALIDATION.md). Real-host validation is pending. Rehearse upgrades on disposable copies first.

## Published releases

See [GitHub releases](https://github.com/sarvan-mantripragada/dumbstack/releases) for version-specific artifacts and release notes.
