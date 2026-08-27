package transport

import (
	"context"
	"fmt"
	"net"
	"time"

	"example.com/precision-time-control-plane/internal/ntp_wire"
	"example.com/precision-time-control-plane/internal/ptp_wire"
)

type PacketHandler interface {
	HandlePTP(ptp_wire.Header, []byte, net.Addr)
	HandleNTP(ntp_wire.Packet, net.Addr)
}
type UDPListener struct {
	Conn      *net.UDPConn
	Handler   PacketHandler
	MaxPacket int
	Protocol  string
}

func Listen(ctx context.Context, addr, protocol string, h PacketHandler) (*UDPListener, error) {
	a, e := net.ResolveUDPAddr("udp", addr)
	if e != nil {
		return nil, e
	}
	c, e := net.ListenUDP("udp", a)
	if e != nil {
		return nil, e
	}
	u := &UDPListener{Conn: c, Handler: h, MaxPacket: 1500, Protocol: protocol}
	go u.loop(ctx)
	return u, nil
}
func (u *UDPListener) loop(ctx context.Context) {
	defer u.Conn.Close()
	b := make([]byte, u.MaxPacket)
	for {
		_ = u.Conn.SetReadDeadline(time.Now().Add(time.Second))
		n, a, e := u.Conn.ReadFromUDP(b)
		if e != nil {
			if ne, ok := e.(net.Error); ok && ne.Timeout() {
				select {
				case <-ctx.Done():
					return
				default:
					continue
				}
			}
			return
		}
		data := append([]byte(nil), b[:n]...)
		if u.Protocol == "ptp" {
			h, p, e := ptp_wire.Decode(data)
			if e == nil && ptp_wire.ValidateMessage(h) == nil && u.Handler != nil {
				u.Handler.HandlePTP(h, p, a)
			}
		} else {
			p, e := ntp_wire.Decode(data)
			if e == nil && p.ValidateRequest() == nil && u.Handler != nil {
				u.Handler.HandleNTP(p, a)
			}
		}
	}
}
func (u *UDPListener) Close() error {
	if u == nil || u.Conn == nil {
		return nil
	}
	return u.Conn.Close()
}
func ValidateAddress(addr string) error {
	if _, e := net.ResolveUDPAddr("udp", addr); e != nil {
		return fmt.Errorf("invalid UDP address: %w", e)
	}
	return nil
}
