//go:build !linux && !android

package main

import (
	"errors"

	"github.com/sagernet/gvisor/pkg/tcpip/stack"
)

func newTunLinkEndpoint(_ int, _ uint32) (stack.LinkEndpoint, func(), error) {
	return nil, nil, errors.New("TUN link endpoint is only supported on Linux/Android")
}
