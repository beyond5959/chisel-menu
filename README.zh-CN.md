# Chisel Menu

[![MIT 许可证](https://img.shields.io/badge/License-MIT-blue.svg)](./LICENSE)

[English](./README.md) | **简体中文**

Chisel Menu 是一款 macOS 菜单栏工具，让你通过 Mac 上的本地地址访问远程 TCP 服务。隧道只需配置一次，之后就能在菜单栏里连接、断开或复制地址。

<p align="center">
  <a href="./docs/screenshots/menu-zh-CN.png"><img src="./docs/screenshots/menu-zh-CN.png" width="33%" align="middle" alt="Chisel Menu 菜单栏面板，显示两条已连接和一条已停止的隧道"></a>
  <a href="./docs/screenshots/add-tunnel-zh-CN.png"><img src="./docs/screenshots/add-tunnel-zh-CN.png" width="37%" align="middle" alt="在「隧道管理」上方打开的「添加隧道」弹窗，示例隧道 TCP Demo 转发端口 9000"></a>
  <a href="./docs/screenshots/server-setup-zh-CN.png"><img src="./docs/screenshots/server-setup-zh-CN.png" width="25%" align="middle" alt="一键配置 Chisel 服务器，部署方式选中 Docker Compose，远程服务端口为 9000"></a>
</p>

<details>
<summary>在 Mac 上安装 Chisel Menu</summary>

**[下载 Chisel Menu v1.7.5 安装包（DMG）](https://github.com/beyond5959/chisel-menu/releases/download/v1.7.5/ChiselMenu-1.7.5-macOS-arm64.dmg)** · [最新版本](https://github.com/beyond5959/chisel-menu/releases/latest)

**仅支持 Apple Silicon（arm64）**，需要 macOS 14 或更高版本。

打开 DMG，将 `ChiselMenu.app` 拖入「应用程序」文件夹。首次连接前，请将 [Chisel 客户端](https://github.com/jpillora/chisel/releases) 安装到 `~/.local/bin/chisel`。具体步骤见 DMG 中的 `Start Here.html`。

如果你下载的是源码，请参阅[编译和构建](#编译和构建)。

在「设置 → 软件更新」中点击「检查更新」。发现新版后，点击「立即更新」，Chisel Menu 会自动下载、校验、安装并重新打开。隧道配置和认证信息会保留，现有连接不会中断。

</details>

## 连接远程服务

假设你要访问的 TCP 服务运行在 Chisel 服务器的 `9000` 端口。Mac 默认使用相同的端口。

1. 点击 Mac 菜单栏里的链环图标，选择「添加隧道」。
2. 参照下表填写隧道信息。请将示例中的地址和端口换成实际值。

   | 填写项 | 示例 |
   | --- | --- |
   | 名称 | `TCP Demo` |
   | 服务地址 | `https://tunnel.example.com` |
   | 远程服务端口 | `9000` |

3. 按需填写 Chisel 用户名、密码和服务端指纹，点击「保存并连接」。
4. 看到「已连接」后，点击 `127.0.0.1:9000` 复制本地地址，粘贴到你用来访问该服务的客户端里。

**本地端口已被占用？** 打开「自定义本地端口」，选择一个空闲端口，例如 `19000`。在 Mac 上改用 `127.0.0.1:19000` 访问，远程服务端口仍为 `9000`。

<details>
<summary>在新的 Linux 服务器上配置 Chisel</summary>

1. 在「添加隧道」中点击「一键配置服务器…」，选择「Linux 原生」「Docker」或「Docker Compose」，确认远程服务端口。两种容器部署均使用 Host 网络，可直接访问 Linux 宿主机上监听 `127.0.0.1` 的服务。
2. 点击「复制配置命令」，在 Linux 服务器上执行该命令。
3. 复制输出中以 `CHISEL1:` 开头的完整一行，回到 Chisel Menu 点击「粘贴配置结果」，即可自动填入用户名、密码和指纹。**这行内容包含密码，请勿分享。**
4. 填写隧道名称和 Mac 可以访问的 Chisel 服务地址，点击「保存并连接」。

</details>

## 管理隧道

打开「设置 → 隧道管理」，可以查看每条隧道的本地地址。添加、编辑、删除隧道或查看详情、日志时，会在列表上方打开弹窗。完成或取消后，列表会保留原来的滚动位置。

<p align="center">
  <a href="./docs/screenshots/settings-zh-CN.png"><img src="./docs/screenshots/settings-zh-CN.png" width="560" alt="Chisel Menu v1.7.5 设置窗口，显示三条示例隧道及其本地地址"></a>
</p>

- 想临时停用隧道，点击「断开」。退出 Chisel Menu 后，已连接的隧道仍会运行。
- 对于常用的隧道，可以开启「登录 Mac 时自动连接」。
- 点击隧道旁的「…」可以编辑、复制或删除隧道。连接失败时，在这里选择「查看日志…」。

## 编译和构建

需要 macOS 14 或更高版本和 Xcode 命令行工具。若尚未安装命令行工具，请先运行 `xcode-select --install`，按提示完成安装。

在项目根目录运行构建脚本。

```sh
./build.sh
```

脚本会为当前 Mac 的处理器架构编译 Swift 代码，打包图标和中英文资源，生成 `.build/ChiselMenu.app`，并完成本地签名和校验。

如需单独运行 Swift 和 Python 测试，执行 `./build.sh test`。

### 安装和启动

首次安装时，将应用复制到当前用户的「应用程序」目录并打开。

```sh
mkdir -p "$HOME/Applications"
ditto .build/ChiselMenu.app "$HOME/Applications/ChiselMenu.app"
open "$HOME/Applications/ChiselMenu.app"
```

连接隧道前，请将 [Chisel 客户端](https://github.com/jpillora/chisel/releases) 单独安装到 `~/.local/bin/chisel`。
