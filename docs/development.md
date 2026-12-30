# 开发与测试

在 macOS 上安装 Go，在仓库根目录运行 `./build.sh` 或 `make build`。脚本以 `CGO_ENABLED=0` 编译应用，用系统自带的 `plutil` 和 `codesign` 打包签名。输出文件位于 `.build/ChiselMenu.app`。

`make build` 和 `make dmg` 使用 Go 链接参数 `-s -w` 移除符号表和调试信息。需要调试时可用 `make preview` 保留这些信息。

## 常用命令

| 命令 | 用途 |
| --- | --- |
| `make dmg` | 在干净的临时目录构建应用，使用 LZMA（ULMO）压缩，在 `dist/` 生成 DMG 和对应的 `.sha256` 校验文件 |
| `make preview` | 生成使用独立配置和任务标识的 `.build/ChiselMenuMyGo.app` |
| `make test` | 运行 Go 测试，生成并验证服务器安装脚本 |
| `make client-test` | 用本机回环服务验证内置 Chisel 客户端 |
| `make job-test` | 使用独立应用包验证 launchd、登录策略、在线编辑与重连 |
| `make smoke-test` | 在 macOS 图形会话中用 Docker 验证菜单、外观、退出与恢复 |
| `make relaunch-test` | 启动并关闭带独立标识的应用副本，验证更新后的启动回调 |
| `make fmt` / `make lint` | 格式化代码或检查格式、purego 引用范围并运行 `go vet`。安装 golangci-lint v2 后还会运行额外检查 |

集成测试需要 Python 3。原有的 `./build.sh preview`、`./build.sh test`、`./build.sh client-test` 和 `./build.sh job-test` 仍然可用。

## 项目结构

项目使用一个 Go 模块。[应用入口](../cmd/chisel-menu/main.go) 创建隧道存储和更新服务并传给应用。每条后台隧道由 launchd 启动同一可执行文件的 `--worker` 进程，退出菜单后仍可运行。stdio 规则需在终端使用「复制运行命令」。

| 目录 | 职责 |
| --- | --- |
| [internal/app](../internal/app) | MyGo 原生窗口、Liquid Glass 面板、编辑器和操作队列 |
| [internal/tunnel](../internal/tunnel) | 配置、规则校验、服务器部署脚本、launchd、连接状态及命令行操作 |
| [internal/client](../internal/client) | 解析已校验的客户端参数并运行内置 Chisel |
| [internal/macos](../internal/macos) | 补充 MyGo 未公开的 macOS 能力，封装应用包检查、原子替换和重启验证 |
| [internal/update](../internal/update) | 检查发行版本、校验下载、安装和回滚 |
| [internal/locale](../internal/locale) | 中英文文案、语言选择和插值 |
| [packaging/macos](../packaging/macos) | 应用图标和 Info.plist |
| [test/integration](../test/integration) | 客户端、服务器部署、后台任务及界面测试脚本 |

Go 测试与对应源码放在同一个包中。文案和部署脚本通过 `go:embed` 编入应用。测试命令 [cmd/loopback](../cmd/loopback) 需要 `fixture` 构建标签，[cmd/testserver](../cmd/testserver) 调用 [internal/testserver](../internal/testserver) 启动 Docker 回环服务。只有 `smoke` 测试包启用界面自动化。

## macOS 原生接口

优先使用 MyGo 的公开 API。只有 `internal/macos` 可以直接引用 purego。例如，剪贴板读写由 MyGo 处理，导入凭据前后再用 `NSPasteboard.changeCount` 检查内容是否已被替换。更新时需要取得新版应用的进程句柄，核对身份并确认启动成功后才能退出旧版。

语言和外观沿用原有的 `NSUserDefaults` 键。菜单应用新建的登录项由 MyGo 管理，旧版登录项在用户关闭前继续生效。各条隧道仍由独立的 launchd 任务控制。

## 更新测试

将 `CHISEL_TEST_DMG` 设置为本地发行镜像的绝对路径，在同一目录放置对应的 `.dmg.sha256` 文件，然后运行 `make test`。校验文件中的镜像名应省略目录路径。测试在临时应用副本上验证替换和回滚，并比对更新前后的配置、凭据和登录任务。

## 手动测试

运行 `./scripts/demo.sh`，按终端提示在预览版中创建隧道。Docker 只向 Mac 的回环地址发布测试端口。测试账号只能连接容器内的回显服务。

退出菜单栏应用后，在另一个终端发起新请求。返回内容应包含本次请求的随机数。

```sh
curl --noproxy '*' "http://127.0.0.1:19090/?nonce=$RANDOM"
```

重新打开 `.build/ChiselMenuMyGo.app`，断开并删除测试隧道，然后按 Ctrl+C 停止容器。
