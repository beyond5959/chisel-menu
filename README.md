# Chisel Menu

**English** · [简体中文](./README.zh-CN.md) · [MIT License](./LICENSE)

Chisel Menu manages [Chisel](https://github.com/jpillora/chisel) tunnels from the macOS menu bar. Access remote services through local addresses on your Mac. Group several services in one tunnel to connect or disconnect them together.

<p align="center">
  <a href="./docs/screenshots/menu-en.png"><img src="./docs/screenshots/menu-en.png" width="448" alt="Chisel Menu in light mode with a two-rule tunnel, a TCP connection and a stopped SOCKS5 proxy"></a>
</p>

<p align="center">
  <a href="./docs/screenshots/add-tunnel-en.png">Add Tunnel</a> ·
  <a href="./docs/screenshots/forwarding-rules-en.png">Forwarding Rules</a> ·
  <a href="./docs/screenshots/server-setup-en.png">Server Setup</a> ·
  <a href="./docs/screenshots/settings-en.png">General Settings</a>
</p>

## Install

Requires macOS 14 or later.

1. Download [Chisel for macOS](https://github.com/jpillora/chisel/releases/latest), extract the binary to `~/.local/bin/chisel` and make sure it’s executable.
2. Download the Apple Silicon DMG from the [Chisel Menu release page](https://github.com/beyond5959/chisel-menu/releases/latest). Open it and drag Chisel Menu to Applications.

## Connect to a remote service

Suppose a TCP service listens on `127.0.0.1:9000` on your Chisel server.

1. Open Chisel Menu, click the chain-link icon in the menu bar and choose **Add Tunnel**.
2. Enter a name and your Chisel server URL (e.g. `https://tunnel.example.com`). Add credentials and the server fingerprint if required.
3. Under **Forwarding rules**, select TCP, keep the target address at `127.0.0.1` and set **Target Port** to `9000`. To include another service, click **Add Rule**.
4. Click **Save and Connect**. Once connected, use `127.0.0.1:9000` on your Mac to reach the remote service. For multiple rules, open **Details** to copy each address.

If the local port is busy, enable **Use a Different Listening Port**, choose a free port such as `19000` and connect to `127.0.0.1:19000` instead.

### Need a Chisel server?

After configuring your rules, return to **Connection**, click **Set Up Server…** and choose Linux (systemd), Docker or Docker Compose.

1. Click **Copy Command** and run it in a terminal on a new Linux server.
2. Copy the entire output line starting with `CHISEL1:`, then click **Paste Result** in Chisel Menu. **Keep this line private. It contains the password.**
3. Enter the Chisel server URL your Mac can reach and click **Save and Connect**.

## More features

- Forward and reverse TCP and UDP tunnels over IPv4 and IPv6
- SOCKS5, UDP ASSOCIATE and foreground `stdio` connections
- Upstream proxies, custom headers, SNI and mutual TLS
- Connect at login, keepalives and automatic retries
- Connection status, latency, logs and app updates

## Build from source

Install Xcode Command Line Tools, then run this command from the project root.

```sh
./build.sh
```

Drag `.build/ChiselMenu.app` to Applications.
