package ledctl

import (
	"encoding/binary"
	"net/netip"
	"slices"
	"syscall"
	"testing"
)

func ndmsg(ifindex int, state uint16, dst []byte) syscall.NetlinkMessage {
	data := make([]byte, 12)
	data[0] = syscall.AF_INET
	binary.NativeEndian.PutUint32(data[4:], uint32(ifindex))
	binary.NativeEndian.PutUint16(data[8:], state)
	attr := func(typ uint16, v []byte) []byte {
		a := make([]byte, 4, 4+len(v)+3)
		binary.NativeEndian.PutUint16(a, uint16(4+len(v)))
		binary.NativeEndian.PutUint16(a[2:], typ)
		a = append(a, v...)
		for len(a)%4 != 0 {
			a = append(a, 0)
		}
		return a
	}
	data = append(data, attr(2, []byte{1, 2, 3, 4, 5, 6})...) // NDA_LLADDR comes first
	data = append(data, attr(1, dst)...)
	return syscall.NetlinkMessage{Header: syscall.NlMsghdr{Type: syscall.RTM_NEWNEIGH}, Data: data}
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
