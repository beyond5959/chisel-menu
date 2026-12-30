"""Exercise the emitted here-document without sudo, remote downloads or a system service."""
import base64, contextlib, gzip, hashlib, io, json, os, pathlib, re, socket
import subprocess, tempfile, unittest, unittest.mock as mock

Path = pathlib.Path
command = Path(".build/setup-command.sh")
template = Path("internal/tunnel/installer/setup-server.py").read_text().strip()
source = "\n".join(command.read_text().splitlines()[1:-1])

class Installer(unittest.TestCase):
    def setUp(self):
        self.tmp = tempfile.TemporaryDirectory()
        self.addCleanup(self.tmp.cleanup)
        self.root = Path(self.tmp.name)
        (self.root / "etc/systemd/system").mkdir(parents=True)
        emitted = command.read_text().splitlines()
        self.assertEqual(emitted[-1], "CHISEL_MENU")
        backend = Path("internal/tunnel/installer/setup-systemd.py").read_text().strip()
        assembled = template.replace("# Selected deployment backend", 'DEPLOYMENT = "systemd"\n' + backend)
        unlocalized = re.sub(r"(?ms)^messages = \{.*?^\}", "messages = {}  # Localized by Chisel Menu", source)
        self.assertEqual(re.sub(r"(?ms)^GRANTS = \[.*?^\]", "GRANTS = []  # Server permissions", unlocalized), assembled)
        self.env = {"__name__": "fixture"}
        exec(compile(source, "setup-server.py", "exec"), self.env)
        self.env["Path"] = lambda path: self.root / path.lstrip("/")
        (self.root / "run/systemd/system").mkdir(parents=True)
        self.env["download"] = lambda: b"fixture"
        self.calls = []
        def stub_run(*args):
            self.calls.append(args)
            if "--version" in args:
                return "systemd 249"
            if "--keygen" in args:
                args[-1].write_bytes(b"fixture-key")
            if "InvocationID" in args:
                return "a" * 32
            if args[0] == "journalctl":
                return "Fingerprint " + base64.b64encode(bytes(32)).decode() + "\nListening"
            return "active"
        self.env["run"] = stub_run
        self.env["subprocess"] = mock.Mock()
        self.env["subprocess"].run.return_value.stdout = "not-found"
        self.sock = mock.patch("socket.create_connection")
        self.sock.start()
        self.addCleanup(self.sock.stop)
        self.host = "127.0.0.1"
        with socket.socket() as test:
            test.bind((self.host, 0))
            self.port = test.getsockname()[1]
        self.target = "service.dev-1.test:9000"
        self.grants = [dict(mode="tcp", address=self.target)]
        self.base = self.root / ("opt/chisel-menu-%s" % self.port)
        self.unit = self.root / ("etc/systemd/system/chisel-menu-%s.service" % self.port)

    def test_command(self):
        subprocess.run(["/bin/bash","-n",command], check=True)
        subprocess.run(["/bin/zsh","-n",command], check=True)

    def test_language(self):
        for mode in ("systemd", "docker", "compose"):
            for code, expected in [("en","Setup failed"),("zh-Hans","配置失败")]:
                localized = Path(f".build/setup-{mode}-{code}.sh")
                for shell in ["/bin/bash", "/bin/zsh"]:
                    subprocess.run([shell,"-n",localized],check=True)
                content = "\n".join(localized.read_text().splitlines()[1:-1])
                env = {"__name__":"fixture"}
                exec(compile(content, "setup-server.py", "exec"), env)
                self.assertEqual(env["DEPLOYMENT"], mode)
                keys = set(re.findall(r'messages\["(\w+)"\]',content))
                self.assertEqual(keys, set(env["messages"]))
                self.assertIn(expected,env["messages"]["failed"].format("test"))
                key = "started" if mode == "systemd" else "containerStarted"
                self.assertIn("9000",env["messages"][key].format("svc","127.0.0.1",8080,"127.0.0.1:9000"))

    def test_setup(self):
        with contextlib.redirect_stdout(io.StringIO()) as out:
            self.env["install"](self.host, self.port, self.grants)
        token = out.getvalue().splitlines()[-1]
        self.assertTrue(token.startswith("CHISEL1:"))
        value = json.loads(base64.b64decode(token.split(":")[1]))
        self.assertEqual(value["scope"], self.env["scope"](self.grants))
        self.assertEqual(value["port"], self.port)
        self.assertEqual(len(value["password"]), 43)
        data = self.base / "private/access.json"
        rules = json.loads(data.read_text())[value["user"] + ":" + value["password"]]
        self.assertEqual(len(rules),1)
        self.assertTrue(re.search(rules[0], self.target))
        for wrong in ("other" + self.target, self.target + "0", "serviceXdev-1.test:9000", "socks"):
            self.assertIsNone(re.search(rules[0],wrong))
        self.assertEqual(data.stat().st_mode & 0o777, 0o600)
        service = self.unit.read_text()
        self.assertNotIn(value["password"], service)
        self.assertNotIn(value["password"], str(self.calls))
        self.assertIn("--keyfile ${CREDENTIALS_DIRECTORY}/server.key", service)
        self.assertIn("--authfile ${CREDENTIALS_DIRECTORY}/access.json", service)
        self.assertNotIn("NET_BIND_SERVICE", service)
        self.assertNotIn("--reverse", service)
        self.assertNotIn("--socks5", service)
        self.assertIn(("systemctl", "enable", "--now", self.unit.name),self.calls)
        with self.assertRaises(RuntimeError):
            self.env["install"](self.host, self.port, self.grants)
        self.assertTrue(data.exists() and self.unit.exists())

    def container_fixture(self, mode):
        env = {"__name__": "fixture"}
        script = Path(f".build/setup-{mode}-en.sh").read_text()
        exec("\n".join(script.splitlines()[1:-1]), env)
        env["Path"] = self.env["Path"]
        # Exercise the actual emitted Docker/Compose commands without needing a daemon.
        proc = env["subprocess"] = mock.Mock(wraps=subprocess)
        proc.SubprocessError = subprocess.SubprocessError
        proc.run.return_value = subprocess.CompletedProcess([], 0)
        proc.check_output.return_value = "Fingerprint " + base64.b64encode(bytes(32)).decode() + "\nListening"

        def run(*args):
            self.calls.append(args)
            self.assertEqual(args[0], "docker")
            if "--keygen" in args:
                (self.base / "private/server.key").write_bytes(b"test key")
            if args[1] == "ps" and args[-1].startswith("label=io.chisel-menu.install="):
                return "created-id"
            if args[1] == "inspect":
                return "true"
            return ""
        env["run"] = run
        return env

    def check_container(self, mode):
        env = self.container_fixture(mode)
        with contextlib.redirect_stdout(io.StringIO()) as output:
            env["install"](self.host, self.port, self.grants)
        token = output.getvalue().splitlines()[-1]
        self.assertTrue(token.startswith("CHISEL1:"))
        result = json.loads(base64.b64decode(token.split(":")[1]))
        self.assertEqual(result["scope"], env["scope"](self.grants))
        self.assertEqual(result["host"], self.host)
        self.assertEqual(result["port"], self.port)
        self.assertEqual(result["fingerprint"], base64.b64encode(bytes(32)).decode())
        for path in ["server.key", "access.json"]:
            self.assertEqual((self.base / "private" / path).stat().st_mode & 0o777, 0o600)
        rules = json.loads((self.base / "private/access.json").read_text())
        self.assertEqual(rules, {"chisel-menu:" + result["password"]: ["^" + re.escape(self.target) + "$"]})
        self.assertFalse(self.unit.exists())
        compose = self.base / "compose.yaml"
        self.assertEqual(compose.exists(), mode == "compose")
        self.assertEqual(str(compose) in output.getvalue(), mode == "compose")
        if mode == "compose":
            self.assertIn(("docker","compose","-p",self.base.name,"-f",str(compose),"up","-d","--no-recreate"), self.calls)
            config = compose.read_text()
            self.assertIn("network_mode: host", config)
            self.assertIn("restart: unless-stopped", config)
            self.assertNotIn("ports:", config)
        else:
            self.assertFalse(any(args[1] == "compose" for args in self.calls))
            config = " ".join(next(args for args in self.calls if args[1:3] == ("run","-d")))
            self.assertIn("--network host", config)
            self.assertIn("--restart unless-stopped", config)
            self.assertNotIn("--publish", config)
        for field in ("@sha256:", "/private:/config:ro", "/config/server.key", "/config/access.json",
                      "--host", self.host, "--port", str(self.port)):
            self.assertIn(field, config)
        self.assertNotIn("NET_BIND_SERVICE", config)
        self.assertNotIn(result["password"], config + str(self.calls))
        with self.assertRaises(RuntimeError):
            env["install"](self.host, self.port, self.grants)
        self.assertTrue((self.base / "private/server.key").exists())

    def test_docker(self):
        self.check_container("docker")

    def test_compose(self):
        self.check_container("compose")

    def test_container_conflicts(self):
        for mode in ("docker","compose"):
            env = self.container_fixture(mode)
            env["run"] = mock.Mock(side_effect=lambda *a: "existing-id" if a[1] == "ps" else "")
            with self.assertRaises(RuntimeError):
                env["install"](self.host,self.port,self.grants)
            self.assertFalse(self.base.exists())
            self.assertFalse(any(call.args[1] == "rm" for call in env["run"].call_args_list))

    def test_missing_compose(self):
        env = self.container_fixture("compose")
        env["run"] = mock.Mock(side_effect=["server", FileNotFoundError()])
        with self.assertRaisesRegex(RuntimeError, "Docker Compose"):
            env["install"](self.host,self.port,self.grants)
        self.assertFalse(self.base.exists())

    def test_container_rollback(self):
        for mode in ("docker","compose"):
            env = self.container_fixture(mode)
            self.calls.clear()
            env["verify_container"] = mock.Mock(side_effect=RuntimeError("bad fingerprint"))
            with contextlib.redirect_stdout(io.StringIO()) as output, self.assertRaisesRegex(RuntimeError, "bad fingerprint"):
                env["install"](self.host,self.port,self.grants)
            self.assertNotIn("CHISEL1:", output.getvalue())
            self.assertEqual([args for args in self.calls if args[1] == "rm"], [("docker","rm","-f","created-id")])
            self.assertFalse(self.base.exists())

    def test_rollback(self):
        self.env["verify"] = mock.Mock(side_effect=RuntimeError("bad fingerprint"))
        with self.assertRaisesRegex(RuntimeError, "bad fingerprint"):
            self.env["install"](self.host, self.port, self.grants)
        self.assertFalse(self.base.exists() or self.unit.exists())
        self.env["subprocess"].run.assert_any_call(["systemctl", "disable", "--now", self.unit.name])

    def test_conflict(self):
        with socket.socket() as busy:
            busy.bind((self.host, self.port))
            with self.assertRaises(OSError):
                self.env["install"](self.host, self.port, self.grants)
        self.assertFalse(self.unit.exists() or self.base.exists())
        self.env["subprocess"].run.return_value.stdout = "loaded"
        with self.assertRaises(RuntimeError):
            self.env["install"](self.host, self.port, self.grants)

    def test_address(self):
        self.env["run"] = mock.Mock(side_effect=['[{"dev":"eth0"}]',
            '[{"ifname":"eth0","addr_info":[{"local":"10.1.2.3"}]}]'])
        self.assertEqual(self.env["bind_address"]("auto"), "10.1.2.3")
        for addr in ["0.0.0.0","203.0.113.4","10.1.2.3;id"]:
            with self.assertRaises(ValueError):
                self.env["bind_address"](addr)

    def check_multi(self, mode):
        script = Path(f".build/setup-multi-{mode}.sh")
        for shell in ["/bin/bash", "/bin/zsh"]:
            subprocess.run([shell, "-n", script], check=True)
        env = self.env if mode == "systemd" else self.container_fixture(mode)
        content = {"__name__": "fixture"}
        exec("\n".join(script.read_text().splitlines()[1:-1]), content)
        grants = content["GRANTS"]
        self.assertEqual(len(grants), 9)
        self.assertEqual(content["VERSION"], "1.13.1")
        self.assertEqual(env["server_flags"](grants), ["--reverse", "--socks5"])
        # The fixtures use fixed example ports. The busy-port tests below
        # exercise real sockets on dynamically allocated loopback ports.
        env["check_listeners"] = mock.Mock()
        with contextlib.redirect_stdout(io.StringIO()) as output:
            env["install"](self.host, self.port, grants)
        listeners = env["check_listeners"].call_args[0][2]
        self.assertCountEqual(listeners, [(self.host, 42002, "tcp"), (self.host, 42002, "udp"),
                                         (self.host, 42003, "tcp"), (self.host, 42004, "tcp"),
                                         (self.host, 42004, "udp")])
        token = json.loads(base64.b64decode(output.getvalue().splitlines()[-1].split(":")[1]))
        self.assertEqual(token["scope"], content["scope"](grants))
        acl = json.loads((self.base / "private/access.json").read_text())
        actual = acl["chisel-menu:" + token["password"]]
        expected = ["127.0.0.1:9100", "[::1]:53", "socks", "R:127.0.0.1:42002",
                    "R:127.0.0.1:42003", "R:127.0.0.1:42004"]
        self.assertCountEqual(actual, ["^" + re.escape(addr) + "$" for addr in expected])
        for other in ("127.0.0.1:9101", "127X0X0X1:9100", "127.0.0.1:42002", "R:0.0.0.0:42002", "socks2"):
            self.assertFalse(any(re.search(rule, other) for rule in actual))
        if mode == "systemd":
            config = self.unit.read_text()
        elif mode == "compose":
            config = (self.base / "compose.yaml").read_text()
        else:
            config = " ".join(next(args for args in self.calls if args[1:3] == ("run", "-d")))
        self.assertNotIn(token["password"], config)
        self.assertEqual(config.count("--reverse"), 1)
        self.assertEqual(config.count("--socks5"), 1)

    def test_multi_systemd(self):
        self.check_multi("systemd")

    def test_multi_docker(self):
        self.check_multi("docker")

    def test_multi_compose(self):
        self.check_multi("compose")

    def test_minimal_flags(self):
        flags = self.env["server_flags"]
        self.assertEqual(flags([dict(mode="udp", address=self.target)]), [])
        self.assertEqual(flags([dict(mode="udpsocks", address="socks")]), ["--socks5"])
        self.assertEqual(flags([dict(mode="socks", address="R:127.0.0.1:1080")]), ["--reverse"])
        self.assertEqual(flags([dict(mode="tcp", address="R:127.0.0.1:1090")]), ["--reverse"])

    def test_low_reverse_ports(self):
        grants = [dict(mode="udp", address="R:127.0.0.1:53")]
        self.assertFalse(self.env["needs_bind_service"]([dict(mode="udp", address="127.0.0.1:53")]))
        self.assertTrue(self.env["needs_bind_service"](grants))
        unit = self.env["service"](self.base, self.host, self.port, grants)
        self.assertIn("AmbientCapabilities=CAP_NET_BIND_SERVICE", unit)
        self.assertIn("CapabilityBoundingSet=CAP_NET_BIND_SERVICE", unit)
        self.base.mkdir(parents=True)
        for mode in ("compose", "docker"):
            env = self.container_fixture(mode)
            env["start_container"](self.base, self.base.name, "test=1", ["server"], True)
            if mode == "compose":
                self.assertIn("cap_add: [NET_BIND_SERVICE]", (self.base / "compose.yaml").read_text())
            else:
                self.assertIn("--cap-add NET_BIND_SERVICE", " ".join(self.calls[-1]))

    def test_invalid_permissions(self):
        for bad in ([], [{}], [dict(mode="http", address=self.target)], [dict(mode="tcp", address="socks")],
                    [dict(mode="socks", address=self.target)], [dict(mode="udp", address="R:.*:9000")],
                    [dict(mode="udp", address="R:[::1]:0")], [dict(mode="tcp", address="*.example:9000")],
                    [dict(mode="tcp", address="localhost:80;exit")], [dict(mode="tcp", address="localhost:99999")],
                    [dict(mode="tcp", address=f"{self.host}:{self.port}")]):
            with self.assertRaises(ValueError):
                self.env["install"](self.host, self.port, bad)
            self.assertFalse(self.base.exists())

    def test_reverse_busy(self):
        for kind, mode in ((socket.SOCK_STREAM, "tcp"), (socket.SOCK_DGRAM, "udp"),
                           (socket.SOCK_STREAM, "socks"), (socket.SOCK_DGRAM, "udpsocks")):
            with socket.socket(type=kind) as busy:
                busy.bind((self.host, 0))
                grant = dict(mode=mode, address=f"R:{self.host}:{busy.getsockname()[1]}")
                with self.assertRaisesRegex(OSError, str(busy.getsockname()[1])):
                    self.env["install"](self.host, self.port, [grant])
                self.assertFalse(self.base.exists())
        self.env["check_listeners"](self.host, self.port, [(self.host, self.port, "udp")])

    def test_release(self):
        env = {"__name__":"fixture"}
        exec(source, env)
        data = gzip.compress(b"valid executable")
        with contextlib.redirect_stdout(io.StringIO()), mock.patch("urllib.request.urlopen") as get:
            get.return_value = io.BytesIO(data)
            env["RELEASES"][env["platform"].machine()] = ("amd64",hashlib.sha256(data).hexdigest())
            self.assertEqual(env["download"](), b"valid executable")
            get.return_value = io.BytesIO(data+b"changed")
            with self.assertRaises(ValueError):
                env["download"]()

if __name__ == "__main__":
    os.umask(0o077)
    unittest.main()
