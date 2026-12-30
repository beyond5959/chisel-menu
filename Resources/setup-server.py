# Chisel Menu | Linux, Python 3.8+, systemd 247+
import base64, gzip, hashlib, ipaddress, json, os, platform, re, secrets
import shutil, socket, subprocess, sys, time, urllib.request
from pathlib import Path

messages = {}  # Localized by Chisel Menu
VERSION = "1.12.0"
RELEASES = {
    "x86_64": ("amd64", "f3f180f1d93aa72cce4e6386f98cc06569a0146fbd65eb4423cf83e6434bcfe6"),
    "aarch64": ("arm64", "2ec6152cd2c74fe0146d4d79e4e7aa174521368c56e433d55e023a92ea404ec3"),
}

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

def download():
    arch, expected = RELEASES[platform.machine()]
    url = f"https://github.com/jpillora/chisel/releases/download/v{VERSION}/chisel_{VERSION}_linux_{arch}.gz"
    print(messages["download"].format(VERSION, arch), flush=True)
    with urllib.request.urlopen(url, timeout=60) as response:
        data = response.read(32 * 1024 * 1024)
    if hashlib.sha256(data).hexdigest() != expected:
        raise ValueError(messages["checksum"])
    return gzip.decompress(data)

def credentials(directory, target):
    directory.mkdir(mode=0o700)
    password = secrets.token_urlsafe(32)
    rule = "^" + re.escape(target) + "$"
    (directory / "access.json").write_text(json.dumps({"chisel-menu:" + password: [rule]}))
    return password

def service(root, host, port):
    return f"""[Unit]
Description=Chisel Menu TCP gateway on {port}
Wants=network-online.target
After=network-online.target

[Service]
Type=exec
DynamicUser=yes
LoadCredential=server.key:{root}/private/server.key
LoadCredential=access.json:{root}/private/access.json
ExecStart={root}/chisel server --host {host} --port {port} --keyfile ${{CREDENTIALS_DIRECTORY}}/server.key --authfile ${{CREDENTIALS_DIRECTORY}}/access.json
NoNewPrivileges=yes
ProtectSystem=strict
ProtectHome=yes
PrivateTmp=yes
Restart=on-failure
RestartSec=5s
StandardError=journal
StandardOutput=journal

[Install]
WantedBy=multi-user.target
"""

def verify(unit, host, port):
    invocation = run("systemctl", "show", unit, "-p", "InvocationID", "--value")
    if not re.fullmatch("[0-9a-f]{32}", invocation):
        raise RuntimeError(messages["startup"])
    for _ in range(24):
        logs = run("journalctl", "-q", "--no-pager", "-o", "cat", "_SYSTEMD_INVOCATION_ID=" + invocation)
        match = re.search(r"Fingerprint ([A-Za-z0-9+/]{43}=)", logs)
        if match and "Listening" in logs:
            with socket.create_connection((host, port), timeout=2):
                run("systemctl", "is-active", unit)
                return match[1]
        time.sleep(0.25)
    raise RuntimeError(messages["verify"])

def result(host, port, target, password, pin):
    payload = dict(host=host, port=port, target=target, user="chisel-menu",
                   password=password, fingerprint=pin)
    return "CHISEL1:" + base64.b64encode(json.dumps(payload).encode()).decode()

def install(host, port, target):
    if target == f"{host}:{port}":
        raise ValueError(messages["conflict"])
    name = f"chisel-menu-{port}"
    unit = Path("/etc/systemd/system") / (name + ".service")
    root = Path("/opt") / name
    # Some systemctl versions return a non-zero exit status for a missing unit.
    probe = subprocess.run(["systemctl", "show", unit.name, "-p", "LoadState", "--value"],
                           text=True, stdout=subprocess.PIPE, timeout=15)
    if os.path.lexists(root) or os.path.lexists(unit) or probe.stdout.strip() != "not-found":
        raise RuntimeError(messages["existing"].format(name))
    with socket.socket() as probe:
        probe.bind((host, port))
    data = download()
    root.mkdir(mode=0o755, parents=True)
    created = False
    try:
        root.chmod(0o755)
        binary = root / "chisel"
        binary.write_bytes(data)
        binary.chmod(0o755)
        password = credentials(root / "private", target)
        run(binary, "server", "--keygen", root / "private/server.key")
        with unit.open("x") as f:
            created = True
            f.write(service(root, host, port))
        unit.chmod(0o644)
        run("systemctl", "daemon-reload")
        run("systemctl", "enable", "--now", unit.name)
        pin = verify(unit.name, host, port)
        print(messages["started"].format(unit.name, host, port, target))
        print(messages["sensitive"])
        print(result(host, port, target, password, pin), flush=True)
    except BaseException:
        if created:
            subprocess.run(["systemctl", "disable", "--now", unit.name])
            unit.unlink()
            subprocess.run(["systemctl", "daemon-reload"])
        shutil.rmtree(root)
        raise

def main(bind, port, dest, dest_port):
    os.umask(0o077)
    os.environ["PATH"] = "/usr/sbin:/usr/bin:/sbin:/bin"
    os.environ.pop("CHISEL_KEY", None)
    if platform.system() != "Linux" or platform.machine() not in RELEASES or os.geteuid() != 0:
        raise RuntimeError(messages["platform"])
    if not sys.stdout.isatty():
        raise RuntimeError(messages["terminal"])
    if not Path("/run/systemd/system").is_dir() or int(run("systemctl", "--version").split()[1]) < 247:
        raise RuntimeError(messages["systemd"])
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
