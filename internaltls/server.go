package internaltls

import (
	"crypto/tls"
	"fmt"
	"net"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"time"
)

// Serves says whether the adapter serves its gRPC API over TLS: internal TLS is on and the
// adapter has a certificate of its own. Internal TLS without a certificate keeps serving plaintext,
// as before.
func (c Config) Serves() bool {
	return c.Enabled && c.CertFile != ""
}

// ServerTLSConfig is what the adapter serves the platform's commands with: its own certificate,
// re-read when the files change on renewal, and mutual TLS -- every caller must present a client
// certificate issued by the installation CA, as the core services do. Nil when [Config.Serves] is
// false. A missing or unreadable certificate, key or CA is an error naming its variable.
func (c Config) ServerTLSConfig() (*tls.Config, error) {
	if !c.Serves() {
		return nil, nil
	}
	if _, err := c.port(); err != nil {
		return nil, err
	}
	pool, err := c.CertPool()
	if err != nil {
		return nil, err
	}
	keys := &keyPair{certFile: c.CertFile, keyFile: c.keyFile()}
	if err := keys.reload(); err != nil {
		return nil, err
	}
	return &tls.Config{
		MinVersion:     tls.VersionTLS12,
		ClientAuth:     tls.RequireAndVerifyClientCert,
		ClientCAs:      pool,
		GetCertificate: keys.get,
		NextProtos:     []string{"h2"},
	}, nil
}

// ServerAddr is the address the TLS listener binds, all interfaces on the TLS port.
func (c Config) ServerAddr() string {
	port, _ := c.port()
	return ":" + strconv.Itoa(port)
}

// AdvertisedEndpoint is the endpoint the adapter registers for the platform to dial: with
// [Config.Serves], grpcs://<host of endpoint>:<TLS port>, which the platform dials over mutual TLS;
// otherwise endpoint unchanged.
func (c Config) AdvertisedEndpoint(endpoint string) string {
	if !c.Serves() {
		return endpoint
	}
	host := strings.TrimPrefix(strings.TrimPrefix(endpoint, "grpcs://"), "grpc://")
	if h, _, err := net.SplitHostPort(host); err == nil {
		host = h
	}
	port, _ := c.port()
	return "grpcs://" + net.JoinHostPort(host, strconv.Itoa(port))
}

func (c Config) port() (int, error) {
	switch {
	case c.Port == 0:
		return DefaultPort, nil
	case c.Port < 0 || c.Port > 65535:
		return 0, fmt.Errorf("internaltls: %s is not a port", PortVar)
	}
	return c.Port, nil
}

func (c Config) keyFile() string {
	if c.KeyFile != "" {
		return c.KeyFile
	}
	return filepath.Join(filepath.Dir(c.CertFile), "tls.key")
}

type keyPair struct {
	certFile, keyFile string
	mu                sync.Mutex
	cert              *tls.Certificate
	certMod, keyMod   time.Time
}

func (k *keyPair) get(*tls.ClientHelloInfo) (*tls.Certificate, error) {
	_ = k.reload()
	k.mu.Lock()
	defer k.mu.Unlock()
	return k.cert, nil
}

// reload re-reads the key pair when either file changed; a renewal caught half-written keeps the
// previous pair until the next handshake.
func (k *keyPair) reload() error {
	certMod, err := modTime(k.certFile, CertFileVar)
	if err != nil {
		return err
	}
	keyMod, err := modTime(k.keyFile, KeyFileVar)
	if err != nil {
		return err
	}
	k.mu.Lock()
	defer k.mu.Unlock()
	if k.cert != nil && certMod.Equal(k.certMod) && keyMod.Equal(k.keyMod) {
		return nil
	}
	cert, err := tls.LoadX509KeyPair(k.certFile, k.keyFile)
	if err != nil {
		return fmt.Errorf("internaltls: cannot load the certificate %s (%s) with the key %s (%s): %w",
			k.certFile, CertFileVar, k.keyFile, KeyFileVar, err)
	}
	k.cert, k.certMod, k.keyMod = &cert, certMod, keyMod
	return nil
}

func modTime(file, variable string) (time.Time, error) {
	info, err := os.Stat(file)
	if err != nil {
		return time.Time{}, fmt.Errorf("internaltls: %s cannot be read (%s): %w", file, variable, err)
	}
	return info.ModTime(), nil
}
