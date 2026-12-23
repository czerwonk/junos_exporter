// SPDX-License-Identifier: MIT

package firewall

import (
	"context"
	"encoding/xml"
	"testing"

	"github.com/prometheus/client_golang/prometheus"
	dto "github.com/prometheus/client_model/go"

	"github.com/czerwonk/junos_exporter/pkg/connector"
	"github.com/czerwonk/junos_exporter/pkg/rpc"
)

// fakeClient feeds a canned RPC reply to the collector under test.
type fakeClient struct {
	reply []byte
}

func (c *fakeClient) RunCommandAndParse(_ string, obj any) error {
	return xml.Unmarshal(c.reply, obj)
}

func (c *fakeClient) RunCommandAndParseWithParser(_ string, parser rpc.Parser) error {
	return parser(c.reply)
}

func (c *fakeClient) IsSatelliteEnabled() bool { return false }

func (c *fakeClient) IsScrapingLicenseEnabled() bool { return false }

func (c *fakeClient) Device() *connector.Device {
	return &connector.Device{Host: "test-device"}
}

func (c *fakeClient) Context() context.Context { return context.Background() }

// Junos reports filter counters as unsigned 64-bit values. Every count below
// is above the int64 maximum of 9223372036854775807.
const largeCountersReply = `<rpc-reply>
  <firewall-information>
    <filter-information>
      <filter-name>protect-re</filter-name>
      <counter>
        <counter-name>accept-ssh</counter-name>
        <packet-count>9223372036854775808</packet-count>
        <byte-count>9616843611568078860</byte-count>
      </counter>
      <policer>
        <policer-name>police-icmp</policer-name>
        <packet-count>10000000000000000000</packet-count>
        <byte-count>18446744073709551615</byte-count>
      </policer>
    </filter-information>
  </firewall-information>
</rpc-reply>`

func TestCollectCountersAboveInt64(t *testing.T) {
	c := &firewallCollector{}
	cl := &fakeClient{reply: []byte(largeCountersReply)}
	ch := make(chan prometheus.Metric, 16)

	if err := c.Collect(cl, ch, []string{"target"}); err != nil {
		t.Fatalf("Collect returned error: %v", err)
	}
	close(ch)

	got := map[string]float64{}
	for m := range ch {
		var pb dto.Metric
		if err := m.Write(&pb); err != nil {
			t.Fatal(err)
		}
		got[m.Desc().String()] = pb.GetGauge().GetValue()
	}

	tests := []struct {
		name string
		desc *prometheus.Desc
		want uint64
	}{
		{"counter_packets", counterPackets, 9223372036854775808},
		{"counter_bytes", counterBytes, 9616843611568078860},
		{"policer_packets", policerPackets, 10000000000000000000},
		{"policer_bytes", policerBytes, 18446744073709551615},
	}
	for _, tt := range tests {
		if v, ok := got[tt.desc.String()]; !ok || v != float64(tt.want) {
			t.Errorf("%s = %v (present %v), want %v", tt.name, v, ok, float64(tt.want))
		}
	}
}
