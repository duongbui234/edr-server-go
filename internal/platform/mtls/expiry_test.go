package mtls

import (
	"crypto/tls"
	"crypto/x509"
	"log/slog"
	"testing"
	"time"

	"github.com/prometheus/client_golang/prometheus"
	"github.com/stretchr/testify/require"
)

// TestObserveExpiryReportsTheEarliestCertificate: dịch vụ có hai cặp khoá (một
// để gọi, một để nhận) xuất hạn của cặp hết trước, vì cặp đó làm đường của nó
// đứt trước.
func TestObserveExpiryReportsTheEarliestCertificate(t *testing.T) {
	t.Parallel()
	identity := func(notAfter time.Time) *Identity {
		return &Identity{pair: tls.Certificate{Leaf: &x509.Certificate{NotAfter: notAfter, DNSNames: []string{DetectionEngine}}}}
	}
	sooner, later := time.Date(2027, 3, 1, 0, 0, 0, 0, time.UTC), time.Date(2027, 9, 1, 0, 0, 0, 0, time.UTC)
	for name, pair := range map[string][2]time.Time{"cặp gọi hết trước": {sooner, later}, "cặp nhận hết trước": {later, sooner}} {
		registry := prometheus.NewRegistry()
		identity(pair[0]).ObserveExpiry(t.Context(), slog.New(slog.DiscardHandler), registry, identity(pair[1]))
		families, err := registry.Gather()
		require.NoError(t, err)
		require.Len(t, families, 1, name)
		require.Equal(t, "edr_internal_certificate_not_after_timestamp_seconds", families[0].GetName())
		require.InDelta(t, float64(sooner.Unix()), families[0].GetMetric()[0].GetGauge().GetValue(), 0, name)
	}
}
