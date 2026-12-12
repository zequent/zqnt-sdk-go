package internaltls_test

import (
	"crypto/tls"
	"net"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/zequent/zqnt-sdk-go/v3/internaltls"
	"github.com/zequent/zqnt-sdk-go/v3/internaltls/internaltlstest"
	"google.golang.org/grpc"
	"google.golang.org/grpc/credentials"
	"google.golang.org/grpc/health"
	healthpb "google.golang.org/grpc/health/grpc_health_v1"
)

func serving(pki internaltlstest.TestPKI) internaltls.Config {
	return internaltls.Config{Enabled: true, CAFile: pki.CAFile, CertFile: pki.CertFile}
}

func serveHealthBehind(t *testing.T, cfg *tls.Config) string {
	t.Helper()
	lis, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	srv := grpc.NewServer()
	healthpb.RegisterHealthServer(srv, health.NewServer())
	go func() { _ = srv.Serve(tls.NewListener(lis, cfg)) }()
	t.Cleanup(srv.Stop)
	return lis.Addr().String()
}

func TestTheServerSideIsReadFromTheEnvironment(t *testing.T) {
	c := internaltls.FromLookup(lookup(map[string]string{
		"ZQNT_INTERNAL_TLS": "true", "ZQNT_INTERNAL_TLS_CERT": "/certs/tls.crt",
		"ZQNT_INTERNAL_TLS_PORT": "9443", "ZQNT_INTERNAL_TLS_REQUIRE": "true",
	}))
	if !c.Serves() || c.Port != 9443 || !c.Require || c.ServerAddr() != ":9443" {
		t.Fatalf("config = %+v", c)
	}
	if internaltls.FromLookup(lookup(map[string]string{"ZQNT_INTERNAL_TLS": "true"})).Serves() {
		t.Fatal("internal TLS without a certificate must keep serving plaintext")
	}
	if internaltls.FromLookup(lookup(map[string]string{"ZQNT_INTERNAL_TLS_CERT": "/certs/tls.crt"})).Serves() {
		t.Fatal("a certificate without the switch must not serve TLS")
	}
}

func TestWithoutACertificateNothingChanges(t *testing.T) {
	c := internaltls.Config{Enabled: true}
	cfg, err := c.ServerTLSConfig()
	if err != nil || cfg != nil {
		t.Fatalf("ServerTLSConfig = %v, %v", cfg, err)
	}
	if got := c.AdvertisedEndpoint("grpc://edge-adapter:9190"); got != "grpc://edge-adapter:9190" {
		t.Errorf("endpoint = %s", got)
	}
}

func TestTheAdvertisedEndpointIsTheTLSPort(t *testing.T) {
	c := internaltls.Config{Enabled: true, CertFile: "/certs/tls.crt"}
	for in, want := range map[string]string{
		"grpc://edge-adapter:9190": "grpcs://edge-adapter:8443",
		"edge-adapter:9190":        "grpcs://edge-adapter:8443",
		"edge-adapter":             "grpcs://edge-adapter:8443",
		"10.0.0.7:9190":            "grpcs://10.0.0.7:8443",
	} {
		if got := c.AdvertisedEndpoint(in); got != want {
			t.Errorf("%s -> %s, want %s", in, got, want)
		}
	}
	c.Port = 9443
	if got := c.AdvertisedEndpoint("grpc://edge-adapter:9190"); got != "grpcs://edge-adapter:9443" {
		t.Errorf("custom port -> %s", got)
	}
}

func TestOnlyACallerWithACertificateOfTheCAIsServed(t *testing.T) {
	pki := internaltlstest.NewTestPKI(t, t.TempDir())
	cfg, err := serving(pki).ServerTLSConfig()
	if err != nil {
		t.Fatal(err)
	}
	addr := serveHealthBehind(t, cfg)

	if err := check(addr, credentials.NewTLS(pki.Client)); err != nil {
		t.Fatalf("a core service's client certificate: %v", err)
	}
	noCert := pki.Client.Clone()
	noCert.Certificates = nil
	if err := check(addr, credentials.NewTLS(noCert)); err == nil {
		t.Fatal("a caller without a client certificate must be refused")
	}
	other := internaltlstest.NewTestPKI(t, t.TempDir())
	foreign := other.Client.Clone()
	foreign.RootCAs = pki.Client.RootCAs
	if err := check(addr, credentials.NewTLS(foreign)); err == nil {
		t.Fatal("a client certificate of another CA must be refused")
	}
	plain, _ := internaltls.Config{}.TransportCredentials()
	if err := check(addr, plain); err == nil {
		t.Fatal("plaintext must not reach the TLS listener")
	}
}

func TestARenewedCertificateIsServedWithoutARestart(t *testing.T) {
	dir := t.TempDir()
	pki := internaltlstest.NewTestPKI(t, dir)
	cfg, err := serving(pki).ServerTLSConfig()
	if err != nil {
		t.Fatal(err)
	}
	first, err := cfg.GetCertificate(nil)
	if err != nil {
		t.Fatal(err)
	}
	renewed := internaltlstest.NewTestPKI(t, t.TempDir())
	for _, f := range []string{"tls.crt", "tls.key"} {
		b, err := os.ReadFile(filepath.Join(filepath.Dir(renewed.CertFile), f))
		if err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(dir, f), b, 0o600); err != nil {
			t.Fatal(err)
		}
		later := time.Now().Add(time.Hour)
		_ = os.Chtimes(filepath.Join(dir, f), later, later)
	}
	second, err := cfg.GetCertificate(nil)
	if err != nil {
		t.Fatal(err)
	}
	if string(second.Certificate[0]) == string(first.Certificate[0]) {
		t.Fatal("the renewed certificate was not picked up")
	}
}

func TestAMissingCertificateKeyOrCANamesItsVariable(t *testing.T) {
	pki := internaltlstest.NewTestPKI(t, t.TempDir())
	for variable, c := range map[string]internaltls.Config{
		"ZQNT_INTERNAL_TLS_CERT": {Enabled: true, CAFile: pki.CAFile, CertFile: pki.CertFile + ".missing"},
		"ZQNT_INTERNAL_TLS_KEY":  {Enabled: true, CAFile: pki.CAFile, CertFile: pki.CertFile, KeyFile: pki.KeyFile + ".missing"},
		"ZQNT_INTERNAL_TLS_CA":   {Enabled: true, CAFile: pki.CAFile + ".missing", CertFile: pki.CertFile},
		"ZQNT_INTERNAL_TLS_PORT": {Enabled: true, CAFile: pki.CAFile, CertFile: pki.CertFile, Port: -1},
	} {
		if _, err := c.ServerTLSConfig(); err == nil || !strings.Contains(err.Error(), variable) {
			t.Errorf("%s: err = %v", variable, err)
		}
	}
}
