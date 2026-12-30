"""Exercise Chisel 1.13.1 on loopback. Creates no real profiles or launch jobs."""
from contextlib import contextmanager, ExitStack
from pathlib import Path
import os
import re
import select
import socket
import socketserver
import struct
import subprocess
import sys
import tempfile
import threading
import time

HOST = '127.0.0.1'
CHISEL = Path(sys.argv[1]).expanduser().resolve(strict=True)
WORKER = Path('.build/client-loopback').resolve(strict=True)
MESSAGE = b'local test data\x00\x81'
os.umask(0o077)


class Echo(socketserver.BaseRequestHandler):
    def handle(self):
        if isinstance(self.request, tuple):
            data, sock = self.request
            sock.sendto(data, self.client_address)
        else:
            data = self.request.recv(4096)
            if data:
                self.request.sendall(data)


class IPv6Echo(socketserver.ThreadingTCPServer):
    address_family = socket.AF_INET6


class TestGateway(socketserver.BaseRequestHandler):
    """Only accept a CONNECT to the fixed local fixture. Check its upgrade request."""
    def headers(self):
        data = bytearray()
        while b'\r\n\r\n' not in data:
            data.extend(receive(self.request, 1))
            assert len(data) <= 8192
        return data

    def handle(self):
        self.request.settimeout(5)
        target = self.server.fixture
        if not self.headers().startswith(f'CONNECT {HOST}:{target} '.encode()):
            return
        with socket.create_connection((HOST, target), timeout=5) as upstream:
            self.request.sendall(b'HTTP/1.1 200 OK\r\n\r\n')
            headers = self.headers()
            assert all(value in headers for value in [b'Host: gateway.example', b'X-Chisel-Menu: test',
                                                      b'X-Client: mac', b'?client=mac '])
            self.server.verified = True
            upstream.sendall(headers)
            peers = {upstream: self.request, self.request: upstream}
            while True:
                ready, _, _ = select.select(list(peers), [], [], 5)
                if not ready:
                    return
                for source in ready:
                    data = source.recv(65536)
                    if not data:
                        return
                    peers[source].sendall(data)


@contextmanager
def endpoint(cls, host=HOST):
    with cls((host, 0), Echo) as server:
        thread = threading.Thread(target=server.serve_forever, daemon=True)
        thread.start()
        try:
            yield server.server_address[1]
        finally:
            server.shutdown()
            thread.join()


@contextmanager
def process(args, log, stdin=subprocess.DEVNULL, stdout=None):
    with log.open('wb') as f:
        proc = subprocess.Popen(args, stdin=stdin, stdout=stdout or f, stderr=f)
        try:
            yield proc
        except BaseException:
            print(log.read_text(errors='replace')[-3000:], file=sys.stderr)
            raise
        finally:
            if proc.poll() is None:
                proc.terminate()
                try:
                    proc.wait(timeout=5)
                except subprocess.TimeoutExpired:
                    proc.kill()
                    proc.wait()


def wait_for(proc, path, pattern):
    for _ in range(100):
        match = re.search(pattern, path.read_text(errors='replace'), re.S)
        if match:
            return match
        if proc.poll() is not None:
            break
        time.sleep(.05)
    raise RuntimeError('timed out waiting for ' + pattern)


def receive(sock, size):
    data = bytearray()
    while len(data) < size:
        packet = sock.recv(size - len(data))
        if not packet:
            raise EOFError('short response')
        data.extend(packet)
    return bytes(data)


def tcp(port, host=HOST):
    with socket.create_connection((host, port), timeout=4) as sock:
        sock.sendall(MESSAGE)
        assert receive(sock, len(MESSAGE)) == MESSAGE


def udp(port, envelope=b''):
    with socket.socket(socket.AF_INET, socket.SOCK_DGRAM) as sock:
        sock.settimeout(4)
        sock.sendto(envelope + MESSAGE, (HOST, port))
        assert sock.recv(4096) == envelope + MESSAGE


def socks(port, target, datagram=False):
    # The request and destination are both restricted to our own echo server.
    with socket.create_connection((HOST, port), timeout=4) as sock:
        sock.sendall(bytes([5, 1, 0]))
        assert receive(sock, 2) == bytes([5, 0])
        address = bytes([1]) + socket.inet_aton(HOST) + struct.pack('!H', target)
        if datagram:
            sock.sendall(bytes([5, 3, 0, 1]) + bytes(6))
            reply = receive(sock, 10)
            assert reply[:4] == bytes([5, 0, 0, 1]) and struct.unpack('!H', reply[-2:])[0] == port
            udp(port, bytes(3) + address)
        else:
            sock.sendall(bytes([5, 1, 0]) + address)
            assert receive(sock, 10)[:4] == bytes([5, 0, 0, 1])
            sock.sendall(MESSAGE)
            assert receive(sock, len(MESSAGE)) == MESSAGE


def certificates(folder):
    def openssl(*args):
        subprocess.run(['/usr/bin/openssl', *args], cwd=folder, check=True, capture_output=True)

    openssl('req', '-new', '-x509', '-newkey', 'rsa:2048', '-nodes', '-days', '1',
            '-subj', '/CN=Local Test CA', '-keyout', 'ca.key', '-out', 'ca.pem')
    for name, usage in [('client', 'clientAuth'), ('server', 'serverAuth')]:
        (folder / 'extensions').write_text('subjectAltName=DNS:localhost\nextendedKeyUsage=' + usage + '\n')
        openssl('req', '-new', '-newkey', 'rsa:2048', '-nodes', '-subj', '/CN=localhost',
                '-keyout', name+'.key', '-out', name+'.csr')
        openssl('x509', '-req', '-in', name+'.csr', '-CA', 'ca.pem', '-CAkey', 'ca.key',
                '-CAcreateserial', '-days', '1', '-extfile', 'extensions', '-out', name+'.pem')


def exercise(folder, mode, tcp_target, udp_target):
    folder.mkdir()
    binary = folder / '.local/bin/chisel'
    binary.parent.mkdir(parents=True)
    binary.symlink_to(CHISEL)
    with ExitStack() as stack:
        ports = []
        for _ in range(5):
            listener = stack.enter_context(socket.socket())
            listener.bind((HOST, 0))
            port = listener.getsockname()[1]
            stack.enter_context(socket.socket(socket.AF_INET, socket.SOCK_DGRAM)).bind((HOST, port))
            ports.append(port)
    gateway, local, proxy, dual, reverse = ports
    server_log, client_log = folder / 'server.log', folder / 'test.log'
    args = [CHISEL, 'server', '--host', HOST, '--port', str(gateway)]
    scheme = 'ws'
    if mode == 'tls':
        scheme = 'wss'
        certificates(folder)
        args += ['--tls-ca', folder/'ca.pem', '--tls-key', folder/'server.key', '--tls-cert', folder/'server.pem']
    values = [tcp_target, udp_target, local, proxy, dual, reverse] if mode != 'tls' else [tcp_target, local]
    if mode == 'proxy':
        values = [tcp_target, local, proxy]
    if mode == 'ipv6':
        values = [tcp_target, local]
    client = [WORKER, folder, mode, f'{scheme}://{HOST}:{gateway}', 'run', *map(str, values)]
    # Run only the ACL, flag and receipt logic from the actual Swift-generated
    # heredoc. Use the local binary instead of installing a service.
    script = subprocess.check_output([*client[:4], 'plan', *client[5:]], text=True)
    setup = {"__name__": "fixture"}
    exec("\n".join(script.splitlines()[1:-1]), setup)
    grants = setup["GRANTS"]
    listeners = setup["validate_grants"](HOST, gateway, grants)
    setup["check_listeners"](HOST, gateway, listeners)
    password = setup["credentials"](folder / 'private', grants)
    args += ['--authfile', folder/'private/access.json', *setup["server_flags"](grants)]
    with process(args, server_log) as server:
        pin = wait_for(server, server_log, r'Fingerprint ([A-Za-z0-9+/]{43}=).*Listening').group(1)
        (folder / 'setup-token').write_text(setup["result"](HOST, gateway, grants, password, pin))
        with ExitStack() as stack:
            if mode == 'proxy':
                inspector = stack.enter_context(socketserver.ThreadingTCPServer((HOST, proxy), TestGateway))
                inspector.fixture = gateway
                inspector.verified = False
                threading.Thread(target=inspector.serve_forever, daemon=True).start()
                stack.callback(inspector.shutdown)
            proc = stack.enter_context(process(client, client_log,
                                               stdin=subprocess.PIPE if mode == 'stdio' else subprocess.DEVNULL,
                                               stdout=subprocess.PIPE if mode == 'stdio' else None))
            wait_for(proc, client_log, r'Connected \(Latency')
            pid_file, = folder.rglob('chisel.pid')
            assert int(pid_file.read_text()) == proc.pid
            if mode == 'stdio':
                proc.stdin.write(MESSAGE)
                proc.stdin.flush()
                assert select.select([proc.stdout], [], [], 5)[0]
                assert os.read(proc.stdout.fileno(), 4096) == MESSAGE
            else:
                tcp(local, '::1' if mode == 'ipv6' else HOST)
                if mode == 'proxy':
                    assert inspector.verified
                if mode in ('mixed', 'reverse'):
                    udp(local)
                    socks(proxy, tcp_target)
                    socks(dual, tcp_target)
                    socks(dual, udp_target, datagram=True)
                    if mode == 'mixed':
                        tcp(reverse)
                        udp(reverse)
                state = subprocess.check_output([WORKER, folder, 'status', str(proc.pid)], text=True)
                assert state.strip() == 'connected', state
            print('PASS: generated server permissions, credential import and real Chisel client', mode)


with tempfile.TemporaryDirectory() as tmp, endpoint(socketserver.ThreadingTCPServer) as t, endpoint(socketserver.ThreadingUDPServer) as u:
    for test in ['mixed', 'reverse', 'stdio', 'tls', 'proxy']:
        exercise(Path(tmp) / test, test, t, u)

    with endpoint(IPv6Echo, '::1') as t6:
        exercise(Path(tmp) / 'ipv6', 'ipv6', t6, u)
