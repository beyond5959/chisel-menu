# Official multi-platform manifest for Chisel 1.12.0 (amd64 and arm64).
IMAGE = "docker.io/jpillora/chisel:1.12.0@sha256:e5538d0a8432f53788bf63089d918a4b9979e6df408a2f1aa36575917eacd314"

def check_docker(name):
    try:
        run("docker", "info", "--format", "{{.ServerVersion}}")
    except (OSError, subprocess.SubprocessError) as error:
        raise RuntimeError(messages["docker"]) from error
    if DEPLOYMENT == "compose":
        try:
            run("docker", "compose", "version")
        except (OSError, subprocess.SubprocessError) as error:
            raise RuntimeError(messages["compose"]) from error
    if (run("docker", "ps", "-aq", "--filter", f"name=^/{name}$") or
            run("docker", "ps", "-aq", "--filter", f"label=com.docker.compose.project={name}")):
        raise RuntimeError(messages["existing"].format(name))
    print(messages["image"].format(VERSION), flush=True)
    if subprocess.run(["docker", "image", "inspect", IMAGE], stdout=subprocess.DEVNULL,
                      stderr=subprocess.DEVNULL, timeout=15).returncode:
        subprocess.run(["docker", "pull", IMAGE], check=True, timeout=300)

def start_container(root, name, label, args):
    if DEPLOYMENT == "compose":
        config = root / "compose.yaml"
        config.write_text(f"""services:
  chisel:
    image: {IMAGE}
    container_name: {name}
    network_mode: host
    restart: unless-stopped
    read_only: true
    cap_drop: [ALL]
    security_opt: [no-new-privileges:true]
    logging:
      driver: local
    labels:
      - {label}
    volumes:
      - ./private:/config:ro
    command: {json.dumps(args)}
""")
        run("docker", "compose", "-p", name, "-f", str(config), "up", "-d", "--no-recreate")
    else:
        run("docker", "run", "-d", "--name", name, "--label", label,
            "--network", "host", "--restart", "unless-stopped", "--log-driver", "local",
            "--read-only", "--cap-drop", "ALL", "--security-opt", "no-new-privileges:true",
            "--volume", f"{root}/private:/config:ro", IMAGE, *args)

def verify_container(container, host, port):
    for _ in range(24):
        logs = subprocess.check_output(["docker", "logs", "--tail", "40", container],
                                       stderr=subprocess.STDOUT, text=True, timeout=10)
        match = re.search(r"Fingerprint ([A-Za-z0-9+/]{43}=)", logs)
        if match and "Listening" in logs and run("docker", "inspect", "-f", "{{.State.Running}}", container) == "true":
            try:
                with socket.create_connection((host, port), timeout=1):
                    return match[1]
            except OSError:
                pass  # The process can log "Listening" before the socket is ready.
        time.sleep(0.25)
    raise RuntimeError(messages["containerVerify"])

def deploy(root, name, host, port, target):
    check_docker(name)
    # Only roll back a container created by this attempt, even on a name collision.
    label = "io.chisel-menu.install=" + secrets.token_hex(16)
    def owned():
        return run("docker", "ps", "-aq", "--filter", "label=" + label)
    root.mkdir(mode=0o700, parents=True)
    try:
        directory = root / "private"
        password = credentials(directory, target)
        run("docker", "run", "--rm", "--network", "none", "--read-only", "--cap-drop", "ALL",
            "--volume", f"{directory}:/config", IMAGE, "server", "--keygen", "/config/server.key")
        (directory / "server.key").chmod(0o600)
        args = ["server", "--host", host, "--port", str(port),
                "--keyfile", "/config/server.key", "--authfile", "/config/access.json"]
        start_container(root, name, label, args)
        container = owned()
        if not container:
            raise RuntimeError(messages["containerVerify"])
        pin = verify_container(container, host, port)
        print(messages["containerStarted"].format(name, host, port, target))
        if DEPLOYMENT == "compose":
            print(messages["composeFile"].format(root / "compose.yaml"))
        return password, pin
    except BaseException:
        try:
            container = owned()
            if container:
                run("docker", "rm", "-f", container)
            shutil.rmtree(root)
        except Exception:
            print(messages["cleanup"].format(root), file=sys.stderr)
        raise
