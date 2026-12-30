<p align="right">
  <strong>English</strong> · <a href="./README.zh-CN.md">简体中文</a>
</p>

<h1 align="center">
  <img src="./docs/app-icon.png" width="88" alt=""><br>
  Chisel Menu
</h1>

<p align="center">
  <img src="https://img.shields.io/badge/Platform-macOS-black.svg" alt="Platform: macOS">
  <a href="./LICENSE"><img src="https://img.shields.io/badge/License-MIT-blue.svg" alt="MIT License"></a>
</p>

<p align="center">
  A macOS menu bar app for <a href="https://github.com/jpillora/chisel">Chisel</a> tunnels.<br>
  Access multiple remote services through one tunnel, each at its own local address.
</p>

<p align="center">
  <strong><a href="https://github.com/beyond5959/chisel-menu/releases/latest">Download for macOS</a></strong>
</p>

<p align="center">
  <a href="./docs/screenshots/menu-en.png"><img src="./docs/screenshots/menu-en.png" width="448" alt="Three tunnels in the menu bar. Dev Stack and Web Preview are connected, and Local Proxy is stopped."></a>
  <br>
  <a href="./docs/screenshots/add-tunnel-en.png">Add Tunnel</a> ·
  <a href="./docs/screenshots/forwarding-rules-en.png">Rules</a> ·
  <a href="./docs/screenshots/server-setup-en.png">Server</a> ·
  <a href="./docs/screenshots/settings-en.png">Settings</a>
</p>

## Install

Requires macOS 14 or later. The DMG is for Macs with Apple silicon.

1. Download and open the [Chisel Menu DMG](https://github.com/beyond5959/chisel-menu/releases/latest). Drag Chisel Menu to Applications.
2. On the [Chisel client release page](https://github.com/jpillora/chisel/releases/latest), download the file ending in `darwin_arm64.gz`. Rename the extracted file to `chisel`, then run these commands from its folder in Terminal.

   ```sh
   mkdir -p ~/.local/bin
   install -m 755 ./chisel \
     ~/.local/bin/chisel
   ```

## Create your first tunnel

Suppose a web app on your Chisel server listens on `127.0.0.1:9000`. This tunnel lets you open it in your Mac’s browser.

1. Open Chisel Menu, click the chain-link icon in the menu bar and choose **Add Tunnel**.
2. In **Connection**, name the tunnel and enter your Chisel server URL (e.g. `https://tunnel.example.com`). Add credentials and the server fingerprint if needed.
3. In **Forwarding rules**, choose **TCP** and **Mac → Server**. Set the target to `127.0.0.1` and **Target Port** to `9000`.
4. Click **Save and Connect**. When the status reads **Connected**, open `http://127.0.0.1:9000` on your Mac.

**Need another service?** Before saving, click **Add Rule** to share the tunnel. Once connected, click **Forwarding rules** in the menu bar panel to copy each service’s address.

<details>
<summary>What if the port is already in use on my Mac?</summary>

Turn on **Use a Different Listening Port** and choose a free port such as `19000`. Keep the server’s target port at `9000` and use `http://127.0.0.1:19000` on your Mac.

</details>

<details>
<summary>Need a Chisel server? Set one up on Linux</summary>

1. Add a tunnel, configure your forwarding rules, then return to **Connection** and click **Set Up Server…**.
2. Choose Linux (systemd), Docker or Docker Compose. Click **Copy Command** and run it in a terminal on a new Linux server.
3. Copy the entire output line starting with `CHISEL1:`, then click **Paste Result** in Chisel Menu. **Keep this line private. It contains the password.**
4. Enter the Chisel server URL your Mac can reach and click **Save and Connect**.

</details>

## More features

- Forward and reverse TCP and UDP tunnels over IPv4 and IPv6
- SOCKS5, UDP ASSOCIATE and foreground `stdio` connections
- Upstream proxies, custom headers, SNI and mutual TLS
- Connect at login, keepalives and automatic retries
- Connection status, latency, live logs and app updates
- English and Simplified Chinese, with system, light and dark appearance options

## Build from source

Install Xcode Command Line Tools, then run this command from the project root.

```sh
./build.sh
```

Drag the resulting `.build/ChiselMenu.app` to Applications.
