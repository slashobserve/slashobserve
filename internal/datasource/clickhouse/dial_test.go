package clickhouse

import (
	"errors"
	"testing"

	"github.com/slashobserve/slashobserve/internal/datasource"
)

func TestDriverNeverDialsAMetadataAddress(t *testing.T) {
	for _, address := range []string{"169.254.169.254:9000", "100.100.100.200:9000", "0.0.0.0:9000"} {
		conn, err := dialPublic(t.Context(), address)
		if conn != nil {
			_ = conn.Close()
		}
		if !errors.Is(err, datasource.ErrMetadataAddress) {
			t.Errorf("dial %s = %v, want ErrMetadataAddress", address, err)
		}
	}
}
