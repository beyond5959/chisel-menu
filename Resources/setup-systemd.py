import gzip, urllib.request

RELEASES = {
    "x86_64": ("amd64", "7bf37f8e577d702eecf8c479d56a8aef14f75a34e46d0c91f5072dca47be4c61"),
    "aarch64": ("arm64", "6b820301588e7ba20929d9305a687cd8a960ba6fd087dcdf4c9616d2c995bc6b"),
}

def download():
    arch, expected = RELEASES[platform.machine()]
    url = f"https://github.com/jpillora/chisel/releases/download/v{VERSION}/chisel_{VERSION}_linux_{arch}.gz"
    print(messages["download"].format(VERSION, arch), flush=True)
    with urllib.request.urlopen(url, timeout=60) as response:
        data = response.read(32 * 1024 * 1024)
    if hashlib.sha256(data).hexdigest() != expected:
        raise ValueError(messages["checksum"])
    return gzip.decompress(data)

def service(root, host, port, grants):
    flags = "".join(" " + flag for flag in server_flags(grants))
    capabilities = ""
    if needs_bind_service(grants):
        capabilities = ("CapabilityBoundingSet=CAP_NET_BIND_SERVICE\n"
                        "AmbientCapabilities=CAP_NET_BIND_SERVICE\n")
    return f"""[Unit]
Description=Chisel Menu gateway on {port}
Wants=network-online.target
After=network-online.target

[Service]
Type=exec
DynamicUser=yes
LoadCredential=server.key:{root}/private/server.key
LoadCredential=access.json:{root}/private/access.json
ExecStart={root}/chisel server --host {host} --port {port} --keyfile ${{CREDENTIALS_DIRECTORY}}/server.key --authfile ${{CREDENTIALS_DIRECTORY}}/access.json{flags}
{capabilities}NoNewPrivileges=yes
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

def deploy(root, name, host, port, grants):
    if not Path("/run/systemd/system").is_dir() or int(run("systemctl", "--version").split()[1]) < 247:
        raise RuntimeError(messages["systemd"])
    unit = Path("/etc/systemd/system") / (name + ".service")
    # Some systemctl versions return a non-zero exit status for a missing unit.
    probe = subprocess.run(["systemctl", "show", unit.name, "-p", "LoadState", "--value"],
                           text=True, stdout=subprocess.PIPE, timeout=15)
    if os.path.lexists(unit) or probe.stdout.strip() != "not-found":
        raise RuntimeError(messages["existing"].format(name))
    data = download()
    root.mkdir(mode=0o755, parents=True)
    created = False
    try:
        root.chmod(0o755)
        binary = root / "chisel"
        binary.write_bytes(data)
        binary.chmod(0o755)
        password = credentials(root / "private", grants)
        run(binary, "server", "--keygen", root / "private/server.key")
        with unit.open("x") as f:
            created = True
            f.write(service(root, host, port, grants))
        unit.chmod(0o644)
        run("systemctl", "daemon-reload")
        run("systemctl", "enable", "--now", unit.name)
        pin = verify(unit.name, host, port)
        print(messages["started"].format(unit.name, host, port, len(grants)))
        return password, pin
    except BaseException:
        if created:
            subprocess.run(["systemctl", "disable", "--now", unit.name])
            unit.unlink()
            subprocess.run(["systemctl", "daemon-reload"])
        shutil.rmtree(root)
        raise
