"""Exercise the emitted here-document without sudo, remote downloads or a system service."""
import base64, contextlib, gzip, hashlib, io, json, os, pathlib, re, socket
import subprocess, tempfile, unittest, unittest.mock as mock

Path = pathlib.Path
command = Path(".build/setup-command.sh")
template = Path("Resources/setup-server.py").read_text().strip()
source = "\n".join(command.read_text().splitlines()[1:-1])

class Installer(unittest.TestCase):
    def setUp(self):
        self.tmp = tempfile.TemporaryDirectory()
        self.addCleanup(self.tmp.cleanup)
        self.root = Path(self.tmp.name)
        (self.root / "etc/systemd/system").mkdir(parents=True)
        emitted = command.read_text().splitlines()
        self.assertEqual(emitted[-1], "CHISEL_MENU")
        self.assertEqual(re.sub(r"(?ms)^messages = \{.*?^\}", "messages = {}  # Localized by Chisel Menu", source),template)
        self.env = {"__name__": "fixture"}
        exec(compile(source, "setup-server.py", "exec"), self.env)
        self.env["Path"] = lambda path: self.root / path.lstrip("/")
        self.env["download"] = lambda: b"fixture"
        self.calls = []
        def stub_run(*args):
            self.calls.append(args)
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
        self.base = self.root / ("opt/chisel-menu-%s" % self.port)
        self.unit = self.root / ("etc/systemd/system/chisel-menu-%s.service" % self.port)

    def test_command(self):
        subprocess.run(["/bin/bash","-n",command], check=True)
        subprocess.run(["/bin/zsh","-n",command], check=True)

    def test_language(self):
        keys = set(re.findall(r'messages\["(\w+)"\]',template))
        for code,expected in [("en","Setup failed"),("zh-Hans","配置失败")]:
            localized = Path(".build/setup-" + code + ".sh")
            subprocess.run(["/bin/bash","-n",localized],check=True)
            content = "\n".join(localized.read_text().splitlines()[1:-1])
            env = {"__name__":"fixture"}
            exec(compile(content, "setup-server.py", "exec"), env)
            self.assertEqual(keys, set(env["messages"]))
            self.assertIn(expected,env["messages"]["failed"].format("test"))
            self.assertIn("9000",env["messages"]["started"].format("svc","127.0.0.1",8080,"127.0.0.1:9000"))

    def test_setup(self):
        with contextlib.redirect_stdout(io.StringIO()) as out:
            self.env["install"](self.host, self.port, self.target)
        token = out.getvalue().splitlines()[-1]
        self.assertTrue(token.startswith("CHISEL1:"))
        value = json.loads(base64.b64decode(token.split(":")[1]))
        self.assertEqual(value["target"], self.target)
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
        self.assertNotIn("--reverse", service)
        self.assertNotIn("--socks5", service)
        self.assertIn(("systemctl", "enable", "--now", self.unit.name),self.calls)
        with self.assertRaises(RuntimeError):
            self.env["install"](self.host, self.port, self.target)
        self.assertTrue(data.exists() and self.unit.exists())

    def test_rollback(self):
        self.env["verify"] = mock.Mock(side_effect=RuntimeError("bad fingerprint"))
        with self.assertRaisesRegex(RuntimeError, "bad fingerprint"):
            self.env["install"](self.host, self.port, self.target)
        self.assertFalse(self.base.exists() or self.unit.exists())
        self.env["subprocess"].run.assert_any_call(["systemctl", "disable", "--now", self.unit.name])

    def test_conflict(self):
        with socket.socket() as busy:
            busy.bind((self.host, self.port))
            with self.assertRaises(OSError):
                self.env["install"](self.host, self.port, self.target)
        self.assertFalse(self.unit.exists() or self.base.exists())
        self.env["subprocess"].run.return_value.stdout = "loaded"
        with self.assertRaises(RuntimeError):
            self.env["install"](self.host, self.port, self.target)

    def test_address(self):
        self.env["run"] = mock.Mock(side_effect=['[{"dev":"eth0"}]',
            '[{"ifname":"eth0","addr_info":[{"local":"10.1.2.3"}]}]'])
        self.assertEqual(self.env["bind_address"]("auto"), "10.1.2.3")
        for addr in ["0.0.0.0","203.0.113.4","10.1.2.3;id"]:
            with self.assertRaises(ValueError):
                self.env["bind_address"](addr)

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
