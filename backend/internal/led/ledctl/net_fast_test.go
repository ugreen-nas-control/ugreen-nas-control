package ledctl

import (
	"errors"
	"strings"
	"testing"
)

const procRouteHdr = "Iface\tDestination\tGateway \tFlags\tRefCnt\tUse\tMetric\tMask\t\tMTU\tWindow\tIRTT\n"

func (r *rig) neighbours(f func(dev, gateway string) ([]string, error)) { r.c.neighbours = f }

func TestDefaultRouteFromProcNeedsNoIP(t *testing.T) {
	r := neighRig(t, "")
	r.write("proc/net/route", procRouteHdr+
		"eth1\t00000000\t0101A8C0\t0003\t0\t0\t200\t00000000\t0\t0\t0\n"+ // 192.168.1.1, metric 200
		"eth0\t00000000\t0100000A\t0003\t0\t0\t100\t00000000\t0\t0\t0\n"+ // 10.0.0.1, metric 100
		"eth0\t0000000A\t00000000\t0001\t0\t0\t100\t00FFFFFF\t0\t0\t0\n"+ // on-link subnet, not default
		"eth2\t00000000\t0102A8C0\t0002\t0\t0\t50\t00000000\t0\t0\t0\n"+ // route down
		"*\t00000000\t00000000\t0201\t0\t0\t0\t00000000\t0\t0\t0\n") // reject route, no interface
	r.neighbours(func(dev, gw string) ([]string, error) {
		if dev != "eth0" || gw != "10.0.0.1" {
			t.Errorf("asked %s %s", dev, gw)
		}
		return []string{"STALE"}, nil
	})
	if dev, gw := r.c.uplinkRoute(); dev != "eth0" || gw != "10.0.0.1" {
		t.Fatalf("route %s/%s", dev, gw)
	}
	fails := 0
	if ok, why := r.c.networkCheck("eth0", &fails); !ok || why != "ok (gateway neighbour STALE)" {
		t.Errorf("ok=%v reason=%q", ok, why)
	}
	if len(r.run.calls) != 0 {
		t.Errorf("commands started: %v", r.run.calls)
	}
}

func TestDefaultRouteFromProcWithoutGateway(t *testing.T) {
	r := neighRig(t, "")
	r.write("proc/net/route", procRouteHdr+"ppp0\t00000000\t00000000\t0001\t0\t0\t0\t00000000\t0\t0\t0\n")
	if dev, gw := r.c.uplinkRoute(); dev != "ppp0" || gw != "" {
		t.Fatalf("route %s/%s", dev, gw)
	}
	// A readable /proc/net/route without a default route is an answer too: `ip` is not asked.
	r.write("proc/net/route", procRouteHdr)
	if dev, _ := r.c.uplinkRoute(); dev != "" || len(r.run.calls) != 0 {
		t.Errorf("dev %q, calls %v", dev, r.run.calls)
	}
}

func TestIPv6OnlyGatewayUsesExistingProbe(t *testing.T) {
	r := neighRig(t, "")
	r.write("proc/net/route", procRouteHdr)
	r.write("sys/net/br0/brif/eth0/x", "")
	r.c.ipv6Route = func() (string, string) { return "br0", "fe80::1" }
	if dev := r.c.networkDevice(); dev != "eth0" {
		t.Fatalf("activity uses %q, want eth0", dev)
	}

	state := "FAILED"
	r.neighbours(func(dev, gateway string) ([]string, error) {
		if dev != "br0" || gateway != "fe80::1" {
			t.Errorf("neighbour lookup for %s/%s, want br0/fe80::1", dev, gateway)
		}
		return []string{state}, nil
	})
	fails := 0
	for i := 1; i <= gatewayFailLimit; i++ {
		if ok, why := r.c.networkCheck("eth0", &fails); ok != (i < gatewayFailLimit) || fails != i {
			t.Errorf("probe %d: ok=%v reason=%q misses=%d", i, ok, why, fails)
		}
	}
	state = "STALE"
	if ok, why := r.c.networkCheck("eth0", &fails); !ok || why != "ok (gateway neighbour STALE)" || fails != 0 {
		t.Errorf("recovery: ok=%v reason=%q misses=%d", ok, why, fails)
	}
	if len(r.run.calls) != 0 {
		t.Errorf("commands started: %v", r.run.calls)
	}

	r.write("proc/net/route", procRouteHdr+"eth0\t00000000\t0100000A\t0003\t0\t0\t100\t00000000\t0\t0\t0\n")
	r.c.ipv6Route = func() (string, string) {
		t.Fatal("looked up IPv6 despite an IPv4 default route")
		return "", ""
	}
	if dev, gateway := r.c.uplinkRoute(); dev != "eth0" || gateway != "10.0.0.1" {
		t.Errorf("dual-stack route = %s/%s, want eth0/10.0.0.1", dev, gateway)
	}
}

func TestRouteFallsBackToIPWithoutProcFile(t *testing.T) {
	r := neighRig(t, "default via 10.0.0.1 dev eth0\n")
	if dev, gw := r.c.uplinkRoute(); dev != "eth0" || gw != "10.0.0.1" || !r.run.called("ip route show default") {
		t.Fatalf("route %s/%s calls %v", dev, gw, r.run.calls)
	}
}

// Every state the kernel reports, as netlink delivers it, ends in the verdict `ip -j neigh` gave.
func TestNetlinkNeighbourDecisionMatchesIP(t *testing.T) {
	for _, tc := range []struct {
		states []string
		want   string
	}{
		{[]string{"REACHABLE"}, "REACHABLE"},
		{[]string{"STALE"}, "STALE"},
		{[]string{"DELAY"}, "DELAY"},
		{[]string{"PROBE"}, "PROBE"},
		{[]string{"PERMANENT"}, "PERMANENT"},
		{[]string{"NOARP"}, "NOARP"},
		{[]string{"FAILED"}, "FAILED"},
		{[]string{"INCOMPLETE"}, "INCOMPLETE"},
		{nil, ""},
		{[]string{"FAILED", "REACHABLE"}, "REACHABLE"}, // an alive entry wins over a dead one
		{[]string{"REACHABLE", "FAILED"}, "REACHABLE"},
		{[]string{"FAILED", "INCOMPLETE"}, "FAILED"},
	} {
		viaNetlink := neighRig(t, "default via 10.0.0.1 dev eth0\n")
		viaNetlink.neighbours(func(string, string) ([]string, error) { return tc.states, nil })
		viaIP := neighRig(t, "default via 10.0.0.1 dev eth0\n")
		if len(tc.states) == 0 {
			viaIP.neigh("")
		} else {
			viaIP.run.outputs["ip -j neigh show 10.0.0.1 dev eth0"] = `[{"dst":"10.0.0.1","state":["` + strings.Join(tc.states, `","`) + `"]}]`
		}
		got, old := viaNetlink.c.gatewayNeighbour("eth0", "10.0.0.1"), viaIP.c.gatewayNeighbour("eth0", "10.0.0.1")
		if got != tc.want || old != tc.want {
			t.Errorf("%v: netlink %q, ip %q, want %q", tc.states, got, old, tc.want)
		}
		if viaNetlink.run.called("ip") {
			t.Errorf("%v: netlink answered but ip ran", tc.states)
		}
	}
}

func TestNeighbourFallsBackToIPOnNetlinkError(t *testing.T) {
	r := neighRig(t, "default via 10.0.0.1 dev eth0\n")
	r.neighbours(func(string, string) ([]string, error) { return nil, errors.New("netlink refused") })
	r.neigh("REACHABLE")
	if got := r.c.gatewayNeighbour("eth0", "10.0.0.1"); got != "REACHABLE" || !r.run.called("ip -j neigh") {
		t.Errorf("got %q, calls %v", got, r.run.calls)
	}
	// ... and on to /proc/net/arp when ip has no answer either.
	r.run.codes["ip -j neigh show 10.0.0.1 dev eth0"] = 2
	r.write("proc/net/arp", "IP address HW type Flags HW address Mask Device\n10.0.0.1 0x1 0x2 aa:bb:cc:dd:ee:ff * eth0\n")
	if got := r.c.gatewayNeighbour("eth0", "10.0.0.1"); got != "COMPLETE" {
		t.Errorf("arp fallback %q", got)
	}
}
