package vz

import (
	"errors"
	"io"
	"net"
	"testing"
	"time"
)

func TestVirtioSocketConnectionUnsupportedHalfClose(t *testing.T) {
	for _, tc := range []struct {
		name      string
		closeSide func(*VirtioSocketConnection) error
	}{
		{"CloseWrite", (*VirtioSocketConnection).CloseWrite},
		{"CloseRead", (*VirtioSocketConnection).CloseRead},
	} {
		t.Run(tc.name, func(t *testing.T) {
			local, peer := net.Pipe()
			defer local.Close()
			defer peer.Close()
			if err := local.SetDeadline(time.Now().Add(5 * time.Second)); err != nil {
				t.Fatal(err)
			}
			conn := &VirtioSocketConnection{rawConn: local}
			if err := tc.closeSide(conn); !errors.Is(err, errors.ErrUnsupported) {
				t.Errorf("got %v, want errors.ErrUnsupported", err)
			}

			go io.Copy(peer, peer)
			if _, err := conn.Write([]byte("x")); err != nil {
				t.Fatal(err)
			}
			var reply [1]byte
			if _, err := io.ReadFull(conn, reply[:]); err != nil || reply[0] != 'x' {
				t.Fatalf("read back %q, %v", reply, err)
			}
		})
	}
}
