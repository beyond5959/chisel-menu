#!/bin/bash
# Start a disposable local demo, or exercise the built UI with "demo.sh test".
set -euo pipefail
cd "$(dirname "$0")/.."
app=.build/ChiselMenuMyGo.app
job="gui/$(id -u)/net.myones.chisel-menu.mygo.demo"
case "${1:-}" in
    test) ./build.sh smoke ;;
    "")
        if launchctl print "$job" >/dev/null 2>&1; then
            echo "请先在 MyGo 原型中断开已有的测试隧道。" >&2
            exit 1
        fi
        ./build.sh preview ;;
    *) echo "Usage: $0 [test]" >&2; exit 2 ;;
esac

# Build for the local Docker host without pulling a base image. The echo
# endpoint stays on the container loopback. Only Chisel is published.
out=.build/mygo-server
mkdir -p "$out"
CGO_ENABLED=0 GOOS=linux GOARCH="$(go env GOARCH)" go build -trimpath -o "$out/server" ./cmd/testserver
image=$(docker build --quiet --network=none -f - "$out" <<'DOCKERFILE'
FROM scratch
COPY server /server
USER 65534:65534
ENTRYPOINT ["/server"]
DOCKERFILE
)
container=$(docker run --rm --detach --read-only --cap-drop=ALL -p 127.0.0.1:18765:8080 "$image")
cleanup() {
    docker stop -t 3 "$container" >/dev/null || true
}
trap 'cleanup "${1:-}"' EXIT
trap 'exit 130' INT TERM

if [[ "${1:-}" == test ]]; then
    /usr/bin/python3 -u -B test/integration/smoke.py "$container"
else
    open "$app"
    echo "添加隧道，地址 http://127.0.0.1:18765，账户 menu，密码 demo。服务端指纹见下方。"
    docker logs "$container" 2>&1 | grep Fingerprint
    echo "TCP 目标为 127.0.0.1:9000，自定义监听端口为 19090。请关闭登录时自动连接。"
    echo "结束时先在菜单栏断开测试隧道，再按 Ctrl+C 停止容器。"
    docker wait "$container" >/dev/null
fi
