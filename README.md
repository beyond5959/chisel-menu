# Chisel Menu

[![MIT License](https://img.shields.io/badge/License-MIT-blue.svg)](./LICENSE)

**English** | [简体中文](./README.zh-CN.md)

Chisel Menu lets you access a remote TCP service through a local address on your Mac. Set up a tunnel once, then connect, disconnect, or copy its address from the macOS menu bar.

<p align="center">
  <a href="./docs/screenshots/menu-en.png"><img src="./docs/screenshots/menu-en.png" width="35%" align="middle" alt="Chisel Menu with two connected tunnels and one stopped tunnel"></a>
  <a href="./docs/screenshots/add-tunnel-en.png"><img src="./docs/screenshots/add-tunnel-en.png" width="36%" align="middle" alt="The Add Tunnel sheet open over Manage Tunnels, with TCP Demo forwarding port 9000"></a>
  <a href="./docs/screenshots/server-setup-en.png"><img src="./docs/screenshots/server-setup-en.png" width="24%" align="middle" alt="Set Up Chisel Server with Docker Compose selected and remote service port 9000"></a>
</p>

<details>
<summary>Install Chisel Menu on your Mac</summary>

**[Download Chisel Menu v1.7.5 (DMG)](https://github.com/beyond5959/chisel-menu/releases/download/v1.7.5/ChiselMenu-1.7.5-macOS-arm64.dmg)** · [Latest release](https://github.com/beyond5959/chisel-menu/releases/latest)

**Apple Silicon (arm64) only.** Requires macOS 14 or later.

Open the DMG and drag `ChiselMenu.app` to **Applications**. Install the [Chisel client](https://github.com/jpillora/chisel/releases) at `~/.local/bin/chisel` before connecting your first tunnel. The DMG includes instructions in `Start Here.html`.

If you have the source code, follow the [build instructions](#build-from-source).

In **Settings → Software Update**, click **Check for Updates**. If an update is available, click **Update Now**. Chisel Menu downloads and verifies the installer, then reopens automatically. Your saved tunnels, credentials, and active connections stay in place.

</details>

## Connect to a remote service

Suppose a TCP service runs on port `9000` on your Chisel server. By default, your Mac uses the same port.

1. Click the chain-link icon in the menu bar and choose **Add Tunnel**.
2. Fill in the three fields using your own server URL and service port.

   | Field | Example |
   | --- | --- |
   | Name | `TCP Demo` |
   | Server URL | `https://tunnel.example.com` |
   | Remote Service Port | `9000` |

3. Enter your Chisel credentials and server fingerprint if required. Click **Save and Connect**.
4. When the tunnel shows **Connected**, click `127.0.0.1:9000` to copy it. Paste that address into the app you use to access the service.

**Port already in use?** Turn on **Use a Custom Local Port** and choose a free port, such as `19000`. Connect to `127.0.0.1:19000` on your Mac. The remote service stays on port `9000`.

<details>
<summary>Set up Chisel on a new Linux server</summary>

1. In **Add Tunnel**, open **Set Up Server…**. Choose **Linux (systemd)**, **Docker**, or **Docker Compose** and confirm the remote service port. Both Docker options use the Linux host network so Chisel can reach services on `127.0.0.1` on the host.
2. Click **Copy Command** and run the command on the Linux server.
3. Copy the entire line starting with `CHISEL1:` and click **Paste Result** in Chisel Menu. This fills in the credentials and fingerprint. **Keep the line private. It contains the password.**
4. Enter a tunnel name and the server URL your Mac can reach, then click **Save and Connect**.

</details>

## Manage your tunnels

Open **Settings → Manage Tunnels** to see your local addresses. Add, edit, or delete a tunnel, or open its details or log in a sheet. When you finish or cancel, the list stays where you left it.

<p align="center">
  <a href="./docs/screenshots/settings-en.png"><img src="./docs/screenshots/settings-en.png" width="560" alt="Chisel Menu v1.7.5 settings with three sample tunnels and their local addresses"></a>
</p>

- **Stop a tunnel** by clicking **Disconnect**. Quitting Chisel Menu leaves active tunnels running.
- **Connect automatically** by turning on **Connect at Login** for the tunnels you use regularly.
- **Edit, duplicate, or delete** a tunnel from its **…** menu. If a connection fails, choose **View Log…** there.

## Build from source

Use macOS 14 or later with Xcode Command Line Tools. If the tools are missing, run `xcode-select --install` and finish the installation first.

From the project root, run the build script.

```sh
./build.sh
```

The script compiles the Swift code for your Mac’s architecture, bundles the icon and language resources, then signs and verifies `.build/ChiselMenu.app` for local use.

To run the optional Swift and Python tests, use `./build.sh test`.

### Install and launch

For a first installation, copy the app to your Applications folder and open it.

```sh
mkdir -p "$HOME/Applications"
ditto .build/ChiselMenu.app "$HOME/Applications/ChiselMenu.app"
open "$HOME/Applications/ChiselMenu.app"
```

Install the [Chisel client](https://github.com/jpillora/chisel/releases) separately at `~/.local/bin/chisel` before connecting a tunnel.
