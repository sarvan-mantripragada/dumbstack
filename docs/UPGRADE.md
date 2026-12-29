# Schema 1 upgrade rehearsal

This guide covers v0.6.0. Use disposable copies on a Linux test host. Real-host upgrades have not been validated.

## Before upgrading

1. Finish active VM jobs. Record the installed version, edition, service units, Incus inventory, network policy and storage locations.
2. Preserve the matching executable, configuration and both service state directories using a consistent offline backup. Keep credentials private. Include all attached storage separately. A database backup contains no VM disk data.
3. Leave room for an additional copy of each database, SQLite journals and the staged executable. Use the [edition-specific update procedure](../README.md#upgrade) only after the target release has passed host validation.

## Database changes

Each service checks its own database. The portal uses /var/lib/dumbstack/cloud.db and the helper uses /var/lib/dumbstack-helper/cloud.db. Fresh databases start at schema 1. Recognized unversioned tables are checked with SQLite quick_check and copied with VACUUM INTO beside the original as cloud.db.before-v1- followed by a random suffix. Backups are private to the service user. On backup failure an incomplete file may remain. Verify it independently before use.

The schema and database role are committed together. The helper adds a host identity and job history. Newer versions, mismatched roles and unrecognized layouts block startup. Keep all files on failure. Check space, directory permissions, service logs and the installed edition. Never edit user_version to force startup.

## v0.4.1 and earlier

Keep the old application running on its original host. Its installation layout is unsupported by the native updater. A matching table layout alone does not establish compatible Incus ownership, storage paths, network guards, systemd units or credentials. Rehearse migration on an isolated clone with networking disabled, inventory both service databases and every disk, and compare ownership and backup records before any cutover. Do not point a new installation at live legacy storage.

## Interrupted operations

Open Activity and expand Operation history on the selected host. Cancel is available only before a power request starts. Check power state asks Incus to verify ownership and current state without issuing another VM operation. A running VM cannot establish whether a restart happened. That case records an unverified outcome. Inspect the guest before requesting any new action.

Other interrupted operations remain for manual inspection. Compare the VM identity, disk and snapshot inventory, enrollment and backups before deciding on recovery. Never repeat an interrupted deletion or restore based only on the displayed progress. Guest passwords and request bodies are not retained for replay.

## Recovery and diagnostics

On the affected Linux host run `dumbstack doctor --json` and review the output locally. The command uploads nothing. Permission failures can prevent individual checks. Guard chain presence does not verify rule contents. Archive size checks do not verify file hashes or recoverability.

Binary rollback does not revert SQLite, configuration or Incus changes. If recovery is necessary, isolate the affected services, preserve the failed state, verify the backups and rehearse restoring matching databases, configuration, disks and executable together on a separate host. Do not overwrite the originals.
