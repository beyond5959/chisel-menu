<p align="right">
  <a href="./README.md">English</a> · <strong>简体中文</strong>
</p>

<h1 align="center">
  <img src="./docs/app-icon.png" width="88" alt=""><br>
  Chisel Menu
</h1>

<p align="center">
  <img src="https://img.shields.io/badge/Platform-macOS-black.svg" alt="macOS 平台">
  <a href="./LICENSE"><img src="https://img.shields.io/badge/License-MIT-blue.svg" alt="MIT 许可证"></a>
</p>

<p align="center">
  <strong>像访问本地服务一样访问远程服务。</strong><br>
  在 macOS 菜单栏里创建和管理 <a href="https://github.com/jpillora/chisel">Chisel</a> 隧道，无需手写转发命令。
</p>

<p align="center">
  <strong><a href="https://github.com/beyond5959/chisel-menu/releases/latest">下载 macOS 应用</a></strong>
</p>

<p align="center">
  <a href="./docs/screenshots/menu-zh-CN.png"><img src="./docs/screenshots/menu-zh-CN.png" width="406" alt="菜单栏面板中，开发环境和网页预览已连接，本地代理已停止。"></a>
</p>

## 功能亮点

- **菜单栏管理** · 一键连接或断开，随时查看延迟。
- **多条转发规则** · 多个服务共用一条隧道。
- **[一键配置服务器](#一键配置服务器)** · 支持 Linux 原生、Docker 和 Docker Compose。
- **自动连接** · 登录时连接，断线后重试。

## 快速开始

### 安装

需要 macOS 14 或更高版本。DMG 安装包适用于搭载 Apple 芯片的 Mac。

1. 下载并打开 [Chisel Menu 的 DMG 安装包](https://github.com/beyond5959/chisel-menu/releases/latest)，将 Chisel Menu 拖入「应用程序」。
2. 在 [Chisel 客户端发布页](https://github.com/jpillora/chisel/releases/latest) 下载以 `darwin_arm64.gz` 结尾的文件。解压后将文件重命名为 `chisel`，在该目录打开终端并运行以下命令。

   ```sh
   mkdir -p ~/.local/bin
   install -m 755 ./chisel \
     ~/.local/bin/chisel
   ```

### 创建第一条隧道

1. 打开 Chisel Menu，点击菜单栏的链环图标，选择 **添加隧道**。
2. 在 **连接** 中将隧道命名为「开发环境」，填写你的 Chisel 服务地址（如 `https://tunnel.example.com`）和所需的认证信息。
3. 假设服务器上的网页服务监听 `127.0.0.1:9000`，在 **转发规则** 中按下表设置。

| 设置项 | 示例值 |
| --- | --- |
| 协议或模式 | TCP |
| 转发方向 | Mac → 服务器 |
| 服务器侧目标地址 | `127.0.0.1` |
| 目标端口 | `9000` |
| 监听端口 | `9000`（默认） |

点击 **保存并连接**。看到「已连接」后，在 Mac 的浏览器中打开 `http://127.0.0.1:9000` 即可访问远程网页。

### 添加更多转发规则

假设服务器还允许访问 UDP 端口 `9001`，可以直接添加第二条规则。

1. 在「开发环境」旁点击 **… → 编辑隧道**，选择 **转发规则 → 添加规则**。
2. 选择 UDP，将目标端口设为 `9001`，点击 **保存更改**。
3. 连接后，点击菜单栏面板中的 **转发规则（2）**，即可分别复制两个服务的地址。

<details>
<summary>查看「连接」和「转发规则」截图</summary>

<p align="center">
  <a href="./docs/screenshots/add-tunnel-zh-CN.png"><img src="./docs/screenshots/add-tunnel-zh-CN.png" width="48%" alt="开发环境的连接设置和 Chisel 服务地址"></a>
  <a href="./docs/screenshots/forwarding-rules-zh-CN.png"><img src="./docs/screenshots/forwarding-rules-zh-CN.png" width="48%" alt="同一条隧道中的 TCP 9000 和 UDP 9001 两条规则"></a>
</p>

</details>

## 一键配置服务器

还没有 Chisel 服务器？先在 **添加隧道** 中配好所有转发规则，应用会根据规则生成部署命令。

1. 回到 **连接**，点击 **一键配置服务器…**，选择 Linux 原生、Docker 或 Docker Compose。
2. 点击 **复制配置命令**，在服务器的 SSH 终端中执行。
3. 复制输出中以 `CHISEL1:` 开头的整行，回到应用点击 **粘贴配置结果**，自动填入用户名、密码和服务端指纹。
4. 填写 Mac 能访问的 Chisel 服务地址，点击 **保存并连接**。

**配置结果包含密码，请勿分享。**

<details>
<summary>查看 Docker Compose 配置截图</summary>

<p align="center">
  <a href="./docs/screenshots/server-setup-zh-CN.png"><img src="./docs/screenshots/server-setup-zh-CN.png" width="570" alt="一键配置服务器，使用 Docker Compose 部署并核对两条转发规则"></a>
</p>

</details>

## 更多功能

| 类别 | 支持的功能 |
| --- | --- |
| 转发 | TCP 和 UDP 正向、反向转发，`stdio` 前台运行 |
| SOCKS5 | TCP 连接、UDP ASSOCIATE |
| 网络 | IPv4、IPv6、上游代理、自定义请求头 |
| 安全 | SNI、双向 TLS、服务端指纹 |
| 管理 | 实时日志、连接统计、应用更新 |
| 界面 | 中英文切换、跟随系统、浅色和深色 · [设置截图](./docs/screenshots/settings-zh-CN.png) |

## 常见问题

<details>
<summary>Mac 上的端口已被占用怎么办？</summary>

在转发规则中开启 **自定义监听端口**，选择空闲端口（如 `19000`）。目标端口仍为 `9000`，Mac 上改用 `http://127.0.0.1:19000`。

</details>

<details>
<summary>用户名、密码和服务端指纹都要填吗？</summary>

服务器未启用认证时，用户名和密码可留空。使用 HTTP 或 WS 连接时，默认需要填写服务端指纹，可从可信的 Chisel 服务器启动日志中获取。

</details>

## 从源码构建

安装 Xcode 命令行工具后，在项目根目录运行 `./build.sh`，将生成的 `.build/ChiselMenu.app` 拖入「应用程序」。
