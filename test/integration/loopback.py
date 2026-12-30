"""Isolated authenticated Chisel with a loopback HTTP endpoint. No production credentials."""
import http.server, runpy, tempfile, pathlib, subprocess, re, time, socket, threading, os, sys
os.umask(0o077)
client=pathlib.Path(".build/chisel-tool").resolve(strict=True)
builder,app=(pathlib.Path(p).resolve(strict=True) for p in sys.argv[1:])
setup = runpy.run_path("internal/tunnel/installer/setup-server.py")
used=set()
def port():
    while True:
        with socket.socket() as s:
            s.bind(("127.0.0.1",0))
            number=s.getsockname()[1]
            if number not in used:
                used.add(number)
                return str(number)
class Handler(http.server.BaseHTTPRequestHandler):
    def log_message(self,*args):pass
    def do_GET(self):
        self.send_response(200)
        self.end_headers()
        self.wfile.write(b'loopback-ok')
with tempfile.TemporaryDirectory() as tmp, http.server.ThreadingHTTPServer(("127.0.0.1",0), Handler) as remote:
    threading.Thread(target=remote.serve_forever,daemon=True).start()
    target=str(remote.server_port)
    private=pathlib.Path(tmp)/"private"
    dest="127.0.0.1:"+target
    grants=[dict(mode="tcp",address=dest)]
    pwd=setup["credentials"](private,grants)
    auth=private/"access.json"
    key=private/"server.key"
    subprocess.run([client,"server","--keygen",key],check=True,capture_output=True)
    gateway=port()
    logfile=pathlib.Path(tmp)/'server.log'
    with logfile.open('w') as f:
        chisel=subprocess.Popen([client,'server','--host','127.0.0.1','--port',gateway,'--keyfile',key,'--authfile',auth],stdout=f,stderr=f)
        try:
            for _ in range(50):
                log=logfile.read_text()
                found=re.search(r'Fingerprint ([A-Za-z0-9+/]{43}=)',log)
                if found and 'Listening' in log:break
                time.sleep(.1)
            else: raise RuntimeError('local fixture failed')
            token=setup["result"]("127.0.0.1",int(gateway),grants,pwd,found.group(1))
            result=subprocess.run([builder,app,'http://127.0.0.1:'+gateway,port(),target,gateway,port()],
                                  input=(token+'\n').encode())
            sys.exit(result.returncode)
        finally:
            chisel.terminate()
            chisel.wait(timeout=5)
            remote.shutdown()
