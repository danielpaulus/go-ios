package ios

import (
	"errors"
	"io"
	"net"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestRsdPortForService(t *testing.T) {
	device := DeviceEntry{
		Rsd: RsdHandshakeResponse{
			Services: map[string]RsdServiceEntry{
				"com.apple.mobile.notification_proxy.shim.remote": {Port: 50123},
			},
		},
	}

	t.Run("service is listed in rsd", func(t *testing.T) {
		port, err := RsdPortForService(device.Rsd, "com.apple.mobile.notification_proxy.shim.remote")
		require.NoError(t, err)
		assert.Equal(t, 50123, port)
	})

	t.Run("service is missing from rsd", func(t *testing.T) {
		_, err := RsdPortForService(device.Rsd, "com.apple.instruments.dtservicehub")
		require.Error(t, err)
		assert.Contains(t, err.Error(), "com.apple.instruments.dtservicehub")
		assert.Contains(t, err.Error(), "developer disk image")
	})
}

// Services provided by the developer disk image are missing from the RSD service list until the
// image is mounted. Connecting to one of them has to fail with that reason instead of dialing
// port 0, which used to surface as an unrelated 'connection refused' on the tunnel address.
func TestConnectToServiceFailsFastWhenServiceIsMissingFromRsd(t *testing.T) {
	device := DeviceEntry{
		Address: "fd00::1",
		Rsd:     RsdHandshakeResponse{Services: map[string]RsdServiceEntry{}},
	}

	t.Run("ConnectToServiceTunnelIface", func(t *testing.T) {
		_, err := ConnectToServiceTunnelIface(device, "com.apple.instruments.dtservicehub")
		require.Error(t, err)
		assert.Contains(t, err.Error(), "not available in RSD")
	})

	t.Run("ConnectToXpcServiceTunnelIface", func(t *testing.T) {
		_, err := ConnectToXpcServiceTunnelIface(device, "com.apple.coredevice.deviceinfo")
		require.Error(t, err)
		assert.Contains(t, err.Error(), "not available in RSD")
	})

	t.Run("ConnectToShimService", func(t *testing.T) {
		_, err := ConnectToShimService(device, "com.apple.mobile.notification_proxy")
		require.Error(t, err)
		assert.Contains(t, err.Error(), "not available in RSD")
	})
}

// A dial to a dead-but-still-routed tunnel address (device rebooted or hung
// while the host-side TUN route stayed up) must fail after go-ios' own dial
// timeout, not the kernel's ~135s SYN timeout, and the error must be
// classifiable as a timeout so staleness handling can key off it (issue #764).
// 192.0.2.1 (TEST-NET-1, RFC 5737) is reserved and never answers, mimicking the
// blackholed-SYN behavior of a dead tunnel.
func TestDialTunnelTCPWithTimeoutFailsFast(t *testing.T) {
	const timeout = 250 * time.Millisecond
	start := time.Now()
	_, err := DialTunnelTCPWithTimeout("192.0.2.1:54321", timeout)
	elapsed := time.Since(start)

	require.Error(t, err)
	assert.Less(t, elapsed, 5*time.Second, "dial must fail well under the kernel SYN timeout")
	if !errors.Is(err, ErrDialTimeout) {
		// Some environments answer TEST-NET-1 with a fast ICMP unreachable or a
		// sandbox denial instead of blackholing the SYN; then this run cannot
		// exercise the timeout classification, only the fast failure above.
		t.Skipf("environment did not blackhole 192.0.2.1, got: %v", err)
	}
}

// ConnectLockdownWithSession returns no connection when it fails, so it has to close the usbmuxd
// socket itself (issue #880).
func TestConnectLockdownWithSessionClosesSocketOnError(t *testing.T) {
	pairRecord := PairRecordData{PairRecordData: ToPlistBytes(PairRecord{HostID: "host"})}

	tests := []struct {
		name            string
		pairReply       interface{}
		connectReply    interface{}
		sessionReply    interface{}
		wantErrContains string
	}{
		{
			name:            "pair record is missing",
			pairReply:       MuxResponse{MessageType: "Result", Number: 2},
			wantErrContains: "could not retrieve PairRecord",
		},
		{
			name:            "connect is refused",
			pairReply:       pairRecord,
			connectReply:    MuxResponse{MessageType: "Result", Number: 3},
			wantErrContains: "Failed connecting to Lockdown with error code:3",
		},
		{
			name:            "session is rejected",
			pairReply:       pairRecord,
			connectReply:    MuxResponse{MessageType: "Result", Number: 0},
			sessionReply:    StartSessionResponse{Request: "StartSession", Error: "InvalidHostID"},
			wantErrContains: "InvalidHostID",
		},
		{
			name:            "session TLS cannot be enabled",
			pairReply:       pairRecord,
			connectReply:    MuxResponse{MessageType: "Result", Number: 0},
			sessionReply:    StartSessionResponse{Request: "StartSession", SessionID: "session", EnableSessionSSL: true},
			wantErrContains: "StartSession failed",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			serverConn := fakeUsbmuxd(t, tt.pairReply, tt.connectReply, tt.sessionReply)

			_, err := ConnectLockdownWithSession(DeviceEntry{DeviceID: 1})
			require.ErrorContains(t, err, tt.wantErrContains)

			_, err = (<-serverConn).Read(make([]byte, 1))
			assert.Equal(t, io.EOF, err, "usbmuxd socket was not closed")
		})
	}
}

func TestConnectLockdownWithSessionKeepsSocketOpenOnSuccess(t *testing.T) {
	serverConn := fakeUsbmuxd(t,
		PairRecordData{PairRecordData: ToPlistBytes(PairRecord{HostID: "host"})},
		MuxResponse{MessageType: "Result", Number: 0},
		StartSessionResponse{Request: "StartSession"},
	)

	lockdown, err := ConnectLockdownWithSession(DeviceEntry{DeviceID: 1})
	require.NoError(t, err)
	defer lockdown.Close()

	require.NoError(t, lockdown.Send(map[string]string{"Request": "QueryType"}))
	msg, err := NewPlistCodec().Decode(<-serverConn)
	require.NoError(t, err)
	assert.Contains(t, string(msg), "QueryType")
}

// fakeUsbmuxd makes go-ios connect to a local usbmuxd stand-in. It answers one ReadPairRecord, Connect
// and StartSession request with the given replies, stopping at the first nil reply, and then hands over
// its side of the connection with a read deadline set.
func fakeUsbmuxd(t *testing.T, pairReply, connectReply, sessionReply interface{}) <-chan net.Conn {
	t.Helper()
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	require.NoError(t, err)
	t.Cleanup(func() { listener.Close() })
	t.Setenv("USBMUXD_SOCKET_ADDRESS", "tcp://"+listener.Addr().String())

	result := make(chan net.Conn, 1)
	go func() {
		defer close(result)
		conn, err := listener.Accept()
		if !assert.NoError(t, err) {
			return
		}
		t.Cleanup(func() { conn.Close() })
		assert.NoError(t, conn.SetDeadline(time.Now().Add(5*time.Second)))

		deviceConn := NewDeviceConnectionWithConn(conn)
		mux := NewUsbMuxConnection(deviceConn)
		for _, reply := range []interface{}{pairReply, connectReply} {
			if reply == nil {
				break
			}
			_, err := mux.ReadMessage()
			assert.NoError(t, err)
			assert.NoError(t, mux.Send(reply))
		}
		if sessionReply != nil {
			lockdown := NewLockDownConnection(deviceConn)
			_, err := lockdown.ReadMessage()
			assert.NoError(t, err)
			assert.NoError(t, lockdown.Send(sessionReply))
		}
		result <- conn
	}()
	return result
}
