package ledctl

import (
	"encoding/binary"
	"net/netip"
	"slices"
	"syscall"
	"testing"
)

func netlinkAttr(typ uint16, value []byte) []byte {
	a := make([]byte, 4, 4+len(value)+3)
	binary.NativeEndian.PutUint16(a, uint16(4+len(value)))
	binary.NativeEndian.PutUint16(a[2:], typ)
	a = append(a, value...)
	for len(a)%4 != 0 {
		a = append(a, 0)
	}
	return a
}

func ndmsg(ifindex int, state uint16, dst []byte) syscall.NetlinkMessage {
	data := make([]byte, 12)
	data[0] = syscall.AF_INET
	binary.NativeEndian.PutUint32(data[4:], uint32(ifindex))
	binary.NativeEndian.PutUint16(data[8:], state)
	data = append(data, netlinkAttr(2, []byte{1, 2, 3, 4, 5, 6})...) // NDA_LLADDR comes first
	data = append(data, netlinkAttr(1, dst)...)
	return syscall.NetlinkMessage{Header: syscall.NlMsghdr{Type: syscall.RTM_NEWNEIGH}, Data: data}
}

func TestIPv6DefaultRouteFromNetlink(t *testing.T) {
	route := func(index, metric uint32, gateway string) syscall.NetlinkMessage {
		data := make([]byte, syscall.SizeofRtMsg)
		data[0], data[4], data[7] = syscall.AF_INET6, syscall.RT_TABLE_MAIN, syscall.RTN_UNICAST
		data = append(data, netlinkAttr(syscall.RTA_OIF, binary.NativeEndian.AppendUint32(nil, index))...)
		data = append(data, netlinkAttr(syscall.RTA_PRIORITY, binary.NativeEndian.AppendUint32(nil, metric))...)
		if gateway != "" {
			data = append(data, netlinkAttr(syscall.RTA_GATEWAY, netip.MustParseAddr(gateway).AsSlice())...)
		}
		return syscall.NetlinkMessage{Header: syscall.NlMsghdr{Type: syscall.RTM_NEWROUTE}, Data: data}
	}
	vpn := route(5, 0, "fe80::5")
	vpn.Data = append(vpn.Data, netlinkAttr(syscall.RTA_TABLE, binary.NativeEndian.AppendUint32(nil, 1000))...)
	sourceRoute := route(6, 0, "fe80::6")
	sourceRoute.Data[2] = 64
	reject := route(7, 0, "")
	reject.Data[7] = syscall.RTN_UNREACHABLE
	if index, gateway := ipv6DefaultRoute([]syscall.NetlinkMessage{
		vpn, sourceRoute, reject, route(4, 1024, "fe80::4"), route(2, 512, "fe80::2"), route(3, 512, "fe80::3"),
		{Header: syscall.NlMsghdr{Type: syscall.NLMSG_DONE}}, route(8, 0, "fe80::8"),
	}); index != 2 || gateway != netip.MustParseAddr("fe80::2") {
		t.Errorf("default route = %d/%s, want 2/fe80::2", index, gateway)
	}
	if index, gateway := ipv6DefaultRoute([]syscall.NetlinkMessage{route(3, 0, "")}); index != 3 || gateway.IsValid() {
		t.Errorf("on-link default route = %d/%s, want 3 without a gateway", index, gateway)
	}
	if index, _ := ipv6DefaultRoute([]syscall.NetlinkMessage{vpn, sourceRoute, reject}); index != 0 {
		t.Errorf("got an interface %d without a usable default route", index)
	}
}

func TestNeighbourStatesFromNetlink(t *testing.T) {
	gw := netip.MustParseAddr("10.0.0.1")
	msgs := []syscall.NetlinkMessage{
		ndmsg(2, 0x02, []byte{10, 0, 0, 2}), // other host
		ndmsg(3, 0x20, []byte{10, 0, 0, 1}), // other interface
		ndmsg(2, 0x04, []byte{10, 0, 0, 1}), // the gateway: STALE
		{Header: syscall.NlMsghdr{Type: syscall.NLMSG_DONE}},
		ndmsg(2, 0x20, []byte{10, 0, 0, 1}), // after DONE: ignored
	}
	got, err := neighbourStates(msgs, 2, gw)
	if err != nil || !slices.Equal(got, []string{"STALE"}) {
		t.Errorf("got %v, %v", got, err)
	}
	// Each state bit of ndm_state has its name.
	for bit, want := range map[uint16]string{0x01: "INCOMPLETE", 0x02: "REACHABLE", 0x04: "STALE", 0x08: "DELAY", 0x10: "PROBE", 0x20: "FAILED", 0x80: "PERMANENT"} {
		got, _ := neighbourStates([]syscall.NetlinkMessage{ndmsg(2, bit, []byte{10, 0, 0, 1})}, 2, gw)
		if !slices.Equal(got, []string{want}) {
			t.Errorf("bit %#x: %v, want %s", bit, got, want)
		}
	}
	for _, hidden := range []uint16{0, 0x40} {
		if got, _ := neighbourStates([]syscall.NetlinkMessage{ndmsg(2, hidden, []byte{10, 0, 0, 1})}, 2, gw); len(got) != 0 {
			t.Errorf("state %#x must read as no entry: %v", hidden, got)
		}
	}
	v6 := netip.MustParseAddr("fe80::1")
	got, _ = neighbourStates([]syscall.NetlinkMessage{ndmsg(2, 0x02, v6.AsSlice())}, 2, v6)
	if !slices.Equal(got, []string{"REACHABLE"}) {
		t.Errorf("ipv6: %v", got)
	}
	if _, err := neighbourStates([]syscall.NetlinkMessage{{Header: syscall.NlMsghdr{Type: syscall.NLMSG_ERROR}}}, 2, gw); err == nil {
		t.Error("a netlink error must not read as an empty table")
	}
}
