# Chisel Menu | Linux, Python 3.8+
import base64, ipaddress, json, os, platform, re, secrets
import shutil, socket, subprocess, sys, time
from pathlib import Path

messages = {}  # Localized by Chisel Menu
VERSION = "1.12.0"

def run(*args):
    return subprocess.check_output(args, text=True, timeout=45).strip()

def private(ip):
    addr = ipaddress.IPv4Address(ip)
    return any(addr in ipaddress.ip_network(cidr) for cidr in
               ("10.0.0.0/8", "172.16.0.0/12", "192.168.0.0/16"))

def bind_address(host):
    if host == "auto":
        routes = json.loads(run("ip", "-j", "-4", "route", "show", "default"))
        devices = {r.get("dev") for r in routes}
        hosts = [a["local"] for link in json.loads(run("ip", "-j", "-4", "addr"))
                 if link["ifname"] in devices for a in link["addr_info"] if private(a["local"])]
        if len(hosts) != 1:
            raise ValueError(messages["detect"])
        return hosts[0]
    if host != "127.0.0.1" and not private(host):
        raise ValueError(messages["address"])
    return str(ipaddress.IPv4Address(host))

def credentials(directory, target):
    directory.mkdir(mode=0o700)
    password = secrets.token_urlsafe(32)
    rule = "^" + re.escape(target) + "$"
    (directory / "access.json").write_text(json.dumps({"chisel-menu:" + password: [rule]}))
    return password

def result(host, port, target, password, pin):
    payload = dict(host=host, port=port, target=target, user="chisel-menu",
                   password=password, fingerprint=pin)
    return "CHISEL1:" + base64.b64encode(json.dumps(payload).encode()).decode()

# Selected deployment backend

def install(host, port, target):
    if target == f"{host}:{port}":
        raise ValueError(messages["conflict"])
    name = f"chisel-menu-{port}"
    root = Path("/opt") / name
    if os.path.lexists(root):
        raise RuntimeError(messages["existing"].format(name))
    with socket.socket() as probe:
        probe.bind((host, port))
    password, pin = deploy(root, name, host, port, target)
    print(messages["sensitive"])
    print(result(host, port, target, password, pin), flush=True)

def main(bind, port, dest, dest_port):
    os.umask(0o077)
    os.environ["PATH"] = "/usr/local/bin:/usr/sbin:/usr/bin:/sbin:/bin"
    os.environ.pop("CHISEL_KEY", None)
    if platform.system() != "Linux" or platform.machine() not in ("x86_64", "aarch64") or os.geteuid() != 0:
        raise RuntimeError(messages["platform"])
    if not sys.stdout.isatty():
        raise RuntimeError(messages["terminal"])
    if not 1024 <= int(port) <= 65535 or not 1 <= int(dest_port) <= 65535:
        raise ValueError(messages["port"])
    if (not re.fullmatch(r"[a-zA-Z0-9.-]{1,253}", dest) or dest.lower() in ("socks", "stdio")
            or not all(re.fullmatch(r"[A-Za-z0-9](?:[A-Za-z0-9-]{0,61}[A-Za-z0-9])?", s)
                       for s in dest.split("."))):
        raise ValueError(messages["remote"])
    install(bind_address(bind), int(port), f"{dest}:{int(dest_port)}")

if __name__ == "__main__":
    if not messages:
        sys.exit("Copy the setup command from Chisel Menu.")
    try:
        main(*sys.argv[1:])
    except Exception as error:
        sys.exit(messages["failed"].format(error))
