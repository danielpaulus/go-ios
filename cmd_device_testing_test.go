package main_test

import (
	"net"
	"strings"
	"testing"

	"github.com/danielpaulus/go-ios/ios"
)

// serveUsbmuxd starts a usbmuxd that lists a single device and hangs up on every other request.
func serveUsbmuxd(t *testing.T, udid string) string {
	t.Helper()
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("listen: %v", err)
	}
	t.Cleanup(func() { listener.Close() })

	go func() {
		for {
			conn, err := listener.Accept()
			if err != nil {
				return
			}
			muxConn := ios.NewUsbMuxConnection(ios.NewDeviceConnectionWithConn(conn))
			request, err := muxConn.ReadMessage()
			if err == nil && strings.Contains(string(request.Payload), "ListDevices") {
				_ = muxConn.Send(ios.DeviceList{DeviceList: []ios.DeviceEntry{
					{DeviceID: 1, MessageType: "Attached", Properties: ios.DeviceProperties{DeviceID: 1, SerialNumber: udid}},
				}})
			}
			muxConn.Close()
		}
	}()
	return listener.Addr().String()
}

func TestRunTest_ExitsNonZeroWhenRunFails(t *testing.T) {
	t.Setenv("USBMUXD_SOCKET_ADDRESS", serveUsbmuxd(t, "test-udid"))

	stdout, stderr, code := runCLI(t, "runtest",
		"--test-runner-bundle-id=com.example.runner", "--xctest-config=Example.xctest", "--udid=test-udid")
	if !strings.Contains(stderr, "Failed running Xcuitest") {
		t.Fatalf("missing failure message: %q", stderr)
	}
	if code == 0 {
		t.Fatalf("expected non-zero exit, stdout = %q", stdout)
	}
}
