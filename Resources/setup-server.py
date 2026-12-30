# Chisel Menu | Linux, Python 3.8+
import base64, contextlib, hashlib, ipaddress, json, os, platform, re, secrets
import shutil, socket, subprocess, sys, time
from pathlib import Path

messages = {}  # Localized by Chisel Menu
VERSION = "1.13.1"
GRANTS = []  # Server permissions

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

def scope(grants):
    lines = sorted({g["mode"] + " " + g["address"] for g in grants})
    return base64.b64encode(hashlib.sha256("\n".join(lines).encode("ascii")).digest()).decode()

def is_reverse(address):
    return address.startswith("R:") and address.count(":") >= 2

def needs_bind_service(grants):
    return any(is_reverse(g["address"]) and int(g["address"].rsplit(":", 1)[1]) < 1024
               for g in grants)

def server_flags(grants):
    flags = []
    if any(is_reverse(g["address"]) for g in grants):
        flags.append("--reverse")
    if any(g["address"] == "socks" for g in grants):
        flags.append("--socks5")
    return flags

def validate_grants(host, port, grants):
    if not isinstance(grants, list) or not grants:
        raise ValueError(messages["remote"])
    listeners = []
    for grant in grants:
        if not isinstance(grant, dict) or set(grant) != {"mode", "address"}:
            raise ValueError(messages["remote"])
        mode, address = grant["mode"], grant["address"]
        if mode not in ("tcp", "udp", "socks", "udpsocks") or not isinstance(address, str):
            raise ValueError(messages["remote"])
        reverse = is_reverse(address)
        if not reverse and mode in ("socks", "udpsocks"):
            if address != "socks":
                raise ValueError(messages["remote"])
            continue
        dest, _, number = (address[2:] if reverse else address).rpartition(":")
        if not re.fullmatch(r"[1-9][0-9]{0,4}", number) or int(number) > 65535:
            raise ValueError(messages["port"])
        if dest.startswith("[") and dest.endswith("]") and "%" not in dest:
            dest = dest[1:-1]
            ipaddress.IPv6Address(dest)
        elif (not 1 <= len(dest) <= 253 or
              not all(re.fullmatch(r"[A-Za-z0-9](?:[A-Za-z0-9-]{0,61}[A-Za-z0-9])?", s)
                      for s in dest.split("."))):
            raise ValueError(messages["remote"])
        if not reverse:
            if mode == "tcp" and int(number) == port and (host == dest or (host == "127.0.0.1" and dest == "localhost")):
                raise ValueError(messages["conflict"])
            continue
        if mode != "udp":
            listeners.append((dest, int(number), "tcp"))
        if mode in ("udp", "udpsocks"):
            listeners.append((dest, int(number), "udp"))
    return listeners

def check_listeners(host, port, listeners):
    # Chisel opens reverse listeners only when a client connects. Check them
    # together before installation, including both sockets for UDP ASSOCIATE.
    with contextlib.ExitStack() as stack:
        for dest, number, proto in [(host, port, "tcp")] + listeners:
            kind = socket.SOCK_STREAM if proto == "tcp" else socket.SOCK_DGRAM
            try:
                addresses = socket.getaddrinfo(dest, number, type=kind)
                family, _, _, _, addr = next((a for a in addresses if a[0] == socket.AF_INET), addresses[0])
                probe = stack.enter_context(socket.socket(family, kind))
                probe.bind(addr)
            except OSError as error:
                label = f"[{dest}]" if ":" in dest else dest
                raise OSError(messages["listener"].format(label, number, proto, error)) from error

def credentials(directory, grants):
    directory.mkdir(mode=0o700)
    password = secrets.token_urlsafe(32)
    # Chisel checks host:port, R:host:port or socks without a transport suffix.
    rules = ["^" + re.escape(address) + "$" for address in sorted({g["address"] for g in grants})]
    (directory / "access.json").write_text(json.dumps({"chisel-menu:" + password: rules}))
    return password

def result(host, port, grants, password, pin):
    payload = dict(host=host, port=port, scope=scope(grants), user="chisel-menu",
                   password=password, fingerprint=pin)
    return "CHISEL1:" + base64.b64encode(json.dumps(payload).encode()).decode()

# Selected deployment backend

def install(host, port, grants):
    listeners = validate_grants(host, port, grants)
    name = f"chisel-menu-{port}"
    root = Path("/opt") / name
    if os.path.lexists(root):
        raise RuntimeError(messages["existing"].format(name))
    check_listeners(host, port, listeners)
    password, pin = deploy(root, name, host, port, grants)
    print(messages["sensitive"])
    print(result(host, port, grants, password, pin), flush=True)

def main(bind, port):
    os.umask(0o077)
    os.environ["PATH"] = "/usr/local/bin:/usr/sbin:/usr/bin:/sbin:/bin"
    os.environ.pop("CHISEL_KEY", None)
    if platform.system() != "Linux" or platform.machine() not in ("x86_64", "aarch64") or os.geteuid() != 0:
        raise RuntimeError(messages["platform"])
    if not sys.stdout.isatty():
        raise RuntimeError(messages["terminal"])
    if not 1024 <= int(port) <= 65535:
        raise ValueError(messages["port"])
    install(bind_address(bind), int(port), GRANTS)

if __name__ == "__main__":
    if not messages:
        sys.exit("Copy the setup command from Chisel Menu.")
    try:
        main(*sys.argv[1:])
    except Exception as error:
        sys.exit(messages["failed"].format(error))
