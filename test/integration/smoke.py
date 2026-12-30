#!/usr/bin/env python3
"""Exercise the MyGo tray, native flyout and launchd worker on macOS."""
import base64
from contextlib import contextmanager
from http.client import HTTPConnection
import json
import os
from pathlib import Path
import re
import secrets
import socket
import subprocess
import sys
import tempfile
import time

OUT = Path(__file__).resolve().parents[2] / ".build"
APP = OUT / "ChiselMenuMyGoSmoke.app/Contents/MacOS/ChiselMenu"
IDENTIFIER = "net.myones.chisel-menu.mygo.smoke"
ROOT = Path.home() / "Library/Application Support" / IDENTIFIER / "Tunnels"
TEST_NAME = "Docker Loopback"
TUNNEL = None


def until(check, timeout=10):
    end = time.monotonic() + timeout
    while time.monotonic() < end:
        value = check()
        if value:
            return value
        time.sleep(0.1)
    raise TimeoutError(f"Timed out waiting for {check}")


def job():
    if TUNNEL is None:
        return ""
    label = f"gui/{os.getuid()}/{IDENTIFIER}.tunnel.{TUNNEL}"
    return subprocess.run(["launchctl", "print", label], capture_output=True, text=True).stdout


def worker_pid():
    match = re.search(r"^\s*pid = (\d+)$", job(), re.M)
    if match:
        pid = match[1]
        command = subprocess.check_output(["ps", "-p", pid, "-o", "command="], text=True)
        if command.startswith("xpcproxy "):  # launchd has not exec'd the app yet.
            return None
        assert command.strip() == str(APP) + " --worker " + TUNNEL, "unexpected worker arguments"
        return pid


def echo(timeout=3):
    nonce = secrets.token_hex(12)
    conn = HTTPConnection("127.0.0.1", 19090, timeout=timeout)
    try:
        conn.request("GET", "/?nonce=" + nonce, headers={"Connection": "close"})
        res = conn.getresponse()
        assert res.status == 200 and res.read(128) == f"Chisel Menu {nonce}\n".encode()
    finally:
        conn.close()
    print(f"Fresh TCP echo OK   {nonce}")


def stopped():
    with socket.socket() as s:
        return not job() and s.connect_ex(("127.0.0.1", 19090)) != 0


def recovered(pid):
    # A connection accepted during the outage can still be reset. A new
    # connection must succeed within the deadline, without a new worker.
    assert worker_pid() == pid
    try:
        echo(timeout=2)
        return True
    except OSError:
        return False


@contextmanager
def gui(*, apple_languages=False):
    with tempfile.TemporaryDirectory(dir="/tmp") as work:
        addr = work + "/app.sock"
        env = dict(os.environ, MYGO_AUTOMATION=addr, PATH="/usr/bin:/bin:/usr/sbin:/sbin")
        # Exercise both MyGo's language selection and the one-launch Cocoa
        # override. Neither should change the user's preferred languages.
        env = dict(env, MYGO_LOCALE="en" if apple_languages else "zh-Hans")
        args = ["-AppleLanguages", "(zh-Hans)"] if apple_languages else []
        proc = subprocess.Popen([APP, *args], env=env)
        try:
            until(lambda: Path(addr).exists() or proc.poll() is not None)
            assert proc.poll() is None, proc.returncode
            print(f"GUI pid {proc.pid}")
            with socket.socket(socket.AF_UNIX) as sock:
                sock.settimeout(6)
                sock.connect(addr)
                with sock.makefile("rb") as reader:
                    def rpc(method, **params):
                        # During a sheet transition MyGo can temporarily report
                        # no focused window and default to its parent. All sheets
                        # in this app are opened in stack order.
                        if method in ("tree", "input", "capture") and "window" not in params:
                            wins = rpc("windows")["windows"] or []
                            visible = [w["id"] for w in wins if w["visible"] and w["kind"] == "content"]
                            if visible:
                                params["window"] = max(visible)
                        request = {"id": 1, "method": method, "params": params}
                        sock.sendall(json.dumps(request).encode() + b"\n")
                        line = reader.readline()
                        if not line and method == "input":
                            return
                        reply = json.loads(line)
                        assert "error" not in reply, reply
                        return reply["result"]

                    trays = until(lambda: rpc("trays")["trays"])
                    assert len(trays) == 1 and trays[0]["hasClick"], trays
                    # Give AppKit time to finish activation before the first tray click.
                    time.sleep(1)
                    yield rpc
                    click(rpc, "退出 Chisel 菜单栏")
                    assert proc.wait(timeout=5) == 0
                    print(f"GUI pid {proc.pid} exited")
        finally:
            if proc.poll() is None:
                proc.terminate()
                proc.wait(timeout=12)


def panel(rpc):
    rpc("tray")
    wins = until(lambda: [w for w in (rpc("windows")["windows"] or [])
                          if w["visible"] and w["focused"] and w["contentBounds"]["width"] > 0])
    assert len(wins) == 1 and wins[0]["kind"] == "content", wins
    rpc("idle")
    print("Native panel", wins[0]["contentBounds"], "focused", wins[0]["focused"])


def find(rpc, name):
    nodes = [n for n in rpc("tree")["nodes"] if n.get("label") == name]
    return next((n for n in nodes if n["role"] in ("button", "radio", "switch", "popUpButton", "listItem")), nodes[0] if nodes else None)


def click(rpc, name):
    try:
        node = until(lambda: find(rpc, name))
    except TimeoutError as error:
        raise TimeoutError(f"Missing control {name} in {rpc('windows')}") from error
    b = node["bounds"]
    rpc("input", events=[dict(type="click", x=b["x"]+b["width"]/2, y=b["y"]+b["height"]/2)])
    if name not in ("退出 Chisel 菜单栏", "保存", "完成", "取消", "关闭", "Close", "保存更改", "删除") and rpc("windows").get("windows"):
        rpc("idle")


def capture(rpc, name):
    data = base64.b64decode(rpc("capture")["png"])
    assert data.startswith(b"\x89PNG")
    (OUT / f"mygo-{name}.png").write_bytes(data)
    return data


def choose(rpc, label, option):
    click(rpc, label)
    click(rpc, option)


def appearance(rpc, choice):
    choose(rpc, "外观", choice)
    until(lambda: find(rpc, "外观").get("value") == choice or find(rpc, choice))


def done(rpc):
    click(rpc, "完成")
    until(lambda: not rpc("windows")["windows"])
    panel(rpc)


def fill(rpc, name, text):
    fields = [n for n in rpc("tree")["nodes"] if n.get("label") == name]
    b = fields[-1]["bounds"]
    rpc("input", events=[
        dict(type="click", x=b["x"]+b["width"]/2, y=b["y"]+b["height"]/2),
        dict(type="key", key="CmdOrCtrl+A"), dict(type="text", text=text)])
    rpc("idle")


def window(rpc):
    wins = until(lambda: [w for w in rpc("windows")["windows"] or []
                          if w["focused"] and w["visible"] and w["contentBounds"]["width"] >= 520])
    assert len(wins) == 1 and wins[0]["kind"] == "content", wins
    rpc("idle")


def create(rpc, container):
    global TUNNEL
    log = subprocess.check_output(["docker", "logs", container], stderr=subprocess.STDOUT, text=True)
    pin = re.search(r"Fingerprint ([A-Za-z0-9+/]{43}=)", log).group(1)
    click(rpc, "设置")
    window(rpc)
    choose(rpc, "界面语言", "English")
    until(lambda: find(rpc, "General"))
    click(rpc, "Version and Help…")
    click(rpc, "Close")
    choose(rpc, "Language", "System Default")
    until(lambda: find(rpc, "通用"))
    click(rpc, "完成")
    until(lambda: not rpc("windows")["windows"])
    panel(rpc)
    print("Language switching and client help OK")
    click(rpc, "添加隧道")
    window(rpc)
    click(rpc, "一键配置服务器…")
    click(rpc, "Docker Compose")
    click(rpc, "预览命令…")
    assert find(rpc, "复制配置命令")
    click(rpc, "返回")
    click(rpc, "关闭")
    until(lambda: find(rpc, "服务端指纹"))
    for label, value in [("名称", TEST_NAME), ("服务地址", "http://127.0.0.1:18765"),
                         ("服务端指纹", pin), ("用户名", "menu"), ("密码", "demo")]:
        fill(rpc, label, value)
    click(rpc, "登录 Mac 时自动连接")
    click(rpc, "保存后立即连接")
    click(rpc, "转发规则（1）")
    click(rpc, "自定义监听端口")
    fill(rpc, "监听端口", "19090")
    click(rpc, "保存")
    until(lambda: not rpc("windows")["windows"])
    profile, = ROOT.glob("*/profile.json")
    info = json.loads(profile.read_text())
    assert not info["login"] and info["name"] == TEST_NAME
    assert info["rules"][0]["local"] == "19090"
    TUNNEL = info["id"]
    panel(rpc)
    print("Native editor, server setup preview and save OK")


def remove(rpc):
    def management_ready():
        # While a sheet is closing its parent can already appear in the
        # accessibility tree, even though it cannot receive clicks yet.
        def active():
            wins = rpc("windows")["windows"] or []
            return len(wins) == 1 and wins[0]["focused"] and wins[0]["visible"] and find(rpc, "隧道管理")
        until(active)
        rpc("idle")

    click(rpc, "设置")
    window(rpc)
    click(rpc, "隧道管理")
    management_ready()
    click(rpc, "日志")
    until(lambda: find(rpc, "在访达中显示") or find(rpc, "关闭"))
    click(rpc, "关闭")
    management_ready()
    click(rpc, "详情")
    until(lambda: find(rpc, "删除…"))
    click(rpc, "完成")
    management_ready()
    click(rpc, "删除 " + TEST_NAME + " 2")
    click(rpc, "删除")
    until(lambda: not (ROOT/TUNNEL).exists())
    until(lambda: find(rpc, "添加第一条 Chisel 隧道"))
    click(rpc, "完成")
    panel(rpc)


def connected(rpc):
    return any(n.get("label", "").startswith("已连接") for n in rpc("tree")["nodes"])


@contextmanager
def system_preferences():
    # A previous smoke run may have stopped while testing English or dark mode.
    previous = {}
    try:
        for key in ("interfaceLanguage", "interfaceAppearance"):
            result = subprocess.run(["defaults", "read", IDENTIFIER, key], capture_output=True, text=True)
            if result.returncode == 0:
                previous[key] = result.stdout.strip()
                subprocess.run(["defaults", "delete", IDENTIFIER, key], check=True)
        yield
    finally:
        for key, value in previous.items():
            subprocess.run(["defaults", "write", IDENTIFIER, key, "-string", value], check=True)


def run(container):
    with gui() as rpc:
        panel(rpc)
        capture(rpc, "system")
        rpc("tray")
        until(lambda: not rpc("windows")["windows"])
        panel(rpc)
        rpc("input", events=[{"type": "key", "key": "Escape"}])
        until(lambda: not rpc("windows")["windows"])
        panel(rpc)
        print("Tray toggle and Escape OK")
        create(rpc, container)
        with socket.socket() as held:
            held.setsockopt(socket.SOL_SOCKET, socket.SO_REUSEADDR, 1)
            held.bind(("127.0.0.1", 19090))
            held.listen()
            click(rpc, "连接")
            until(lambda: find(rpc, "无法监听 127.0.0.1:19090/tcp，请检查地址和端口占用情况。"))
            assert not job()
            print("Busy port rejected")
        click(rpc, "连接")
        pid = until(worker_pid)
        until(lambda: connected(rpc))
        echo()
        click(rpc, "设置")
        window(rpc)
        appearance(rpc, "浅色")
        light = capture(rpc, "light")
        appearance(rpc, "深色")
        dark = capture(rpc, "dark")
        assert light != dark
        done(rpc)
        click(rpc, "设置")
        window(rpc)
        assert find(rpc, "外观").get("value") == "深色" or find(rpc, "深色")
        appearance(rpc, "跟随系统")
        done(rpc)
        print(f"Appearance controls OK, worker pid {pid}")
    status = subprocess.check_output([APP, "--tunnel", TUNNEL, "status"], text=True)
    assert TEST_NAME in status and "127.0.0.1:19090" in status
    for _ in range(3):
        time.sleep(1)
        assert worker_pid() == pid
        echo()
    subprocess.run([APP, "--tunnel", TUNNEL, "stats"], check=True)
    until(lambda: "received SIGUSR2" in (ROOT / TUNNEL / "client.log").read_text())
    print("Status and statistics OK")
    print("Restarting test server with GUI closed")
    subprocess.run(["docker", "restart", "-t", "3", container], check=True)
    until(lambda: recovered(pid), timeout=15)
    assert worker_pid() == pid
    with gui(apple_languages=True) as rpc:
        panel(rpc)
        until(lambda: connected(rpc))
        assert worker_pid() == pid
        print(f"Relaunch found same worker pid {pid}")
        click(rpc, "设置")
        window(rpc)
        click(rpc, "隧道管理")
        click(rpc, "编辑")
        until(lambda: find(rpc, "保存更改"))
        fill(rpc, "名称", TEST_NAME + " 2")
        click(rpc, "保存更改")
        until(lambda: find(rpc, TEST_NAME + " 2"))
        assert worker_pid() == pid
        click(rpc, "完成")
        until(lambda: not rpc("windows")["windows"])
        panel(rpc)
        print("In-place edit preserved the worker")
        click(rpc, "断开")
        until(stopped)
        until(lambda: find(rpc, "已停止"))
        remove(rpc)
    print("Disconnected, job and listener gone")


if __name__ == "__main__":
    if list(ROOT.glob("*/profile.json")):
        raise SystemExit("Smoke bundle already has profiles. Remove them in its UI before testing.")
    if not stopped():
        raise SystemExit("Test job or port 19090 is already in use")
    try:
        with system_preferences():
            run(sys.argv[1])
    finally:
        if job():
            subprocess.run([APP, "--tunnel", TUNNEL, "stop"], check=True)
