package client

import (
	"testing"
)

func TestWorkerOptions(t *testing.T) {
	w := Config{Auth: "example:password", Arguments: []string{"client", "https://example.test", "127.0.0.1:1234:127.0.0.1:1234"}}
	c, pid, err := w.config()
	if err != nil || pid || c.MaxRetryCount != -1 || c.KeepAlive.String() != "25s" || c.Auth != w.Auth {
		t.Fatal("wrong client defaults")
	}
	w.Arguments = []string{"client", "-v", "--pid", "--tls-skip-verify", "--hostname", "gateway.test", "--sni", "tls.test",
		"--header", "X-Name: test", "--header", "X-Mode: client", "--keepalive", "0s", "--max-retry-count", "0",
		"--min-retry-interval", "200ms", "--max-retry-interval", "1m30s", "https://example.test", "stdio:socks", "R:127.0.0.1:1081:udpsocks"}
	c, pid, err = w.config()
	if err != nil || !pid || !c.Verbose || !c.TLS.SkipVerify || c.TLS.ServerName != "tls.test" || c.Headers.Get("Host") != "gateway.test" ||
		c.Headers.Get("X-Name") != "test" || c.Headers.Get("X-Mode") != "client" || c.KeepAlive != 0 || c.MaxRetryCount != 0 ||
		c.MinRetryInterval.String() != "200ms" || c.MaxRetryInterval.String() != "1m30s" || len(c.Remotes) != 2 {
		t.Fatal("client options were lost")
	}
	w.Arguments = []string{"client", "--unrecognised", "secret"}
	if _, _, err = w.config(); err == nil {
		t.Fatal("unrecognised option was silently dropped")
	}
}
