import Darwin
import Foundation

// The Python harness owns the temporary home, server and echo endpoints.
// Exercise the actual store and exec path without loading real LaunchAgents.
@main struct ClientLoopback {
    static func main() throws {
        umask(0o077)
        let args = CommandLine.arguments
        let store = Store(home:URL(fileURLWithPath:args[1]))
        if args[2] == "status" {
            guard let profile = store.load().0.first else { throw Problem("missing test profile") }
            let snapshot = Snapshot.running(profile,sockets:try run("/usr/sbin/lsof",
                ["-nP","-a","-p",args[3],"-i","-FfpPnT"]).body,log:readTail(store.home.appendingPathComponent("test.log")))
            print(snapshot.state.rawValue,snapshot.note)
            return
        }
        let mode = args[2]
        let ports = Array(args.dropFirst(5))
        var p = Profile(name:"Loopback",server:args[3],login:false)
        p.options.maxRetryCount = "1"
        p.options.minRetryInterval = "100ms"
        p.options.maxRetryInterval = "1s"
        p.options.keepAlive = "2s"
        p.options.environment = ["CHISEL_WS_TIMEOUT":"5s","CHISEL_SSH_TIMEOUT":"5s"]
        p.options.verbose = true
        p.options.pid = true
        p.http.headers = "X-Chisel-Menu: test\nX-Client: mac"
        if mode == "stdio" {
            p.rules = [ForwardRule(kind:.stdio,port:ports[0])]
        } else if mode == "ipv6" {
            p.rules = [ForwardRule(bind:"::1",local:ports[1],target:"[::1]",port:ports[0])]
        } else if mode == "proxy" {
            p.http.proxy = "http://127.0.0.1:" + ports[2]
            p.options.hostname = "gateway.example"
            p.http.query = "client=mac"
            p.rules = [ForwardRule(local:ports[1],port:ports[0])]
        } else if mode == "tls" {
            p.options.ca = store.home.appendingPathComponent("ca.pem").path
            p.options.cert = store.home.appendingPathComponent("client.pem").path
            p.options.key = store.home.appendingPathComponent("client.key").path
            p.options.sni = "localhost"
            p.options.hostname = "localhost"
            p.rules = [ForwardRule(local:ports[1],port:ports[0])]
        } else {
            let reverse = mode == "reverse"
            p.rules = [
                ForwardRule(reverse:reverse,local:ports[2],port:ports[0]),
                ForwardRule(kind:.udp,reverse:reverse,local:ports[2],port:ports[1]),
                ForwardRule(kind:.socks,reverse:reverse,local:ports[3]),
                ForwardRule(kind:.udpsocks,reverse:reverse,local:ports[4]),
            ]
            if mode == "mixed" {
                p.rules += [ForwardRule(reverse:true,local:ports[5],port:ports[0]),
                            ForwardRule(kind:.udp,reverse:true,local:ports[5],port:ports[1])]
            }
        }
        var setup = ServerSetup(p)
        setup.listen = String(URLComponents(string:p.server)!.port!)
        setup.bind = "127.0.0.1"
        if args[4] == "plan" {
            print(try setup.command())
            return
        }
        let credentials = try setup.parse(String(contentsOf:store.home.appendingPathComponent("setup-token"),encoding:.utf8))
        p.user = credentials.user
        p.fingerprint = credentials.fingerprint
        try store.save(p,password:credentials.password,connect:false,editing:nil)
        try store.worker(p.id,foreground:p.foreground)
    }
}
