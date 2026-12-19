package main

import (
	"bytes"
	"context"
	"encoding/binary"
	"fmt"
	"net"
	"net/http"
	"net/netip"
	"sort"
	"strings"
	"sync/atomic"
	"syscall"
	"time"
)

type link struct {
	index  int
	prefix netip.Prefix
}

func eligible(name string, kind uint32) bool {
	name = strings.ToLower(name)
	if name == "nekodrop" {
		return true
	}
	for _, block := range []string{"awdl", "vpn", "proxy", "wireguard", "tap-", "vethernet", "virtual", "zerotier", "tailscale", "vmware", "wsl", "loopback"} {
		if strings.Contains(name, block) {
			return false
		}
	}
	return kind == 6 || kind == 71
}
func links() map[link]net.Interface {
	found := make(map[link]net.Interface)
	adapters, _ := net.Interfaces()
	for _, i := range adapters {
		if i.Flags&net.FlagUp == 0 || i.Flags&(net.FlagLoopback|net.FlagPointToPoint) != 0 {
			continue
		}
		row := syscall.MibIfRow{Index: uint32(i.Index)}
		if syscall.GetIfEntry(&row) != nil || !eligible(i.Name, row.Type) {
			continue
		}
		addrs, _ := i.Addrs()
		for _, a := range addrs {
			prefix, err := netip.ParsePrefix(a.String())
			if err == nil && prefix.Addr().Is4() && prefix.Addr().IsPrivate() && prefix.Bits() >= 8 && prefix.Bits() <= 30 {
				found[link{i.Index, prefix}] = i
			}
		}
	}
	return found
}

type active struct {
	s     *http.Server
	m     *net.UDPConn
	ended atomic.Bool
}

func (a *active) close() {
	a.s.Close()
	if a.m != nil {
		a.m.Close()
	}
}
func watchLAN(ctx context.Context, key string, p *pairing, write func(string) bool, display func(string)) {
	servers := map[link]*active{}
	ticker := time.NewTicker(2 * time.Second)
	defer ticker.Stop()
	defer func() {
		for _, a := range servers {
			a.close()
		}
	}()
	last := ""
	for {
		want := links()
		for k, a := range servers {
			if _, ok := want[k]; !ok || a.ended.Load() {
				a.close()
				delete(servers, k)
			}
		}
		labels := []string{}
		available := false
		for k, i := range want {
			addr := net.JoinHostPort(k.prefix.Addr().String(), port)
			a := servers[k]
			if a == nil {
				l, err := net.Listen("tcp4", addr)
				if err != nil {
					continue
				}
				a = &active{s: receiver(addr, key, k.prefix.Masked(), write, p)}
				servers[k] = a
				go func(a *active, l net.Listener) { a.s.Serve(l); a.ended.Store(true) }(a, l)
			}
			if a.m == nil {
				m, err := net.ListenMulticastUDP("udp4", &i, group)
				if err == nil {
					a.m = m
					go func(a *active) { respond(a.m, k.prefix, localName(key)); a.ended.Store(true) }(a)
				}
			}
			if a.m != nil {
				available = true
			}
			labels = append(labels, addr)
		}
		sort.Strings(labels)
		state := "Жду подключения к сети…"
		if len(labels) > 0 {
			if len(labels) > 2 {
				labels = labels[:2]
			}
			state = "Запасной адрес     " + strings.Join(labels, "   •   ")
			if !available {
				state = "Используй адрес     " + strings.Join(labels, "   •   ")
			}
		} else if len(want) > 0 {
			state = fmt.Sprintf("Порт %s занят. Жду освобождения…", port)
		}
		if state != last {
			display(state)
			last = state
		}
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
		}
	}
}

var group = &net.UDPAddr{IP: net.IPv4(224, 0, 0, 251), Port: 5353}

func dnsName(name string) []byte {
	var out []byte
	for _, part := range strings.Split(name, ".") {
		out = append(out, byte(len(part)))
		out = append(out, part...)
	}
	return append(out, 0)
}

// Answer only a question for this machine's exact .local name. No forwarding.
func answer(q, name []byte, ip [4]byte, legacy bool) ([]byte, bool) {
	n := 12 + len(name)
	if len(q) < n+4 || q[2]&0xf8 != 0 || binary.BigEndian.Uint16(q[4:6]) == 0 || !bytes.EqualFold(q[12:n], name) {
		return nil, false
	}
	typ, cls := binary.BigEndian.Uint16(q[n:]), binary.BigEndian.Uint16(q[n+2:])
	if cls&0x7fff != 1 || (typ != 1 && typ != 255 && !(typ == 28 && binary.BigEndian.Uint16(q[4:6]) > 1)) {
		return nil, false
	}
	a := []byte{0, 0, 0x84, 0, 0, 0, 0, 1, 0, 0, 0, 0}
	class := byte(128)
	if legacy {
		copy(a[:2], q[:2])
		a[5] = 1
		a = append(a, q[12:n+4]...)
		class = 0
	}
	a = append(a, name...)
	a = append(a, 0, 1, class, 1, 0, 0, 0, 10, 0, 4)
	return append(a, ip[:]...), legacy || cls&0x8000 != 0
}
func respond(c *net.UDPConn, prefix netip.Prefix, name string) {
	if raw, e := c.SyscallConn(); e == nil {
		raw.Control(func(fd uintptr) {
			for _, k := range []int{syscall.IP_MULTICAST_TTL, syscall.IP_TTL} {
				syscall.SetsockoptInt(syscall.Handle(fd), syscall.IPPROTO_IP, k, 255)
			}
			syscall.SetsockoptInt(syscall.Handle(fd), syscall.IPPROTO_IP, syscall.IP_MULTICAST_LOOP, 1)
		})
	}
	wire := dnsName(name)
	var b [2048]byte
	last := time.Time{}
	for {
		n, src, e := c.ReadFromUDP(b[:])
		if e != nil {
			return
		}
		if !prefix.Contains(src.AddrPort().Addr().Unmap()) || time.Since(last) < 15*time.Millisecond {
			continue
		}
		a, uni := answer(b[:n], wire, prefix.Addr().As4(), src.Port != 5353)
		if a == nil {
			continue
		}
		last = time.Now()
		if !uni {
			src = group
		}
		c.WriteToUDP(a, src)
	}
}
