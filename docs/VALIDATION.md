# Release validation

Run each test on a disposable x86-64 host with real KVM. Do not use a host with unrelated workloads. Keep an independent console and a known-good recovery path. Record the exact kernel, CPU, package, firmware and release versions.

| Host | Local | Private LAN | Tailscale |
| --- | --- | --- | --- |
| Ubuntu 22.04 LTS | Pending | Pending | Pending |
| Ubuntu 24.04 LTS | Pending | Pending | Pending |
| Arch Linux | Pending | Pending | Pending |

## Test sequence for each cell

1. Verify the release checksum on the test host. Review the package plan and availability of Incus, QEMU, UEFI firmware, SPICE and cloud-init image support. Record unsupported combinations instead of skipping checks.
2. Record unrelated services, networks, firewall tables and Incus resources before setup. Test invalid architecture, missing KVM, low space, conflicting ports and overlapping subnets on separate fixtures. Confirm preflight failures preserve existing data.
3. Install on the host. Check service ownership, permissions, socket access and diagnostics. Verify the VM service is reachable only from the intended trust boundary. Confirm Local uses loopback, LAN enforces its subnet and certificate, and Tailscale requires the configured identity.
4. Create a test VM from each supported image. Check guest commissioning, console, reboot, DNS, outbound traffic and isolation. Check SSH only when enabled. Confirm no guest secrets appear in logs or job records.
5. Submit simultaneous conflicting actions. Cancel an unclaimed power request and verify no host command ran. Interrupt the helper before and after dispatch on separate test runs. Compare the operation history with Incus. Confirm destructive actions never replay.
6. Stop a disposable VM, snapshot it, export it and verify restoration on a separate target using test files and hashes. Corrupt a copy and confirm rejection. Record attached disks separately. Simulate loss of the backup destination.
7. Test a failed setup, reboot, online and offline updates, failed update, uninstall and reinstall. Compare service state, backups, VM identity and unrelated resources with the baseline. Check that unsupported schemas remain untouched.
8. Perform a recovery rehearsal from known-good backups. Retain only redacted evidence. Mark each cell with the release and evidence location after review.

## Provisioning checks for the next release

On a disposable VM host, repeat the following for Ubuntu, Debian and Alpine. Keep all existing security checks enabled.

1. Create two guests from the same OS. Record elapsed time from submission to Ready, the source fingerprint and whether the second creation required remote catalog access. Compare SSH host key fingerprints and machine identities for uniqueness without recording private data.
2. Repeat after removing the cached base image on the test host and after restarting the helper. Confirm the remote alias is checked again. Check that a catalog failure never selects an unrelated local image.
3. Test unavailable DNS, an unreachable mirror and low guest disk space. Verify that logs contain no raw package output, that cleanup preserves unrelated machines and that retry requests fresh credentials.
4. Switch between Ethernet, Wi-Fi and both. Compare the doctor report with configured adapters, then independently test guest egress and isolation. Record any mismatch without automatically changing firewall rules.

## Release checks

Keep the stable manifest unchanged until the candidate passes the relevant host matrix. Build all editions, recompute SHA-256 after downloading each published artifact and compare with the reviewed manifest. Checksums obtained from the same source do not provide independent publisher authentication.

For signed releases, evaluate a detached signature over a versioned manifest using a separately distributed public key, or identity-bound verification using the repository release workflow. Require verification before executing an artifact. Test key rotation, revoked credentials, wrong edition, rollback and offline verification before enabling either policy. Signature enforcement is pending.
