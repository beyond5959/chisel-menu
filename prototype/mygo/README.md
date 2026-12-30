# Chisel Menu · MyGo 原型

这个 macOS 菜单栏原型用 MyGo 的原生控件显示面板。Chisel 客户端直接编译进同一个可执行文件，无需安装 `chisel`。原型只连接本机的 Docker 测试服务，不读取正式版的配置或钥匙串。

## 试用

在已启动 Docker 的 Mac 上，从仓库根目录运行以下命令。首次构建需要 Go 和 Xcode 命令行工具。

```sh
./prototype/mygo/demo.sh
```

1. 点击菜单栏的链环 **Go** 图标，选择 **连接**。在面板中切换跟随系统、浅色和深色。再次点击图标或按 Esc 收起面板。
2. 记下后台进程号，点击 **退出应用**。保留演示终端，在另一个终端运行下面的命令。响应会带上本次请求的随机数。

   ```sh
   curl --noproxy '*' "http://127.0.0.1:19090/?nonce=$RANDOM"
   ```

3. 在仓库根目录运行 `open .build/ChiselMenuMyGo.app`，可以看到同一个后台进程。点击 **断开** 释放端口。
4. 在演示终端按 Ctrl+C 停止容器并清理演示隧道。

## 工作方式

- 菜单栏图标打开 MyGo 的原生浮窗。外观默认跟随系统，手动选择在本次应用运行期间有效。
- 点击连接后，`launchd` 用 `--worker` 启动同一个可执行文件。这个任务独立于界面，只在当前登录会话中生效。
- 本机 `127.0.0.1:19090` 经 `127.0.0.1:18765` 转发至容器内的 `127.0.0.1:9000`。只有 Chisel 服务端口映射到本机，测试账户仅可访问回显服务。面板打开时，每三秒用新连接检查回显并显示往返时间。

## 构建与验证

```sh
./prototype/mygo/build.sh       # 仅构建 .build/ChiselMenuMyGo.app
(cd prototype/mygo && go test ./...)
./prototype/mygo/demo.sh test   # 自动启动和清理测试容器
```

端到端测试需要可用的 macOS 图形会话。测试版单独编译 MyGo 自动化插件，检查菜单栏开合、Esc、端口占用、外观切换、退出后的新连接、服务端重启后的恢复、重新接管和断开。截图输出到 `.build/mygo-{system,light,dark}.png`。

如果演示终端异常中断，可重新打开原型点击 **断开**，或运行 `.build/ChiselMenuMyGo.app/Contents/MacOS/ChiselMenuMyGo --stop`。
