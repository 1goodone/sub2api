# Optional HTTP/2 Responses origin

This standalone Go 1.27 proxy serves two TLS hosts on port 8443. It forwards the primary and secondary hosts to local Responses listeners on ports 18443 and 18444 respectively. Keep the default gateway for WebSockets and other paths.

Build with `go build -o sub2-h2 main.go`. Install the binary and unit at the paths in `sub2-h2.service`. Set `PRIMARY_HOST` and `SECONDARY_HOST` in `/etc/sub2-h2/origin.env` to distinct DNS names with existing Caddy certificates. Place trusted IPv4 proxy CIDRs in `/etc/sub2-h2/peers`, separated by whitespace, and restrict the external port to these proxies. Loopback is allowed for checks.

Leave `ORIGIN_PROBE` unset unless running upload diagnostics. A matching X-Origin-Probe header enables protocol reporting and local byte counting for 512 KiB or 2 MiB event batches; it does not authenticate model requests.

Validate both upstreams before switching. The new listener waits up to 15 seconds for the previous listener to release its port. Send SIGTERM to drain the previous listener and keep its upstreams running until existing streams finish. Verify both TLS hosts and unauthorized Responses requests before retiring the old pair.
