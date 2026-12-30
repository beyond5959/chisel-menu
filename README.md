<p align="right">
  <strong>English</strong> · <a href="./README.zh-CN.md">简体中文</a>
</p>

<h1 align="center">
  <img src="./docs/app-icon.png" width="88" alt=""><br>
  Chisel Menu
</h1>

<p align="center">
  <img src="https://img.shields.io/badge/Platform-macOS-black.svg" alt="macOS platform">
  <a href="./LICENSE"><img src="https://img.shields.io/badge/License-MIT-blue.svg" alt="MIT License"></a>
</p>

<p align="center">
  <strong>Access remote services as if they were running on your Mac.</strong><br>
  Create and manage <a href="https://github.com/jpillora/chisel">Chisel</a> tunnels from the macOS menu bar.
</p>

<p align="center">
  <strong><a href="https://github.com/beyond5959/chisel-menu/releases/latest">Download for macOS</a></strong>
</p>

<p align="center">
  <a href="./docs/screenshots/menu-en.png"><img src="./docs/screenshots/menu-en.png" width="448" alt="The menu bar panel shows Dev Stack and Web Preview connected and Local Proxy stopped."></a>
</p>

## Highlights

- **Menu bar controls** · Connect, disconnect and check latency.
- **Multiple forwarding rules** · Connect a web app and its API through one tunnel.
- **[Server setup](#set-up-a-chisel-server)** · Deploy with systemd, Docker or Docker Compose.
- **Automatic connections** · Connect at login and retry if the connection drops.

## Quick start

### Install

Requires macOS 14 or later. The DMG is for Macs with Apple silicon.

1. Download and open the [Chisel Menu DMG](https://github.com/beyond5959/chisel-menu/releases/latest). Drag Chisel Menu to Applications.
2. On the [Chisel client release page](https://github.com/jpillora/chisel/releases/latest), download the file ending in `darwin_arm64.gz`. Rename the extracted file to `chisel`, then run these commands from its folder in Terminal.

   ```sh
   mkdir -p ~/.local/bin
   install -m 755 ./chisel \
     ~/.local/bin/chisel
   ```

### Create your first tunnel

1. Open Chisel Menu, click the chain-link icon in the menu bar and choose **Add Tunnel**.
2. In **Connection**, name the tunnel **Dev Stack**. Enter your Chisel server URL (e.g. `https://tunnel.example.com`) and any required credentials.
3. In **Forwarding rules**, use these settings for a web app running at `127.0.0.1:9000` on your server.

| Setting | Example |
| --- | --- |
| Protocol or Mode | TCP |
| Direction | Mac → Server |
| Target on server side | `127.0.0.1` |
| Target Port | `9000` |
| Listening Port | `9000` (default) |

Click **Save and Connect**. When the status reads **Connected**, open `http://127.0.0.1:9000` in your Mac’s browser to see the remote web app.

### Add another forwarding rule

If your server also allows UDP port `9001`, add it to the same tunnel.

1. Next to **Dev Stack**, choose **… → Edit Tunnel**, then **Forwarding rules → Add Rule**.
2. Select UDP, set **Target Port** to `9001` and click **Save Changes**.
3. Once connected, click **Forwarding rules (2)** in the menu bar panel to copy each service’s address.

<details>
<summary>View connection and rule screenshots</summary>

<p align="center">
  <a href="./docs/screenshots/add-tunnel-en.png"><img src="./docs/screenshots/add-tunnel-en.png" width="48%" alt="Connection settings and Chisel server URL for Dev Stack"></a>
  <a href="./docs/screenshots/forwarding-rules-en.png"><img src="./docs/screenshots/forwarding-rules-en.png" width="48%" alt="One tunnel with rules for TCP port 9000 and UDP port 9001"></a>
</p>

</details>

## Set up a Chisel server

Starting with a new Linux server? Configure all your forwarding rules in **Add Tunnel** first. Chisel Menu uses them to generate the setup command.

1. Return to **Connection**, click **Set Up Server…** and choose Linux (systemd), Docker or Docker Compose.
2. Click **Copy Command** and run it in an SSH session on the server.
3. Copy the entire output line starting with `CHISEL1:`. Click **Paste Result** in Chisel Menu to fill in the username, password and server fingerprint.
4. Enter the Chisel server URL your Mac can reach and click **Save and Connect**.

**Keep the result private. It contains the password.**

<details>
<summary>View the Docker Compose setup screenshot</summary>

<p align="center">
  <a href="./docs/screenshots/server-setup-en.png"><img src="./docs/screenshots/server-setup-en.png" width="570" alt="Docker Compose deployment with two forwarding rules to review"></a>
</p>

</details>

## More features

| Category | Features |
| --- | --- |
| Forwarding | Forward and reverse TCP and UDP, foreground `stdio` |
| SOCKS5 | TCP connections and UDP ASSOCIATE |
| Network | IPv4, IPv6, upstream proxies, custom headers |
| Security | SNI, mutual TLS, server fingerprints |
| Management | Live logs, connection statistics, app updates |
| Interface | English and Simplified Chinese, light, dark or system appearance · [Settings screenshot](./docs/screenshots/settings-en.png) |

## FAQ

<details>
<summary>What if the port is already in use on my Mac?</summary>

Turn on **Use a Different Listening Port** and choose a free port such as `19000`. Keep the target port at `9000` and open `http://127.0.0.1:19000` on your Mac.

</details>

<details>
<summary>Do I need a username, password and server fingerprint?</summary>

Leave the username and password blank if the server doesn’t use authentication. HTTP and WS connections require a server fingerprint by default. Get it from the Chisel server’s trusted startup logs.

</details>

## Build from source

Install Xcode Command Line Tools and run `./build.sh` from the project root. Drag the resulting `.build/ChiselMenu.app` to Applications.
