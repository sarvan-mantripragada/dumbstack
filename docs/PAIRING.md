# Dumbstack pairing · Linux amd64 preview

The same executable handles both sides. The new commands run in terminals. The existing install wizard and Tailscale Serve path are independent. No action here starts a guest or changes the system Tailscale login.

## Prerequisites

Use a dedicated Headscale deployment with a trusted HTTPS endpoint reachable by the laptop and server both on and off the LAN. The gateway needs the Headscale CLI configured for local administrative access. Keep the CLI socket private. Plan an explicit deny-by-default Headscale policy permitting only paired clients to reach the gateway on TCP 18443 and optionally 18222. Avoid advertising LAN routes. Review any existing policy before enrolling devices. A Headscale preauth key enrolls the node into the chosen user, whose network privileges apply even outside this application.

The portal must already be running on the server loopback port 8787. Start the gateway under a trusted, dedicated unprivileged account with its own private home. Configure ORIGIN and ADMIN_LOGIN to match the existing portal. Do not copy OAuth secrets into this process. The gateway asserts the configured administrator identity to the local portal for authenticated devices. A separate dashboard password is still required. Approving a device grants the ability to attempt administrator login. This is a single-administrator preview.

Use a shared private IPv4 LAN for discovery. UDP 5353 multicast and TCP 19444 to the chosen LAN interface must be allowed during pairing. Never forward the pairing port publicly. Same-subnet checks, interface binding and a one-hop TTL limit pairing to the local link under normal routing. A malicious relay cannot be ruled out. Always compare fingerprints over a trusted channel.

## Commands after infrastructure approval

On the **server**, run under the dedicated gateway user. Replace the example HTTPS URL and numeric Headscale user ID. This enrolls a separate gateway and must stay running. Reuse the same account and home on restart.

```sh
./dumbstack mesh server https://headscale.example 1
```

On the **server**, in a second private terminal under the same account, start one offer.

```sh
./dumbstack mesh offer SERVER_INTERFACE
```

On the **client laptop**, use your actual LAN interface. To list names first, use the first command.

```sh
ip -brief link
./dumbstack mesh pair CLIENT_INTERFACE
```

Compare the entire displayed server fingerprint with the one on the server. Only if they match, type MATCH and enter the three words in the hidden prompt. On the server, verify the client key fingerprint against the client laptop before typing APPROVE. Denial consumes the code. Offers expire after five minutes. The client has 90 seconds to submit words after establishing TLS. Five attempts per offer and three per address are allowed. An interrupted offer can be replaced by starting a new one. Never paste codes in chat or screenshots.

After enrollment, keep the client terminal open and use http://localhost:18443 on the client laptop. The browser connects over local loopback HTTP. Remote traffic uses mutually authenticated TLS inside the Headscale network. Use a browser supporting Secure cookies on localhost. Avoid shared client machines. The normal portal URL is unchanged. To reconnect from **the client laptop**, run the following without repeating discovery.

```sh
./dumbstack mesh connect
```

For optional SSH forwarding, set DUMBSTACK_VM_IPS in the **server gateway environment** to a comma-separated allowlist of existing VM Tailscale IPv4 addresses reachable from server. Every approved client shares this list. Keep empty to disable. Keep the list current when removing VMs. The VM must still authorize the SSH login. On the **client laptop**, replace the sample address and login with the authorized VM. Run SSH in a second terminal. Verify the guest host key.

```sh
./dumbstack mesh connect VM_TAILSCALE_IP
ssh -o HostKeyAlias=VM_TAILSCALE_IP -p 18222 clouduser@127.0.0.1
```

On the **server**, list approvals. To remove one, replace DEVICE_ID with the selected ID and explicitly confirm REVOKE.

```sh
./dumbstack mesh devices
./dumbstack mesh revoke DEVICE_ID
```

Revocation disables gateway access for that pairing first, checks active connections every second, then removes only a Headscale node with the expected generated hostname and enrollment key ID. If matching fails, verify the node manually in Headscale. Direct Tailscale access outside this gateway is unchanged. Keep the private device data under the user configuration directory in dumbstack/client and dumbstack/gateway secure. Do not copy these directories between devices.

## Reachability

mDNS is only for discovery. Off-site connections need a reachable Headscale control endpoint and working direct connectivity or a reachable DERP relay. An ISP using CGNAT can prevent IPv4 inbound connections even with router port forwarding. Check the router WAN address and ISP configuration before choosing public HTTPS, reachable IPv6, or a separate reachable coordination host. A relay alone cannot make the coordination endpoint reachable. The application does not configure DNS, certificates, firewall policy, port forwarding or a relay automatically.

## Verification limits

Tested with temporary Headscale 0.29.9 on loopback, a private test database and two Go tsnet identities. Physical mDNS, cross-network reachability, the live portal and real guest SSH remain unverified. Headscale itself is a separate service. This preview does not configure it on existing machines.
