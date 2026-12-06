package vz_test

import (
	"bytes"
	"fmt"
	"io"
	"log"
	"testing"
	"time"

	"github.com/Code-Hex/vz/v4"
)

func TestVirtioSocketListener(t *testing.T) {
	container := newVirtualizationMachine(t)
	t.Cleanup(func() {
		if err := container.Shutdown(); err != nil {
			log.Println(err)
		}
	})

	vm := container.VirtualMachine

	socketDevice := vm.SocketDevices()[0] // already tested in newVirtualizationMachine

	port := 43218
	wantData := "hello"
	done := make(chan struct{})

	listener, err := socketDevice.Listen(uint32(port))
	if err != nil {
		t.Fatal(err)
	}
	defer listener.Close()

	go func() {
		defer close(done)

		conn, err := listener.Accept()
		if err != nil {
			t.Errorf("failed to accept connection: %v", err)
			return
		}
		defer conn.Close()

		destPort := conn.(*vz.VirtioSocketConnection).DestinationPort()
		if port != int(destPort) {
			t.Errorf("want destination port %d but got %d", destPort, port)
			return
		}

		buf := make([]byte, len(wantData))
		n, err := conn.Read(buf)
		if err != nil && err != io.EOF {
			t.Errorf("failed to read data: %v", err)
			return
		}
		got := string(buf[:n])

		if wantData != got {
			t.Errorf("want %q but got %q", wantData, got)
		}
	}()

	session := container.NewSession(t)
	var buf bytes.Buffer
	session.Stderr = &buf
	cmd := fmt.Sprintf("echo %s | socat - VSOCK-CONNECT:2:%d", wantData, port)
	if err := session.Run(cmd); err != nil {
		t.Fatalf("failed to write data to vsock: %v\nstderr: %q", err, buf.String())
	}
	session.Close()

	select {
	case <-done:
	case <-time.After(3 * time.Second):
		t.Fatalf("timeout connection handling after accepted")
	}
}

func TestVirtioSocketConnectionCloseWrite(t *testing.T) {
	container := newVirtualizationMachine(t)
	t.Cleanup(func() {
		if err := container.Shutdown(); err != nil {
			t.Error(err)
		}
	})

	const port = 43219
	listener, err := container.SocketDevices()[0].Listen(port)
	if err != nil {
		t.Fatal(err)
	}
	defer listener.Close()

	deadline := time.Now().Add(10 * time.Second)
	acceptTimeout := time.AfterFunc(time.Until(deadline), func() { listener.Close() })
	defer acceptTimeout.Stop()

	session := container.NewSession(t)
	defer session.Close()
	cmd := fmt.Sprintf("socat -T 5 -t 5 VSOCK-CONNECT:2:%d 'SYSTEM:cat >/tmp/vz-request; tr a-z A-Z </tmp/vz-request'", port)
	if err := session.Start(cmd); err != nil {
		t.Fatal(err)
	}

	conn, err := listener.AcceptVirtioSocketConnection()
	if err != nil {
		t.Fatalf("accept guest connection: %v", err)
	}
	acceptTimeout.Stop()
	defer conn.Close()
	if err := conn.SetDeadline(deadline); err != nil {
		t.Fatal(err)
	}

	if _, err := io.WriteString(conn, "request"); err != nil {
		t.Fatal(err)
	}
	if err := conn.CloseWrite(); err != nil {
		t.Fatalf("close host write side: %v", err)
	}

	const want = "REQUEST"
	reply := make([]byte, len(want))
	if _, err := io.ReadFull(conn, reply); err != nil {
		t.Fatalf("read guest reply after EOF: %v", err)
	}
	if got := string(reply); got != want {
		t.Errorf("guest reply = %q, want %q", got, want)
	}
}
