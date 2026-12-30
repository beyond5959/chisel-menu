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
APP = OUT / "ChiselMenuMyGoSmoke.app/Contents/MacOS/ChiselMenuMyGo"
JOB = f"gui/{os.getuid()}/net.myones.chisel-menu.mygo.smoke.demo"


def until(check, timeout=10):
    end = time.monotonic() + timeout
    while time.monotonic() < end:
        value = check()
        if value:
            return value
        time.sleep(0.1)
    raise TimeoutError(f"Timed out waiting for {check}")


def job():
    return subprocess.run(["launchctl", "print", JOB], capture_output=True, text=True).stdout


def worker_pid():
    match = re.search(r"^\s*pid = (\d+)$", job(), re.M)
    if match:
        pid = match[1]
        command = subprocess.check_output(["ps", "-p", pid, "-o", "command="], text=True)
        if command.startswith("xpcproxy "):  # launchd has not exec'd the app yet.
            return None
        assert str(APP) + " --worker" in command, command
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
def gui():
    with tempfile.TemporaryDirectory(dir="/tmp") as work:
        addr = work + "/app.sock"
        env = dict(os.environ, MYGO_AUTOMATION=addr, PATH="/usr/bin:/bin:/usr/sbin:/sbin")
        proc = subprocess.Popen([APP], env=env)
        try:
            until(lambda: Path(addr).exists() or proc.poll() is not None)
            assert proc.poll() is None, proc.returncode
            print(f"GUI pid {proc.pid}")
            with socket.socket(socket.AF_UNIX) as sock:
                sock.settimeout(6)
                sock.connect(addr)
                with sock.makefile("rb") as reader:
                    def rpc(method, **params):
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
                    click(rpc, "退出应用")
                    assert proc.wait(timeout=5) == 0
                    print(f"GUI pid {proc.pid} exited")
        finally:
            if proc.poll() is None:
                proc.terminate()
                proc.wait(timeout=5)


def panel(rpc):
    rpc("tray")
    wins = until(lambda: [w for w in (rpc("windows")["windows"] or [])
                          if w["visible"] and w["focused"] and w["contentBounds"]["width"] > 0])
    assert len(wins) == 1 and wins[0]["kind"] == "content", wins
    rpc("idle")
    print("Native panel", wins[0]["contentBounds"], "focused", wins[0]["focused"])


def find(rpc, name):
    return next((n for n in rpc("tree")["nodes"] if n.get("label") == name), None)


def click(rpc, name):
    b = until(lambda: find(rpc, name))["bounds"]
    rpc("input", events=[dict(type="click", x=b["x"]+b["width"]/2, y=b["y"]+b["height"]/2)])
    if name != "退出应用":
        rpc("idle")


def capture(rpc, name):
    data = base64.b64decode(rpc("capture")["png"])
    assert data.startswith(b"\x89PNG")
    (OUT / f"mygo-{name}.png").write_bytes(data)
    return data


def selected(rpc, label):
    nodes = rpc("tree")["nodes"]
    options = [n for n in nodes if n.get("label") == label]
    assert any("checked" in n.get("states", []) for n in options), options


def run(container):
    with gui() as rpc:
        panel(rpc)
        selected(rpc, "跟随系统")
        capture(rpc, "system")
        rpc("tray")
        until(lambda: not rpc("windows")["windows"])
        panel(rpc)
        rpc("input", events=[{"type": "key", "key": "Escape"}])
        until(lambda: not rpc("windows")["windows"])
        panel(rpc)
        print("Tray toggle and Escape OK")
        with socket.socket() as held:
            held.setsockopt(socket.SOL_SOCKET, socket.SO_REUSEADDR, 1)
            held.bind(("127.0.0.1", 19090))
            held.listen()
            click(rpc, "连接")
            until(lambda: find(rpc, "本机端口 19090 已被占用"))
            assert not job()
            print("Busy port rejected")
        click(rpc, "连接")
        pid = until(worker_pid)
        until(lambda: find(rpc, "已连接"))
        echo()
        click(rpc, "浅色")
        selected(rpc, "浅色")
        light = capture(rpc, "light")
        click(rpc, "深色")
        selected(rpc, "深色")
        dark = capture(rpc, "dark")
        assert light != dark
        rpc("tray")
        until(lambda: not rpc("windows")["windows"])
        panel(rpc)
        selected(rpc, "深色")
        click(rpc, "跟随系统")
        selected(rpc, "跟随系统")
        print(f"Appearance controls OK, worker pid {pid}")
    for _ in range(3):
        time.sleep(1)
        assert worker_pid() == pid
        echo()
    print("Restarting test server with GUI closed")
    subprocess.run(["docker", "restart", "-t", "3", container], check=True)
    until(lambda: recovered(pid), timeout=15)
    assert worker_pid() == pid
    with gui() as rpc:
        panel(rpc)
        until(lambda: find(rpc, "已连接"))
        assert worker_pid() == pid
        print(f"Relaunch found same worker pid {pid}")
        click(rpc, "断开")
        until(stopped)
        until(lambda: find(rpc, "已停止"))
    print("Disconnected, job and listener gone")


if __name__ == "__main__":
    if not stopped():
        raise SystemExit("Test job or port 19090 is already in use")
    try:
        run(sys.argv[1])
    finally:
        if job():
            subprocess.run([APP, "--stop"], check=True)
