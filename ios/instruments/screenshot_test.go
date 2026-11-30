package instruments

import (
	"bufio"
	"bytes"
	"errors"
	"fmt"
	"image"
	"image/color"
	"image/png"
	"io"
	"net"
	"net/http"
	"strconv"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func testPNG(t *testing.T) []byte {
	t.Helper()
	img := image.NewRGBA(image.Rect(0, 0, 4, 4))
	img.Set(1, 1, color.RGBA{R: 255, A: 255})
	var b bytes.Buffer
	require.NoError(t, png.Encode(&b, img))
	return b.Bytes()
}

// readFrame reads one multipart part, cut by its Content-Length.
func readFrame(t *testing.T, r *bufio.Reader) []byte {
	t.Helper()
	length := -1
	for {
		line, err := r.ReadString('\n')
		require.NoError(t, err)
		line = strings.TrimRight(line, "\r\n")
		if line == "" {
			if length >= 0 {
				break
			}
			continue // the previous part's trailing blank lines
		}
		if v, ok := strings.CutPrefix(strings.ToLower(line), "content-length: "); ok {
			length, err = strconv.Atoi(v)
			require.NoError(t, err)
		}
	}
	frame := make([]byte, length)
	_, err := io.ReadFull(r, frame)
	require.NoError(t, err)
	return frame
}

func listenLocal(t *testing.T) net.Listener {
	t.Helper()
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	require.NoError(t, err)
	return ln
}

func TestMJPEGListenAddress(t *testing.T) {
	assert.Equal(t, "0.0.0.0:3333", mjpegListenAddress("", "3333"), "no --host keeps the old behaviour")
	assert.Equal(t, "127.0.0.1:9500", mjpegListenAddress("127.0.0.1", "9500"))
	assert.Equal(t, "[::1]:9500", mjpegListenAddress("::1", "9500"))
}

func TestServeMJPEGStreamsJPEGFrames(t *testing.T) {
	pngBytes := testPNG(t)
	ln := listenLocal(t)
	done := make(chan error, 1)
	go func() {
		done <- ServeMJPEG(ln, func() ([]byte, error) {
			time.Sleep(5 * time.Millisecond)
			return pngBytes, nil
		})
	}()

	resp, err := http.Get(fmt.Sprintf("http://%s/", ln.Addr()))
	require.NoError(t, err)
	defer resp.Body.Close()
	assert.Equal(t, "multipart/x-mixed-replace; boundary=--BoundaryString", resp.Header.Get("Content-Type"))

	r := bufio.NewReader(resp.Body)
	for i := 0; i < 3; i++ {
		frame := readFrame(t, r)
		assert.Equal(t, []byte{0xff, 0xd8}, frame[:2], "frame %d is a JPEG", i)
	}
	ln.Close()
	select {
	case <-done:
	case <-time.After(5 * time.Second):
		t.Fatal("ServeMJPEG did not return after its listener closed")
	}
}

// Before: a failed screenshot stopped the capture loop but the server kept
// accepting clients and sending them nothing, so a caller could not tell the
// stream was dead.
func TestServeMJPEGReturnsAndClosesWhenCaptureFails(t *testing.T) {
	pngBytes := testPNG(t)
	ln := listenLocal(t)
	addr := ln.Addr().String()
	var shots atomic.Int32
	boom := errors.New("device locked")
	done := make(chan error, 1)
	go func() {
		done <- ServeMJPEG(ln, func() ([]byte, error) {
			if shots.Add(1) > 3 {
				return nil, boom
			}
			time.Sleep(5 * time.Millisecond)
			return pngBytes, nil
		})
	}()

	var err error
	select {
	case err = <-done:
	case <-time.After(5 * time.Second):
		t.Fatal("ServeMJPEG kept running after the capture failed")
	}
	assert.ErrorIs(t, err, boom)
	assert.Contains(t, err.Error(), "screenshot capture stopped")

	_, dialErr := net.DialTimeout("tcp", addr, time.Second)
	assert.Error(t, dialErr, "the listener is closed once capture fails")
}

// Before: frames were handed to each client from a separate goroutine and the
// handler closed the client's channel on disconnect, so a send still in
// flight panicked with "send on closed channel" and took the process down.
func TestServeMJPEGSurvivesClientsComingAndGoing(t *testing.T) {
	pngBytes := testPNG(t)
	ln := listenLocal(t)
	defer ln.Close()
	go func() {
		_ = ServeMJPEG(ln, func() ([]byte, error) {
			time.Sleep(time.Millisecond)
			return pngBytes, nil
		})
	}()
	url := fmt.Sprintf("http://%s/", ln.Addr())

	for i := 0; i < 20; i++ {
		resp, err := http.Get(url)
		require.NoError(t, err)
		readFrame(t, bufio.NewReader(resp.Body))
		resp.Body.Close()
	}

	// Still serving after all those disconnects.
	resp, err := http.Get(url)
	require.NoError(t, err)
	defer resp.Body.Close()
	frame := readFrame(t, bufio.NewReader(resp.Body))
	assert.Equal(t, []byte{0xff, 0xd8}, frame[:2])
}

// A client that stops reading must not hold up the others.
func TestServeMJPEGSlowClientDoesNotBlockOthers(t *testing.T) {
	pngBytes := testPNG(t)
	ln := listenLocal(t)
	defer ln.Close()
	go func() {
		_ = ServeMJPEG(ln, func() ([]byte, error) {
			time.Sleep(time.Millisecond)
			return pngBytes, nil
		})
	}()
	url := fmt.Sprintf("http://%s/", ln.Addr())

	stalled, err := http.Get(url)
	require.NoError(t, err)
	defer stalled.Body.Close() // never read

	resp, err := http.Get(url)
	require.NoError(t, err)
	defer resp.Body.Close()
	r := bufio.NewReader(resp.Body)
	for i := 0; i < 50; i++ {
		readFrame(t, r)
	}
}
