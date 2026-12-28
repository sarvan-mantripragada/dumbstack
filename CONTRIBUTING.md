# Contributing

Build on a Linux x86-64 development host using the [development instructions](docs/NATIVE.md#build-and-test). Run frontend builds before Go tests because the portal embeds the generated assets. Use temporary databases and fake Incus responses for unit tests. Never include credentials, real guest data or private host configuration in fixtures.

For changes affecting storage or services, state what happens after interruption and how to recover. List the editions tested and distinguish mock tests from real KVM tests. Keep release checksums unchanged until publishing a verified release.
