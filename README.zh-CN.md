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
  在 macOS 菜单栏里管理 <a href="https://github.com/jpillora/chisel">Chisel</a> 隧道。<br>
  一条隧道就能连接多个远程服务，每个服务都有自己的本地地址。
</p>

<p align="center">
  <strong><a href="https://github.com/beyond5959/chisel-menu/releases/latest">下载 macOS 应用</a></strong>
</p>

<p align="center">
  <a href="./docs/screenshots/menu-zh-CN.png"><img src="./docs/screenshots/menu-zh-CN.png" width="406" alt="菜单栏中的三条隧道。开发环境和网页预览已连接，本地代理已停止。"></a>
  <br>
  <a href="./docs/screenshots/add-tunnel-zh-CN.png">添加隧道</a> ·
  <a href="./docs/screenshots/forwarding-rules-zh-CN.png">转发规则</a> ·
  <a href="./docs/screenshots/server-setup-zh-CN.png">配置服务器</a> ·
  <a href="./docs/screenshots/settings-zh-CN.png">设置</a>
</p>

## 安装

需要 macOS 14 或更高版本。DMG 安装包适用于搭载 Apple 芯片的 Mac。

1. 下载并打开 [Chisel Menu 的 DMG 安装包](https://github.com/beyond5959/chisel-menu/releases/latest)，将 Chisel Menu 拖入「应用程序」。
2. 在 [Chisel 客户端发布页](https://github.com/jpillora/chisel/releases/latest) 下载文件名以 `darwin_arm64.gz` 结尾的压缩包。将解压后的文件重命名为 `chisel`，在文件所在目录打开终端，运行以下命令。

   ```sh
   mkdir -p ~/.local/bin
   install -m 755 ./chisel \
     ~/.local/bin/chisel
   ```

## 创建第一条隧道

假设 Chisel 服务器上有个网页服务，监听 `127.0.0.1:9000`。建好隧道后，你就能用 Mac 上的浏览器访问它。

1. 打开 Chisel Menu，点击菜单栏的链环图标，选择 **添加隧道**。
2. 在 **连接** 中填写隧道名称和 Chisel 服务地址（如 `https://tunnel.example.com`），按需填写用户名、密码和服务端指纹。
3. 在 **转发规则** 中选择 **TCP** 和 **Mac → 服务器**，将目标地址设为 `127.0.0.1`，目标端口设为 `9000`。
4. 点击 **保存并连接**。看到「已连接」后，在 Mac 上打开 `http://127.0.0.1:9000`。

**还想访问其他服务？** 保存前点击 **添加规则**，让多个服务共用这条隧道。连接后，点击菜单栏面板里的 **转发规则**，就能复制各个服务的地址。

<details>
<summary>Mac 上的端口已被占用怎么办？</summary>

在转发规则中打开 **自定义监听端口**，选择空闲端口（如 `19000`）。服务器上的目标端口仍为 `9000`，Mac 上改用 `http://127.0.0.1:19000`。

</details>

<details>
<summary>还没有 Chisel 服务器？在 Linux 上一键配置</summary>

1. 添加隧道并配好转发规则，回到 **连接**，点击 **一键配置服务器…**。
2. 选择 Linux 原生、Docker 或 Docker Compose。点击 **复制配置命令**，在新 Linux 服务器的终端中执行。
3. 复制输出中以 `CHISEL1:` 开头的整行，回到应用点击 **粘贴配置结果**。**这一行包含密码，请勿分享。**
4. 填写 Mac 可以访问的 Chisel 服务地址，点击 **保存并连接**。

</details>

## 其他功能

- TCP 和 UDP 正向、反向转发，支持 IPv4 和 IPv6
- SOCKS5 代理、UDP ASSOCIATE 和 `stdio` 前台运行
- 上游代理、自定义请求头、SNI 和双向 TLS
- 登录时自动连接、心跳保活与断线重试
- 连接状态、延迟、实时日志与应用更新
- 中英文界面，外观可跟随系统或固定为浅色、深色

## 从源码构建

安装 Xcode 命令行工具后，在项目根目录运行以下命令。

```sh
./build.sh
```

将生成的 `.build/ChiselMenu.app` 拖入「应用程序」。
