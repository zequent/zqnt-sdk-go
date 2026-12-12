package edgesdk

import (
	"context"
	"io"
	"log/slog"
	"net"
	"strconv"
	"testing"
	"time"

	edgev3 "github.com/zequent/zqnt-api/go/v3/gen/zqnt/edge/v3"
	"github.com/zequent/zqnt-sdk-go/v3/edge/adapter"
	"github.com/zequent/zqnt-sdk-go/v3/internaltls"
	"github.com/zequent/zqnt-sdk-go/v3/internaltls/internaltlstest"

	"google.golang.org/grpc"
	"google.golang.org/grpc/credentials"
	"google.golang.org/grpc/credentials/insecure"
)

func freePort(t *testing.T) int {
	t.Helper()
	lis, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = lis.Close() }()
	return lis.Addr().(*net.TCPAddr).Port
}

// serveAdapter starts an adapter serving the platform's commands and returns its plaintext address.
func serveAdapter(t *testing.T, cfg internaltls.Config) string {
	t.Helper()
	drone := &struct{ adapter.Base }{}
	drone.MustRegisterCommand("flight.takeoff", nil, nil, noop)
	client, err := NewEdgeClient("127.0.0.1:1", "SN-TLS", drone, WithoutPlatformAuth(), WithInternalTLS(cfg),
		WithLogger(slog.New(slog.NewTextHandler(io.Discard, nil))))
	if err != nil {
		t.Fatal(err)
	}
	lis, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	go func() { _ = client.StartServing(ctx, lis) }()
	t.Cleanup(func() { cancel(); _ = client.Shutdown(context.Background()) })
	return lis.Addr().String()
}

func capabilities(addr string, creds credentials.TransportCredentials) error {
	conn, err := grpc.NewClient(addr, grpc.WithTransportCredentials(creds))
	if err != nil {
		return err
	}
	defer func() { _ = conn.Close() }()
	var lastErr error
	for range 20 {
		ctx, cancel := context.WithTimeout(context.Background(), time.Second)
		_, lastErr = edgev3.NewEdgeAdapterServiceClient(conn).GetCapabilities(ctx,
			&edgev3.GetCapabilitiesRequest{})
		cancel()
		if lastErr == nil {
			return nil
		}
		time.Sleep(50 * time.Millisecond)
	}
	return lastErr
}

func TestThePlatformsCommandsArriveOverMutualTLS(t *testing.T) {
	pki := internaltlstest.NewTestPKI(t, t.TempDir())
	port := freePort(t)
	plainAddr := serveAdapter(t, internaltls.Config{Enabled: true, CAFile: pki.CAFile, CertFile: pki.CertFile, Port: port})
	tlsAddr := net.JoinHostPort("127.0.0.1", strconv.Itoa(port))

	if err := capabilities(tlsAddr, credentials.NewTLS(pki.Client)); err != nil {
		t.Fatalf("over mutual TLS: %v", err)
	}
	noCert := pki.Client.Clone()
	noCert.Certificates = nil
	if err := capabilities(tlsAddr, credentials.NewTLS(noCert)); err == nil {
		t.Fatal("a caller without a client certificate of the CA must be refused")
	}
	if err := capabilities(plainAddr, insecure.NewCredentials()); err != nil {
		t.Fatalf("the plaintext listener stays until required: %v", err)
	}
}

func TestRequireServesTLSOnly(t *testing.T) {
	pki := internaltlstest.NewTestPKI(t, t.TempDir())
	port := freePort(t)
	plainAddr := serveAdapter(t, internaltls.Config{Enabled: true, CAFile: pki.CAFile, CertFile: pki.CertFile,
		Port: port, Require: true})

	if err := capabilities(net.JoinHostPort("127.0.0.1", strconv.Itoa(port)), credentials.NewTLS(pki.Client)); err != nil {
		t.Fatalf("over mutual TLS: %v", err)
	}
	if conn, err := net.DialTimeout("tcp", plainAddr, time.Second); err == nil {
		_ = conn.Close()
		t.Fatal("the plaintext listener must be closed")
	}
}

func TestAnUnreadableAdapterCertificateFailsUpFront(t *testing.T) {
	pki := internaltlstest.NewTestPKI(t, t.TempDir())
	_, err := NewEdgeClient("127.0.0.1:1", "SN-1", &struct{ adapter.Base }{}, WithoutPlatformAuth(),
		WithInternalTLS(internaltls.Config{Enabled: true, CAFile: pki.CAFile, CertFile: pki.CertFile + ".missing"}))
	if err == nil {
		t.Fatal("a missing certificate must stop the adapter at start")
	}
}
