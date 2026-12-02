package datasource

import (
	"errors"
	"net"
	"net/http"
	"net/netip"
	"syscall"
	"time"

	"github.com/slashobserve/slashobserve/internal/egress"
)

// net/http keeps 2 idle connections per host; every call beyond that closes its socket, and the closed sockets fill the ephemeral port range.
const idleConnsPerHost = 1024

var ErrMetadataAddress = errors.New("the address is link-local or a cloud metadata address")

func refuseMetadata(_, address string, _ syscall.RawConn) error {
	ap, err := netip.ParseAddrPort(address)
	if err != nil || egress.MetadataOrLinkLocal(ap.Addr()) {
		return ErrMetadataAddress
	}
	return nil
}

func NewHTTPTransport() *http.Transport {
	t := http.DefaultTransport.(*http.Transport).Clone()
	t.MaxIdleConns = 0
	t.MaxIdleConnsPerHost = idleConnsPerHost
	t.DialContext = NewDialer().DialContext
	return t
}

func NewDialer() *net.Dialer {
	return &net.Dialer{Timeout: 30 * time.Second, KeepAlive: 30 * time.Second, Control: refuseMetadata}
}
