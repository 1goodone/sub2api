// Standalone TLS listener for the two Responses origins. The existing
// listener remains available for rollback, WebSockets and all other routes.
package main

import (
	"context"
	"crypto/tls"
	"errors"
	"fmt"
	"io"
	"log"
	"net"
	"net/http"
	"net/http/httputil"
	"net/netip"
	"os"
	"os/signal"
	"strings"
	"syscall"
	"time"
)

var sites = map[string]string{os.Getenv("PRIMARY_HOST"): "127.0.0.1:18443", os.Getenv("SECONDARY_HOST"): "127.0.0.1:18444"}

func cert(hello *tls.ClientHelloInfo) (*tls.Certificate, error) {
	host := hello.ServerName
	if _, ok := sites[host]; !ok {
		return nil, fmt.Errorf("unknown origin")
	}
	prefix := "/var/lib/caddy/.local/share/caddy/certificates/acme-v02.api.letsencrypt.org-directory/" + host + "/" + host
	pair, err := tls.LoadX509KeyPair(prefix+".crt", prefix+".key")
	return &pair, err
}

func main() {
	if _, empty := sites[""]; empty || len(sites) != 2 {
		log.Fatal("set two distinct origin hosts")
	}
	probe := os.Getenv("ORIGIN_PROBE")
	ranges, err := os.ReadFile("/etc/sub2-h2/peers")
	if err != nil {
		log.Fatal(err)
	}
	var peers []netip.Prefix
	for _, p := range strings.Fields(string(ranges)) {
		peers = append(peers, netip.MustParsePrefix(p))
	}
	allowed := func(a net.Addr) bool {
		ip := a.(*net.TCPAddr).AddrPort().Addr().Unmap()
		if ip.IsLoopback() {
			return true
		}
		for _, p := range peers {
			if p.Contains(ip) {
				return true
			}
		}
		return false
	}
	proxy := httputil.ReverseProxy{
		Rewrite: func(p *httputil.ProxyRequest) {
			p.Out.URL.Scheme = "http"
			p.Out.URL.Host = sites[p.In.Host]
			p.Out.Host = p.In.Host
			p.SetXForwarded()
			p.Out.Header.Del("X-Origin-Probe")
		},
		Transport: &http.Transport{DialContext: (&net.Dialer{Timeout: 3 * time.Second}).DialContext, DisableCompression: true, DisableKeepAlives: true},
		ErrorLog:  log.New(io.Discard, "", 0),
		ErrorHandler: func(w http.ResponseWriter, r *http.Request, err error) {
			if r.Context().Err() == nil {
				log.Printf("upstream failure host=%s", r.Host)
			}
			http.Error(w, "Bad Gateway", 502)
		},
	}
	serve := func(w http.ResponseWriter, r *http.Request) {
		if _, ok := sites[r.Host]; !ok || r.Host != r.TLS.ServerName || r.URL.RawPath != "" || r.Header.Get("Upgrade") != "" {
			http.Error(w, "Misdirected Request", 421)
			return
		}
		if !(r.Method == "GET" && r.URL.Path == "/health") && !(r.Method == "POST" && (r.URL.Path == "/responses" || r.URL.Path == "/v1/responses" || r.URL.Path == "/api/event_logging/batch")) {
			http.NotFound(w, r)
			return
		}
		if probe != "" && r.Header.Get("X-Origin-Probe") == probe {
			w.Header().Set("X-Origin-Protocol", r.Proto)
			if r.URL.Path == "/api/event_logging/batch" && (r.ContentLength == 2097152 || r.ContentLength == 524288) {
				n, err := io.Copy(io.Discard, http.MaxBytesReader(w, r.Body, 2097152))
				if err != nil || n != r.ContentLength {
					http.Error(w, "Incomplete upload", 400)
					return
				}
				w.Header().Set("X-Received", fmt.Sprint(n))
				w.WriteHeader(200)
				return
			}
		}
		proxy.ServeHTTP(w, r)
	}
	srv := http.Server{Handler: http.HandlerFunc(serve), ReadHeaderTimeout: 10 * time.Second, IdleTimeout: 3 * time.Minute,
		TLSConfig: &tls.Config{MinVersion: tls.VersionTLS12, GetCertificate: cert},
		HTTP2:     &http.HTTP2Config{MaxReceiveBufferPerStream: 2 << 20, MaxReceiveBufferPerConnection: 16 << 20, MaxConcurrentStreams: 250, MaxReadFrameSize: 1 << 20},
		ConnState: func(c net.Conn, s http.ConnState) {
			if s == http.StateNew && !allowed(c.RemoteAddr()) {
				c.Close()
			}
		},
	}
	listener, err := net.Listen("tcp4", ":8443")
	// Start the next origin before asking the previous one to drain.
	if errors.Is(err, syscall.EADDRINUSE) {
		log.Print("waiting for previous listener on 8443")
		for deadline := time.Now().Add(15 * time.Second); errors.Is(err, syscall.EADDRINUSE) && time.Now().Before(deadline); {
			time.Sleep(10 * time.Millisecond)
			listener, err = net.Listen("tcp4", ":8443")
		}
	}
	if err != nil {
		log.Fatal(err)
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	go func() {
		if err := srv.ServeTLS(listener, "", ""); err != http.ErrServerClosed {
			log.Fatal(err)
		}
	}()
	<-ctx.Done()
	if err := srv.Shutdown(context.Background()); err != nil {
		log.Fatal(err)
	}
}
