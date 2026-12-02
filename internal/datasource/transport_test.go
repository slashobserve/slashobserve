package datasource

import (
	"errors"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"sync"
	"sync/atomic"
	"testing"
)

func burst(t *testing.T, client *http.Client, url string, n int) {
	t.Helper()
	release := make(chan struct{})
	var started, finished sync.WaitGroup
	started.Add(n)
	finished.Add(n)
	for range n {
		go func() {
			defer finished.Done()
			resp, err := client.Get(url)
			started.Done()
			if err != nil {
				t.Errorf("get: %v", err)
				return
			}
			<-release
			_, _ = io.Copy(io.Discard, resp.Body)
			_ = resp.Body.Close()
		}()
	}
	started.Wait()
	close(release)
	finished.Wait()
}

func TestNewHTTPTransportKeepsConnectionsOfConcurrentCalls(t *testing.T) {
	var opened atomic.Int64
	srv := httptest.NewUnstartedServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte("ok"))
	}))
	srv.Config.ConnState = func(_ net.Conn, state http.ConnState) {
		if state == http.StateNew {
			opened.Add(1)
		}
	}
	srv.Start()
	defer srv.Close()

	transport := NewHTTPTransport()
	defer transport.CloseIdleConnections()
	client := &http.Client{Transport: transport}

	const concurrent = 32
	burst(t, client, srv.URL, concurrent)
	before := opened.Load()
	burst(t, client, srv.URL, concurrent)
	if redialed := opened.Load() - before; redialed != 0 {
		t.Fatalf("the second burst of %d concurrent calls opened %d new connections, want 0", concurrent, redialed)
	}
}

func TestRefuseMetadataRefusesEveryLinkLocalOrMetadataAddress(t *testing.T) {
	for _, address := range []string{
		"169.254.169.254:80", "[fe80::1]:80", "[::ffff:169.254.169.254]:80", "0.0.0.0:80", "[::]:80",
		"100.100.100.200:80", "192.0.0.192:80", "168.63.129.16:80", "[fd00:ec2::254]:80", "[fd00:ec2::23]:80", "[fd20:ce::254]:80",
		"not-an-address",
	} {
		if err := refuseMetadata("tcp", address, nil); !errors.Is(err, ErrMetadataAddress) {
			t.Errorf("refuseMetadata(%q) = %v, want ErrMetadataAddress", address, err)
		}
	}
	for _, address := range []string{"127.0.0.1:80", "10.0.0.1:80", "100.100.100.201:80", "[fd00:ec2::253]:80", "[fd00::1]:80"} {
		if err := refuseMetadata("tcp", address, nil); err != nil {
			t.Errorf("refuseMetadata(%q) = %v, want nil", address, err)
		}
	}
}

func TestTransportNeverDialsAMetadataAddress(t *testing.T) {
	conn, err := NewHTTPTransport().DialContext(t.Context(), "tcp", "169.254.169.254:80")
	if conn != nil {
		_ = conn.Close()
	}
	if !errors.Is(err, ErrMetadataAddress) {
		t.Errorf("dial = %v, want ErrMetadataAddress", err)
	}
}

func TestTransportStillReachesALoopbackServer(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) {}))
	t.Cleanup(server.Close)
	client := &http.Client{Transport: NewHTTPTransport()}

	resp, err := client.Get(server.URL)
	if err != nil {
		t.Fatal(err)
	}
	_ = resp.Body.Close()
}
