# Optional Headscale pairing

Pair a laptop with an existing server on the same private IPv4 LAN. The gateway uses a separate identity and leaves the system Tailscale client login unchanged. Paired devices still need the Dumbstack password.

## Requirements

- **Headscale:** Provide a trusted HTTPS endpoint reachable on and off the LAN. Use a dedicated user and a deny-by-default policy. Allow paired clients to reach the gateway on TCP 18443 and, for SSH, TCP 18222. Check the user's network privileges before issuing keys. Avoid advertising LAN routes.
- **Server:** Run the portal on loopback port 8787. Give a dedicated unprivileged gateway account private access to the configured Headscale CLI. Match `ORIGIN` and `ADMIN_LOGIN` to the portal. Keep the CLI socket private and OAuth secrets out of the gateway.
- **LAN:** Allow mDNS on UDP 5353 and pairing on TCP 19444 only on the selected LAN interface. Never forward the pairing port publicly.

## Pair a laptop

Use the downloaded executable as `./dumbstack` in these examples. Run `ip -brief link` on each device to find its interface.

1. **Server:** As the gateway user, replace the URL and numeric Headscale user ID. Keep this process running. Reuse the same account and home directory after restarts.

   ```sh
   ./dumbstack mesh server https://headscale.example 1
   ```

2. **Server:** In a second terminal under the same account, create a private three-word offer.

   ```sh
   ./dumbstack mesh offer SERVER_INTERFACE
   ```

3. **Laptop:** Start discovery.

   ```sh
   ./dumbstack mesh pair CLIENT_INTERFACE
   ```

4. **Laptop:** Compare the full server fingerprint over a trusted channel. If it matches, type `MATCH` and enter the three words privately.
5. **Server:** Verify the laptop fingerprint before typing `APPROVE`. Stop on any mismatch. LAN discovery alone cannot prevent relays.

Offers expire after five minutes. Enter the words within 90 seconds of establishing TLS. Each offer allows five attempts, limited to three per address. Denial consumes the code. Create a new offer after interruption.

## Connect

On the laptop, keep the terminal open and visit `http://localhost:18443`. Use a private machine and a browser that supports Secure cookies on localhost. The gateway uses mutual TLS over Headscale. To reconnect later, run

```sh
./dumbstack mesh connect
```

Remote access requires both the Headscale endpoint and a direct connection or DERP relay. CGNAT can block inbound IPv4 even with port forwarding. Use reachable IPv6 or a separate coordination host when needed. A relay cannot make Headscale reachable. Configure DNS, TLS, firewall rules and relays separately.

## Forward SSH

On the server, set `DUMBSTACK_VM_IPS` to a comma-separated list of reachable IPv4 addresses assigned to the VMs’ Tailscale clients. **All approved clients share this list.** Remove retired addresses promptly. Leave it empty to disable forwarding.

On the laptop, substitute the guest address and username. Run the first command in one terminal and SSH in another. Verify the guest host key.

```sh
./dumbstack mesh connect VM_TAILSCALE_IP
ssh -o HostKeyAlias=VM_TAILSCALE_IP -p 18222 clouduser@127.0.0.1
```

## Revoke access

On the server, select the device ID and confirm with `REVOKE`.

```sh
./dumbstack mesh devices
./dumbstack mesh revoke DEVICE_ID
```

The gateway checks active sessions every second. It removes a Headscale node only if its hostname and enrollment key ID match. Verify unmatched nodes manually. The separate Tailscale client stays connected.

Keep `dumbstack/client` and `dumbstack/gateway` in each user's private configuration directory. Never copy identity files between devices.
