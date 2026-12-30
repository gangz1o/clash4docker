package main

import (
	"errors"
	"math"
	"net/netip"
	"sync"

	"github.com/sagernet/gvisor/pkg/buffer"
	"github.com/sagernet/gvisor/pkg/tcpip"
	"github.com/sagernet/gvisor/pkg/tcpip/checksum"
	"github.com/sagernet/gvisor/pkg/tcpip/header"
	"github.com/sagernet/gvisor/pkg/tcpip/stack"
	"github.com/sagernet/gvisor/pkg/tcpip/transport/udp"
)

var (
	// Tiered fixed-size array pointer pools avoid slice-header boxing on sync.Pool.Put
	// and keep normal 1500B MTU UDP flows at 4 KiB instead of 64 KiB.
	udpSmallBufPool = sync.Pool{
		New: func() any { return new([tunUDPSmallBufSize]byte) },
	}
	udpMediumBufPool = sync.Pool{
		New: func() any { return new([tunUDPMediumBufSize]byte) },
	}
	udpLargeBufPool = sync.Pool{
		New: func() any { return new([socks5UDPLargeBufSize]byte) },
	}
)

func acquireUDPPayloadBuf(size int) ([]byte, func()) {
	switch {
	case size <= tunUDPSmallBufSize:
		p := udpSmallBufPool.Get().(*[tunUDPSmallBufSize]byte)
		return p[:], func() { udpSmallBufPool.Put(p) }
	case size <= tunUDPMediumBufSize:
		p := udpMediumBufPool.Get().(*[tunUDPMediumBufSize]byte)
		return p[:], func() { udpMediumBufPool.Put(p) }
	case size <= socks5UDPLargeBufSize:
		p := udpLargeBufPool.Get().(*[socks5UDPLargeBufSize]byte)
		return p[:], func() { udpLargeBufPool.Put(p) }
	default:
		b := make([]byte, size)
		return b, func() {}
	}
}

func netipToTCPIPAddr(addr netip.Addr, netProto tcpip.NetworkProtocolNumber) (tcpip.Address, bool) {
	u := addr.Unmap()
	switch netProto {
	case header.IPv4ProtocolNumber:
		if !u.Is4() {
			return tcpip.Address{}, false
		}
		return tcpip.AddrFrom4(u.As4()), true
	case header.IPv6ProtocolNumber:
		if !u.Is6() {
			return tcpip.Address{}, false
		}
		return tcpip.AddrFrom16(u.As16()), true
	default:
		return tcpip.Address{}, false
	}
}

func writeUDPToStack(
	s *stack.Stack,
	netProto tcpip.NetworkProtocolNumber,
	srcAddr netip.Addr, srcPort uint16,
	dstAddr netip.Addr, dstPort uint16,
	payload []byte,
) error {
	localAddr, ok := netipToTCPIPAddr(srcAddr, netProto)
	if !ok {
		return errors.New("invalid udp reply source address")
	}
	remoteAddr, ok := netipToTCPIPAddr(dstAddr, netProto)
	if !ok {
		return errors.New("invalid udp reply destination address")
	}

	route, tcErr := s.FindRoute(tunNICID, localAddr, remoteAddr, netProto, false)
	if tcErr != nil {
		return errors.New(tcErr.String())
	}
	defer route.Release()

	pkt := stack.NewPacketBuffer(stack.PacketBufferOptions{
		ReserveHeaderBytes: header.UDPMinimumSize + int(route.MaxHeaderLength()),
		Payload:            buffer.MakeWithData(payload),
	})
	defer pkt.DecRef()

	udpHdr := header.UDP(pkt.TransportHeader().Push(header.UDPMinimumSize))
	pkt.TransportProtocolNumber = udp.ProtocolNumber

	length := uint16(pkt.Size())
	udpHdr.Encode(&header.UDPFields{
		SrcPort: srcPort,
		DstPort: dstPort,
		Length:  length,
	})

	if route.RequiresTXTransportChecksum() {
		xsum := udpHdr.CalculateChecksum(checksum.Combine(
			header.PseudoHeaderChecksum(udp.ProtocolNumber, route.LocalAddress(), route.RemoteAddress(), length),
			pkt.Data().Checksum(),
		))
		if xsum != math.MaxUint16 {
			xsum = ^xsum
		}
		udpHdr.SetChecksum(xsum)
	}

	ttl := route.DefaultTTL()
	if ttl == 0 {
		ttl = 64
	}
	if tcErr := route.WritePacket(stack.NetworkHeaderParams{
		Protocol: udp.ProtocolNumber,
		TTL:      ttl,
		TOS:      0,
	}, pkt); tcErr != nil {
		return errors.New(tcErr.String())
	}
	return nil
}
