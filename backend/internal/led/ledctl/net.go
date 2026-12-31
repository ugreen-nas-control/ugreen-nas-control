package ledctl

import (
	"encoding/binary"
	"encoding/json"
	"fmt"
	"net"
	"regexp"
	"strconv"
	"strings"
)

var (
	routeDevRe = regexp.MustCompile(` dev ([^ ]+)`)
	routeViaRe = regexp.MustCompile(`^default via ([^ ]+)`)
	baseSpeed  = regexp.MustCompile(`[0-9]+base`)
)

// ipRouteDefault lists the IPv4 default routes in `ip route show default` form. They come from /proc/net/route;
// `ip` runs only when that file cannot be read.
func (c *Ctl) ipRouteDefault() []string {
	if lines, ok := procDefaultRoutes(c.Env.ProcNetRoute); ok {
		return lines
	}
	out, _ := c.Run.Output("ip", "route", "show", "default")
	s := string(out)
	if s == "" {
		return nil
	}
	return strings.Split(strings.TrimSuffix(s, "\n"), "\n")
}

// Neighbours belong to the route interface, including Unraid's shim macvlan when host access to custom networks is on.
func (c *Ctl) uplinkRoute() (dev, gateway string) {
	var best int64
	for _, line := range c.ipRouteDefault() {
		if m := routeDevRe.FindStringSubmatch(line); m != nil {
			metric := int64(0)
			fields := strings.Fields(line)
			for i := 0; i+1 < len(fields); i++ {
				if fields[i] == "metric" {
					metric = atoiOr(fields[i+1], 0)
					break
				}
			}
			if dev != "" && metric >= best {
				continue
			}
			best, gateway = metric, ""
			dev = m[1]
			if v := routeViaRe.FindStringSubmatch(line); v != nil {
				gateway = v[1]
			}
		}
	}
	if dev == "" && c.ipv6Route != nil {
		return c.ipv6Route()
	}
	return dev, gateway
}

// networkDevice is the interface behind the default route; a bridge is resolved to its uplink
// (e.g. br0 -> bond0), the first port with a carrier when it has several.
func (c *Ctl) networkDevice() string {
	dev, _ := c.uplinkRoute()
	for depth := 0; dev != "" && depth < 5; depth++ {
		next := ""
		if isDir(c.Env.SysNet + "/" + dev + "/brif") {
			for _, port := range listDir(c.Env.SysNet + "/" + dev + "/brif") {
				if globAny(port, "veth*", "vnet*", "tap*", "docker*", "virbr*") {
					continue
				}
				if next == "" {
					next = port
				}
				if carrier, _ := readLine(c.Env.SysNet + "/" + port + "/carrier"); carrier == "1" {
					next = port
					break
				}
			}
		} else if strings.HasPrefix(dev, "shim-") {
			for _, name := range listDir(c.Env.SysNet + "/" + dev) {
				if member, ok := strings.CutPrefix(name, "lower_"); ok && exists(c.Env.SysNet+"/"+dev+"/"+name) {
					next = member
					break
				}
			}
		}
		if next == "" || next == dev {
			break
		}
		dev = next
	}
	return dev
}

// procDefaultRoutes turns the default routes of /proc/net/route (destination and mask 0, route up, with an
// interface) into `ip route show default` lines. Addresses are hex in host byte order.
func procDefaultRoutes(path string) ([]string, bool) {
	rows, ok := readLines(path)
	if !ok {
		return nil, false
	}
	var out []string
	for _, row := range rows {
		f := strings.Fields(row)
		if len(f) < 8 || f[0] == "Iface" || f[0] == "*" || f[1] != "00000000" || f[7] != "00000000" {
			continue
		}
		flags, err := strconv.ParseUint(f[3], 16, 32)
		if err != nil || flags&0x1 == 0 { // RTF_UP
			continue
		}
		gw, err := strconv.ParseUint(f[2], 16, 32)
		if err != nil {
			continue
		}
		line := "default"
		if gw != 0 {
			var b [4]byte
			binary.NativeEndian.PutUint32(b[:], uint32(gw))
			line += " via " + net.IP(b[:]).String()
		}
		out = append(out, line+" dev "+f[0]+" metric "+f[6])
	}
	return out, true
}

// gatewayFailLimit is how many probes in a row must miss the gateway before the verdict turns red.
const gatewayFailLimit = 3

// linkCheck is the immediate part of the verdict: operstate up, and a carrier on the device or on one of its
// members (a bond keeps its carrier while one port is down).
func (c *Ctl) linkCheck(dev string) (bool, string) {
	state, _ := readLine(c.Env.SysNet + "/" + dev + "/operstate")
	if state != "up" {
		if state == "" {
			state = "unreadable"
		}
		return false, "operstate " + state
	}
	if carrier, _ := readLine(c.Env.SysNet + "/" + dev + "/carrier"); carrier == "0" {
		for _, name := range listDir(c.Env.SysNet + "/" + dev) {
			member, ok := strings.CutPrefix(name, "lower_")
			if !ok || globAny(member, "veth*", "vnet*", "tap*") {
				continue
			}
			if up, _ := readLine(c.Env.SysNet + "/" + member + "/carrier"); up == "1" {
				return true, ""
			}
		}
		return false, "carrier 0"
	}
	return true, ""
}

// neighbourAlive: the kernel neighbour states that mean the gateway's link-layer address is known. The kernel ages
// them without our traffic (REACHABLE -> STALE -> DELAY -> PROBE), so a STALE entry on an idle box is fine.
var neighbourAlive = map[string]bool{"REACHABLE": true, "STALE": true, "DELAY": true, "PROBE": true, "PERMANENT": true, "NOARP": true, "COMPLETE": true}

// pickNeighbourState is the first state, unless a later one is alive and the best so far is not.
func pickNeighbourState(states []string) string {
	best := ""
	for _, s := range states {
		if best == "" || (neighbourAlive[s] && !neighbourAlive[best]) {
			best = s
		}
	}
	return best
}

// gatewayNeighbour is the kernel neighbour state of the gateway on dev ("" = no entry). It sends no packet.
// The table is read over rtnetlink (c.neighbours). When that fails, `ip -j neigh` covers IPv4 and IPv6, and when it
// is missing or prints no JSON, /proc/net/arp answers for IPv4
// (flag 0x2 = complete, reported as COMPLETE; anything else as INCOMPLETE).
func (c *Ctl) gatewayNeighbour(dev, gateway string) string {
	if c.neighbours != nil {
		if states, err := c.neighbours(dev, gateway); err == nil {
			return pickNeighbourState(states)
		}
	}
	out, code := c.Run.Output("ip", "-j", "neigh", "show", gateway, "dev", dev)
	var entries []struct {
		Dst   string   `json:"dst"`
		State []string `json:"state"`
	}
	if code == 0 && json.Unmarshal(out, &entries) == nil {
		var states []string
		for _, e := range entries {
			if e.Dst == gateway {
				states = append(states, e.State...)
			}
		}
		return pickNeighbourState(states)
	}
	if strings.Contains(gateway, ":") {
		return ""
	}
	lines, _ := readLines(c.Env.Proc + "/net/arp")
	for _, line := range lines {
		f := strings.Fields(line)
		if len(f) >= 6 && f[0] == gateway && f[5] == dev {
			if f[2] == "0x2" {
				return "COMPLETE"
			}
			return "INCOMPLETE"
		}
	}
	return ""
}

// gatewayMiss is "" while the gateway has a live neighbour entry, else the reason of this probe's miss. state is
// the neighbour state to show ("" when no gateway is configured). The address and MAC never appear in a reason.
func (c *Ctl) gatewayMiss() (state, miss string) {
	dev, gateway := c.uplinkRoute()
	if gateway == "" {
		return "", ""
	}
	state = c.gatewayNeighbour(dev, gateway)
	switch {
	case state == "":
		return state, "no neighbour entry for the gateway"
	case !neighbourAlive[state]:
		return state, "gateway neighbour " + state
	}
	return state, ""
}

// networkCheck is the verdict the network LED follows: the link is up (immediate) and the gateway has a live
// neighbour entry (red only after gatewayFailLimit misses in a row; fails is that count, kept by the caller). The
// reason says what failed, or that a miss is being counted: "ok (gateway neighbour FAILED, 1 of 3)"; a healthy
// verdict names the state: "ok (gateway neighbour STALE)".
func (c *Ctl) networkCheck(dev string, fails *int) (bool, string) {
	if ok, why := c.linkCheck(dev); !ok {
		*fails = 0
		return false, why
	}
	state, miss := c.gatewayMiss()
	if miss == "" {
		*fails = 0
		if state == "" {
			return true, ""
		}
		return true, "ok (gateway neighbour " + state + ")"
	}
	*fails++
	if *fails >= gatewayFailLimit {
		return false, miss
	}
	return true, fmt.Sprintf("ok (%s, %d of %d)", miss, *fails, gatewayFailLimit)
}

// linkSpeed is the negotiated speed in Mbit/s as printed, "0" when unknown (no link, or the
// driver doesn't say). A bond, bridge or VLAN reports an aggregate or a made-up value, which
// isn't the speed of any cable: it follows its members down to the physical ports and uses
// the fastest one with a link.
func (c *Ctl) linkSpeed(dev string, depth int) string {
	best := "0"
	members := false

	if depth < 5 {
		for _, name := range listDir(c.Env.SysNet + "/" + dev) {
			member, ok := strings.CutPrefix(name, "lower_")
			if !ok || !exists(c.Env.SysNet+"/"+dev+"/"+name) {
				continue
			}
			if globAny(member, "veth*", "vnet*", "tap*") {
				continue
			}
			members = true
			speed := c.linkSpeed(member, depth+1)
			if atoiOr(speed, 0) > atoiOr(best, 0) {
				best = speed
			}
		}
	}
	if atoiOr(best, 0) > 0 {
		return best
	}
	if members {
		return "0"
	}

	speed, _ := readLine(c.Env.SysNet + "/" + dev + "/speed")
	if !isDigits(speed) {
		return "0"
	}
	if n, err := strconv.ParseInt(speed, 10, 64); err == nil && n > 0 {
		return speed
	}
	return "0"
}

// portMaxSpeed is the highest speed (Mbit/s) a port supports according to ethtool, 0 when
// unknown. It does not change while the NAS runs: asked once, then remembered in tmpfs.
func (c *Ctl) portMaxSpeed(name string) string {
	if !c.Run.Has("ethtool") {
		return "0"
	}
	if lines, ok := readLines(c.Env.MaxspeedCache); ok {
		for _, line := range lines {
			f := splitRead(line, 2)
			if f[0] == name {
				return f[1]
			}
		}
	}

	out, _ := c.Run.Output("ethtool", name)
	best := int64(0)
	in := false
	for _, line := range strings.Split(string(out), "\n") {
		if strings.Contains(line, "Supported link modes:") {
			in = true
		}
		if strings.Contains(line, "Supported pause frame use:") {
			in = false
		}
		if !in {
			continue
		}
		for _, m := range baseSpeed.FindAllString(line, -1) {
			if n, _ := strconv.ParseInt(strings.TrimSuffix(m, "base"), 10, 64); n > best {
				best = n
			}
		}
	}
	speed := itoa(best)
	if best > 0 {
		appendFile(c.Env.MaxspeedCache, fmt.Sprintf("%s %s\n", name, speed))
	}
	return speed
}

// networkPortsJSON lists the physical network ports (they have a /device link; bonds,
// bridges and veths don't).
func (c *Ctl) networkPortsJSON() string {
	var parts []string
	for _, name := range listDir(c.Env.SysNet) {
		dir := c.Env.SysNet + "/" + name
		if !exists(dir + "/device") {
			continue
		}
		if name == "lo" || globAny(name, "veth*", "vnet*", "tap*", "docker*", "virbr*", "wl*") {
			continue
		}
		carrier, _ := readLine(dir + "/carrier")
		speed, _ := readLine(dir + "/speed")
		if !isDigits(speed) {
			speed = "0"
		}
		if carrier != "1" {
			speed = "0"
		}
		parts = append(parts, fmt.Sprintf(`{"name": "%s", "link": %t, "speed": %s, "max": %s}`,
			name, carrier == "1", speed, c.portMaxSpeed(name)))
	}
	return "[" + strings.Join(parts, ", ") + "]"
}

// speedColor is "R G B" for a speed in Mbit/s from the saved colours.
func (c *Ctl) speedColor(speed int64) string {
	use := 10
	for _, step := range speedSteps {
		if speed >= int64(step) {
			use = step
		}
	}
	return c.colorCfg("netdev_speed_"+strconv.Itoa(use), defaultSpeedColor(use))
}

func (c *Ctl) speedColorsJSON() string {
	var parts []string
	for _, step := range speedSteps {
		s := strconv.Itoa(step)
		parts = append(parts, fmt.Sprintf(`"%s": "%s"`, s, c.colorCfg("netdev_speed_"+s, defaultSpeedColor(step))))
	}
	return "{" + strings.Join(parts, ", ") + "}"
}
