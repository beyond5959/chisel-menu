package client

import (
	"errors"
	"flag"
	"io"
	"net/http"
	"os"
	"os/signal"
	"strconv"
	"strings"
	"syscall"
	"time"

	chclient "github.com/jpillora/chisel/client"
	"github.com/jpillora/chisel/share/cos"
)

// Config holds the validated arguments and credentials for a single client process.
type Config struct {
	Arguments   []string
	Auth        string
	Environment map[string]string
}

func (w Config) config() (*chclient.Config, bool, error) {
	c := &chclient.Config{Auth: w.Auth, Headers: make(http.Header)}
	var host, sni string
	var pid bool
	f := flag.NewFlagSet("client", flag.ContinueOnError)
	f.SetOutput(io.Discard)
	f.StringVar(&c.Fingerprint, "fingerprint", "", "")
	f.DurationVar(&c.KeepAlive, "keepalive", 25*time.Second, "")
	f.IntVar(&c.MaxRetryCount, "max-retry-count", -1, "")
	f.DurationVar(&c.MinRetryInterval, "min-retry-interval", 0, "")
	f.DurationVar(&c.MaxRetryInterval, "max-retry-interval", 0, "")
	f.StringVar(&c.Proxy, "proxy", "", "")
	f.StringVar(&host, "hostname", "", "")
	f.StringVar(&sni, "sni", "", "")
	f.StringVar(&c.TLS.CA, "tls-ca", "", "")
	f.StringVar(&c.TLS.Cert, "tls-cert", "", "")
	f.StringVar(&c.TLS.Key, "tls-key", "", "")
	f.BoolVar(&c.TLS.SkipVerify, "tls-skip-verify", false, "")
	f.BoolVar(&pid, "pid", false, "")
	f.BoolVar(&c.Verbose, "v", false, "")
	f.Func("header", "", func(value string) error {
		key, v, ok := strings.Cut(value, ":")
		if !ok {
			return errors.New("invalid header")
		}
		c.Headers.Set(key, strings.TrimSpace(v))
		return nil
	})
	if len(w.Arguments) == 0 || w.Arguments[0] != "client" || f.Parse(w.Arguments[1:]) != nil || f.NArg() < 2 {
		return nil, false, errors.New("invalid Chisel client configuration")
	}
	c.Server, c.Remotes = f.Arg(0), f.Args()[1:]
	if host != "" {
		c.Headers.Set("Host", host)
		c.TLS.ServerName = host
	}
	if sni != "" {
		c.TLS.ServerName = sni
	}
	return c, pid, nil
}

func (w Config) Run() error {
	c, pid, err := w.config()
	if err != nil {
		return err
	}
	// Each job has its own process. No credentials are put in argv or AUTH.
	for k, v := range w.Environment {
		if err := os.Setenv(k, v); err != nil {
			return err
		}
	}
	client, err := chclient.NewClient(c)
	if err != nil {
		return err
	}
	client.Debug = c.Verbose
	if pid {
		if err := os.WriteFile("chisel.pid", []byte(strconv.Itoa(os.Getpid())), 0600); err != nil {
			return err
		}
	}
	// SIGHUP should only wake a pending backoff. A retry request must not
	// kill a connected client while Chisel's temporary listener is absent.
	signals := make(chan os.Signal, 1)
	signal.Notify(signals, syscall.SIGHUP, syscall.SIGUSR2)
	defer signal.Stop(signals)
	go cos.GoStats()
	if err := client.Start(cos.InterruptContext()); err != nil {
		return err
	}
	return client.Wait()
}
