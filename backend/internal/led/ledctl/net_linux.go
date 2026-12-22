package ledctl

import (
	"encoding/binary"
	"errors"
	"net"
	"net/netip"
	"syscall"
)

func netlinkIPv6Route() (dev, gateway string) {
	rib, err := syscall.NetlinkRIB(syscall.RTM_GETROUTE, syscall.AF_INET6)
	if err != nil {
		return "", ""
	}
	msgs, err := syscall.ParseNetlinkMessage(rib)
	if err != nil {
		return "", ""
	}
	index, addr := ipv6DefaultRoute(msgs)
	if index == 0 {
		return "", ""
	}
	iface, err := net.InterfaceByIndex(index)
	if err != nil {
		return "", ""
	}
	if addr.IsValid() && !addr.IsUnspecified() {
		gateway = addr.String()
	}
	return iface.Name, gateway
}

// Use the main routing table, as IPv4 discovery does. A route limited to a source prefix
// cannot be selected without a source address.
func ipv6DefaultRoute(msgs []syscall.NetlinkMessage) (index int, gateway netip.Addr) {
	var best uint32
	for _, m := range msgs {
		switch m.Header.Type {
		case syscall.NLMSG_DONE:
			return index, gateway
		case syscall.NLMSG_ERROR:
			return 0, netip.Addr{}
		case syscall.RTM_NEWROUTE:
		default:
			continue
		}
		// struct rtmsg: family, destination/source prefix lengths, table and route type.
		if len(m.Data) < syscall.SizeofRtMsg || m.Data[0] != syscall.AF_INET6 || m.Data[1] != 0 ||
			m.Data[2] != 0 || m.Data[7] != syscall.RTN_UNICAST {
			continue
		}
		attrs, err := syscall.ParseNetlinkRouteAttr(&m)
		if err != nil {
			continue
		}
		table := uint32(m.Data[4])
		var output, metric uint32
		var via netip.Addr
		for _, attr := range attrs {
			switch attr.Attr.Type {
			case syscall.RTA_OIF, syscall.RTA_PRIORITY, syscall.RTA_TABLE:
				if len(attr.Value) != 4 {
					continue
				}
				value := binary.NativeEndian.Uint32(attr.Value)
				switch attr.Attr.Type {
				case syscall.RTA_OIF:
					output = value
				case syscall.RTA_PRIORITY:
					metric = value
				case syscall.RTA_TABLE:
					table = value
				}
			case syscall.RTA_GATEWAY:
				via, _ = netip.AddrFromSlice(attr.Value)
			}
		}
		if table == syscall.RT_TABLE_MAIN && output != 0 && (index == 0 || metric < best) {
			index, gateway, best = int(output), via, metric
		}
	}
	return index, gateway
}

// Neighbour states of ndm_state, in the order `ip` prints them.
var nudNames = []struct {
	bit  uint16
	name string
}{{0x01, "INCOMPLETE"}, {0x02, "REACHABLE"}, {0x04, "STALE"}, {0x08, "DELAY"}, {0x10, "PROBE"}, {0x20, "FAILED"}, {0x40, "NOARP"}, {0x80, "PERMANENT"}}

// netlinkNeighbours dumps the neighbour table (RTM_GETNEIGH) and returns the state names of the entries for
// gateway on dev, as `ip -j neigh show <gateway> dev <dev>` lists them.
func netlinkNeighbours(dev, gateway string) ([]string, error) {
	addr, err := netip.ParseAddr(gateway)
	if err != nil {
		return nil, err
	}
	iface, err := net.InterfaceByName(dev)
	if err != nil {
		return nil, err
	}
	family := syscall.AF_INET
	if addr.Is6() {
		family = syscall.AF_INET6
	}
	rib, err := syscall.NetlinkRIB(syscall.RTM_GETNEIGH, family)
	if err != nil {
		return nil, err
	}
	msgs, err := syscall.ParseNetlinkMessage(rib)
	if err != nil {
		return nil, err
	}
	return neighbourStates(msgs, iface.Index, addr)
}

// neighbourStates picks the RTM_NEWNEIGH messages (struct ndmsg, then attributes) for ifindex and addr.
func neighbourStates(msgs []syscall.NetlinkMessage, ifindex int, addr netip.Addr) ([]string, error) {
	var states []string
	for _, m := range msgs {
		switch m.Header.Type {
		case syscall.NLMSG_DONE:
			return states, nil
		case syscall.NLMSG_ERROR:
			return nil, errors.New("netlink error")
		case syscall.RTM_NEWNEIGH:
		default:
			continue
		}
		const ndmsgLen = 12 // family, 3 pad bytes, ifindex int32, state uint16, flags, type
		if len(m.Data) < ndmsgLen || int(int32(binary.NativeEndian.Uint32(m.Data[4:8]))) != ifindex {
			continue
		}
		state := binary.NativeEndian.Uint16(m.Data[8:10])
		if state == 0 || state == 0x40 {
			continue // `ip neigh show` hides NONE and NOARP-only entries
		}
		attrs := m.Data[ndmsgLen:]
		for len(attrs) >= 4 {
			n, typ := int(binary.NativeEndian.Uint16(attrs[0:2])), binary.NativeEndian.Uint16(attrs[2:4])
			if n < 4 || n > len(attrs) {
				break
			}
			if dst, ok := netip.AddrFromSlice(attrs[4:n]); ok && typ == 1 && dst == addr { // NDA_DST
				for _, s := range nudNames {
					if state&s.bit != 0 {
						states = append(states, s.name)
					}
				}
			}
			attrs = attrs[min((n+3)&^3, len(attrs)):]
		}
	}
	return states, nil
}
