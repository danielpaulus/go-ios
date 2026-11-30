package instruments

import (
	"bytes"
	"fmt"
	"image/jpeg"
	"image/png"
	"io"
	"net"
	"net/http"
	"sync"
	"time"

	"github.com/danielpaulus/go-ios/ios"
	dtx "github.com/danielpaulus/go-ios/ios/dtx_codec"
	"github.com/danielpaulus/go-ios/ios/golog"
)

const screenshotServiceName string = "com.apple.instruments.server.services.screenshot"

type ScreenshotService struct {
	channel *dtx.Channel
	conn    *dtx.Connection
}

func NewScreenshotService(device ios.DeviceEntry) (*ScreenshotService, error) {
	dtxConn, err := connectInstruments(device)
	if err != nil {
		return nil, err
	}
	processControlChannel := dtxConn.RequestChannelIdentifier(screenshotServiceName, loggingDispatcher{dtxConn})
	return &ScreenshotService{channel: processControlChannel, conn: dtxConn}, nil
}

func (d *ScreenshotService) Close() {
	d.conn.Close()
}

func (d *ScreenshotService) TakeScreenshot() ([]byte, error) {
	msg, err := d.channel.MethodCall("takeScreenshot")
	if err != nil {
		return nil, fmt.Errorf("TakeScreenshot: %s", err)
	}
	if len(msg.Payload) == 0 {
		return nil, fmt.Errorf("TakeScreenshot: empty response payload")
	}
	imageBytes, ok := msg.Payload[0].([]byte)
	if !ok {
		return nil, fmt.Errorf("TakeScreenshot: unexpected payload type %T", msg.Payload[0])
	}

	return imageBytes, nil
}

// StartMJPEGStreamingServer serves the device's screen as an MJPEG stream on
// host:port until the screenshot service fails or the listener closes. An
// empty host binds every interface (0.0.0.0), as before this option existed;
// pass "127.0.0.1" to keep the stream local to this machine.
func StartMJPEGStreamingServer(device ios.DeviceEntry, host string, port string) error {
	conn, err := NewScreenshotService(device)
	if err != nil {
		return err
	}
	defer conn.Close()

	addr := mjpegListenAddress(host, port)
	ln, err := net.Listen("tcp", addr)
	if err != nil {
		return err
	}
	golog.Info("starting server, open your browser here", "module", logModule, "udid", device.Properties.SerialNumber, "addr", addr, "url", fmt.Sprintf("http://%s/", addr))
	return ServeMJPEG(ln, conn.TakeScreenshot)
}

// mjpegListenAddress joins host and port, defaulting the host to 0.0.0.0.
func mjpegListenAddress(host string, port string) string {
	if host == "" {
		host = "0.0.0.0"
	}
	return net.JoinHostPort(host, port)
}

// ServeMJPEG takes screenshots with shoot, converts them to JPEG and serves
// them to every client of ln as a multipart MJPEG stream. It returns when
// shoot fails, closing the listener and every client, so a broken capture
// ends the stream instead of leaving a server that sends nothing. It also
// returns if the listener fails.
func ServeMJPEG(ln net.Listener, shoot func() ([]byte, error)) error {
	s := &mjpegStreamer{
		queue: make(chan []byte, 20),
		done:  make(chan struct{}),
	}
	mux := http.NewServeMux()
	mux.HandleFunc("/", s.handle)
	srv := &http.Server{Handler: mux}

	captureErr := make(chan error, 1)
	go func() { captureErr <- s.capture(shoot) }()
	go s.convert()
	serveErr := make(chan error, 1)
	go func() { serveErr <- srv.Serve(ln) }()

	var err error
	select {
	case err = <-captureErr:
		err = fmt.Errorf("screenshot capture stopped: %w", err)
	case err = <-serveErr:
	}
	close(s.done)
	srv.Close()
	return err
}

type mjpegStreamer struct {
	consumers sync.Map // *http.Request -> chan []byte
	queue     chan []byte
	done      chan struct{}
}

func (s *mjpegStreamer) capture(shoot func() ([]byte, error)) error {
	for {
		start := time.Now()
		pngBytes, err := shoot()
		if err != nil {
			golog.Error("screenshot failed, stopping screenshot loop", "module", logModule, "error", err)
			return err
		}
		golog.Debug("shot done", "module", logModule, "seconds", time.Since(start).Seconds())
		select {
		case s.queue <- pngBytes:
		case <-s.done:
			return nil
		}
	}
}

func (s *mjpegStreamer) convert() {
	opt := jpeg.Options{Quality: 80}
	for {
		var pngBytes []byte
		select {
		case pngBytes = <-s.queue:
		case <-s.done:
			return
		}
		start := time.Now()
		img, err := png.Decode(bytes.NewReader(pngBytes))
		if err != nil {
			golog.Warn("failed decoding png", "module", logModule, "error", err)
			continue
		}
		var b bytes.Buffer
		if err := jpeg.Encode(&b, img, &opt); err != nil {
			golog.Warn("failed encoding jpg", "module", logModule, "error", err)
			continue
		}
		golog.Debug("conversion done", "module", logModule, "seconds", time.Since(start).Seconds())
		frame := b.Bytes()
		s.consumers.Range(func(_, value interface{}) bool {
			// Each client holds at most one pending frame. A client that has
			// not taken the last one skips this one: a slow viewer drops
			// frames instead of blocking the others, and nothing sends on a
			// channel after its client is gone.
			select {
			case value.(chan []byte) <- frame:
			default:
			}
			return true
		})
	}
}

func (s *mjpegStreamer) handle(w http.ResponseWriter, r *http.Request) {
	golog.Info("starting mjpeg stream for new client", "module", logModule)
	c := make(chan []byte, 1)
	s.consumers.Store(r, c)
	defer func() {
		s.consumers.Delete(r)
		golog.Info("client disconnected", "module", logModule)
	}()

	w.Header().Add("Server", "go-ios-screenshotr-mjpeg-stream")
	w.Header().Add("Connection", "Close")
	w.Header().Add("Content-Type", "multipart/x-mixed-replace; boundary=--BoundaryString")
	w.Header().Add("Max-Age", "0")
	w.Header().Add("Expires", "0")
	w.Header().Add("Cache-Control", "no-cache, private")
	w.Header().Add("Pragma", "no-cache")
	w.Header().Add("Access-Control-Allow-Origin", "*")
	w.WriteHeader(200)
	flusher, _ := w.(http.Flusher)

	for {
		var jpg []byte
		select {
		case jpg = <-c:
		case <-r.Context().Done():
			return
		case <-s.done:
			return
		}
		if _, err := io.WriteString(w, fmt.Sprintf(mjpegFrameHeader, len(jpg))); err != nil {
			return
		}
		if _, err := w.Write(jpg); err != nil {
			return
		}
		if _, err := io.WriteString(w, mjpegFrameFooter); err != nil {
			return
		}
		if flusher != nil {
			flusher.Flush()
		}
	}
}

const (
	mjpegFrameFooter = "\r\n\r\n"
	mjpegFrameHeader = "--BoundaryString\r\nContent-type: image/jpg\r\nContent-Length: %d\r\n\r\n"
)
