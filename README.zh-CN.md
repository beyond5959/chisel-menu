# Chisel Menu

[English](./README.md) · **简体中文** · [MIT 许可证](./LICENSE)

Chisel Menu 是一款 macOS 菜单栏工具，用来管理 [Chisel](https://github.com/jpillora/chisel) 隧道。你可以通过 Mac 上的本地地址访问远程服务，也可以让多个服务共用一条隧道，在菜单栏里一起连接或断开。

<p align="center">
  <a href="./docs/screenshots/menu-zh-CN.png"><img src="./docs/screenshots/menu-zh-CN.png" width="406" alt="浅色外观的 Chisel Menu 菜单栏面板，显示含两条转发规则的隧道、TCP 连接和已停止的 SOCKS5 代理"></a>
</p>

<p align="center">
  <a href="./docs/screenshots/add-tunnel-zh-CN.png">添加隧道</a> ·
  <a href="./docs/screenshots/forwarding-rules-zh-CN.png">转发规则</a> ·
  <a href="./docs/screenshots/server-setup-zh-CN.png">一键配置服务器</a> ·
  <a href="./docs/screenshots/settings-zh-CN.png">通用设置</a>
</p>

## 安装

需要 macOS 14 或更高版本。

1. 下载 [Chisel 的 macOS 客户端](https://github.com/jpillora/chisel/releases/latest)，解压后将可执行文件放到 `~/.local/bin/chisel`，并确保它有执行权限。
2. 从 [Chisel Menu 发布页](https://github.com/beyond5959/chisel-menu/releases/latest) 下载适用于 Apple Silicon 的 DMG，打开后将 Chisel Menu 拖入「应用程序」。

## 连接远程服务

以访问 Chisel 服务器上监听 `127.0.0.1:9000` 的 TCP 服务为例。

1. 打开 Chisel Menu，点击菜单栏的链环图标，选择「添加隧道」。
2. 填写名称和 Chisel 服务地址（如 `https://tunnel.example.com`），按需填写用户名、密码和服务端指纹。
3. 在「转发规则」中选择 TCP，目标地址保留 `127.0.0.1`，目标端口填 `9000`。要访问更多服务，点击「添加规则」。
4. 点击「保存并连接」。连接成功后，在 Mac 上通过 `127.0.0.1:9000` 访问远程服务。多条规则的地址可在「详情」中分别复制。

如果本地端口已被占用，开启「自定义监听端口」，改用空闲端口（如 `19000`），然后访问 `127.0.0.1:19000`。

### 还没有 Chisel 服务器？

配好转发规则后，回到「连接」页，点击「一键配置服务器…」，选择 Linux 原生、Docker 或 Docker Compose。

1. 点击「复制配置命令」，在新 Linux 服务器的终端执行。
2. 复制输出中以 `CHISEL1:` 开头的完整一行，回到应用点击「粘贴配置结果」。**这行内容包含密码，请勿分享。**
3. 填写 Mac 可访问的 Chisel 服务地址，点击「保存并连接」。

## 其他功能

- TCP 和 UDP 正向、反向转发，支持 IPv4 和 IPv6
- SOCKS5 代理、UDP ASSOCIATE 和 `stdio` 前台运行
- 上游代理、自定义请求头、SNI 和双向 TLS
- 登录自动连接、心跳与断线重试
- 连接状态、延迟、日志和应用更新

## 从源码构建

安装 Xcode 命令行工具后，在项目根目录运行以下命令。

```sh
./build.sh
```

构建完成后，将 `.build/ChiselMenu.app` 拖入「应用程序」。
