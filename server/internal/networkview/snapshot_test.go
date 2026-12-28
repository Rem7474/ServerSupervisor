package networkview

import (
	"reflect"
	"testing"
)

// Agents send the ports of a container in a random order: without a fixed one,
// every report would look like a change of the network.
func TestParseDockerPortsGivesTheSameListForAnyOrder(t *testing.T) {
	a := parseDockerPorts("443/tcp, 0.0.0.0:8080->80/tcp, :::8080->80/tcp, 127.0.0.1:9000->9000/udp")
	b := parseDockerPorts("127.0.0.1:9000->9000/udp, :::8080->80/tcp, 443/tcp, 0.0.0.0:8080->80/tcp")
	if !reflect.DeepEqual(a, b) || portsText(a) != portsText(b) {
		t.Fatalf("order changes the result:\n%+v\n%+v", a, b)
	}
	if len(a) != 4 || a[0].HostPort != 0 || a[0].ContainerPort != 443 {
		t.Fatalf("unpublished port should come first: %+v", a)
	}
	if got := a[3]; got.HostIP != "127.0.0.1" || got.HostPort != 9000 || got.Protocol != "udp" {
		t.Errorf("loopback binding lost: %+v", got)
	}
	if got := a[2]; got.HostIP != "::" || got.HostPort != 8080 || got.ContainerPort != 80 {
		t.Errorf("IPv6 binding lost: %+v", got)
	}
}
