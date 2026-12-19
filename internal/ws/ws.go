// Package ws implements a minimal RFC 6455 WebSocket server with mutex-guarded
// writes, ping/pong handling, and bounded frame sizes for NetherNet signaling.
package ws

import (
	"bufio"
	"crypto/sha1"
	"encoding/base64"
	"encoding/binary"
	"errors"
	"io"
	"net"
	"net/http"
	"strings"
	"sync"
)

const (
	OpText   = 1
	OpBinary = 2
	OpClose  = 8
	OpPing   = 9
	OpPong   = 10

	maxFrameBytes = 1 << 20
	wsGUID        = "258EAFA5-E914-47DA-95CA-C5AB0DC85B11"
)

// Conn is an upgraded RFC 6455 WebSocket connection.
type Conn struct {
	Protocol string

	rw  net.Conn
	br  *bufio.Reader
	mu  sync.Mutex
	off bool
}

// Accept upgrades an HTTP request to a WebSocket connection.
func Accept(w http.ResponseWriter, r *http.Request, subprotocols ...string) (*Conn, error) {
	if !strings.EqualFold(r.Header.Get("Upgrade"), "websocket") {
		return nil, errors.New("ws: missing Upgrade: websocket")
	}
	key := strings.TrimSpace(r.Header.Get("Sec-WebSocket-Key"))
	if key == "" {
		return nil, errors.New("ws: missing Sec-WebSocket-Key")
	}
	hj, ok := w.(http.Hijacker)
	if !ok {
		return nil, errors.New("ws: hijacking unsupported")
	}
	conn, brw, err := hj.Hijack()
	if err != nil {
		return nil, err
	}
	sum := sha1.Sum([]byte(key + wsGUID))
	accept := base64.StdEncoding.EncodeToString(sum[:])

	proto := ""
	for _, p := range subprotocols {
		if p = strings.TrimSpace(p); p != "" {
			proto = p
			break
		}
	}

	var b strings.Builder
	b.WriteString("HTTP/1.1 101 Switching Protocols\r\n")
	b.WriteString("Upgrade: websocket\r\n")
	b.WriteString("Connection: Upgrade\r\n")
	b.WriteString("Sec-WebSocket-Accept: " + accept + "\r\n")
	if proto != "" {
		b.WriteString("Sec-WebSocket-Protocol: " + proto + "\r\n")
	}
	b.WriteString("\r\n")
	if _, err := conn.Write([]byte(b.String())); err != nil {
		conn.Close()
		return nil, err
	}
	return &Conn{Protocol: proto, rw: conn, br: brw.Reader}, nil
}

// RemoteAddr returns the remote network address.
func (c *Conn) RemoteAddr() net.Addr { return c.rw.RemoteAddr() }

// Close terminates the underlying TCP connection.
func (c *Conn) Close() error {
	c.mu.Lock()
	if c.off {
		c.mu.Unlock()
		return nil
	}
	c.off = true
	c.mu.Unlock()
	return c.rw.Close()
}

// WriteText writes a single unmasked server text frame.
func (c *Conn) WriteText(payload []byte) error {
	return c.writeFrame(OpText, payload)
}

// Ping sends a WebSocket Ping control frame.
func (c *Conn) Ping() error {
	return c.writeFrame(OpPing, nil)
}

func (c *Conn) writeFrame(op byte, payload []byte) error {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.off {
		return net.ErrClosed
	}
	hdr := make([]byte, 0, 10)
	hdr = append(hdr, 0x80|op)
	n := len(payload)
	switch {
	case n < 126:
		hdr = append(hdr, byte(n))
	case n <= 0xffff:
		hdr = append(hdr, 126, byte(n>>8), byte(n))
	default:
		var l [8]byte
		binary.BigEndian.PutUint64(l[:], uint64(n))
		hdr = append(hdr, 127)
		hdr = append(hdr, l[:]...)
	}
	if _, err := c.rw.Write(hdr); err != nil {
		return err
	}
	if n > 0 {
		if _, err := c.rw.Write(payload); err != nil {
			return err
		}
	}
	return nil
}

// Read returns the next application message (handling Ping/Pong/Close internally).
func (c *Conn) Read() (int, []byte, error) {
	var msgOp int
	var full []byte
	for {
		var h [2]byte
		if _, err := io.ReadFull(c.br, h[:]); err != nil {
			return 0, nil, err
		}
		fin := (h[0] & 0x80) != 0
		op := int(h[0] & 0x0f)
		masked := (h[1] & 0x80) != 0
		n := uint64(h[1] & 0x7f)
		switch n {
		case 126:
			var ext [2]byte
			if _, err := io.ReadFull(c.br, ext[:]); err != nil {
				return 0, nil, err
			}
			n = uint64(binary.BigEndian.Uint16(ext[:]))
		case 127:
			var ext [8]byte
			if _, err := io.ReadFull(c.br, ext[:]); err != nil {
				return 0, nil, err
			}
			n = binary.BigEndian.Uint64(ext[:])
		}
		if n > maxFrameBytes || uint64(len(full))+n > maxFrameBytes {
			return 0, nil, errors.New("ws: frame exceeds limit")
		}
		var mask [4]byte
		if masked {
			if _, err := io.ReadFull(c.br, mask[:]); err != nil {
				return 0, nil, err
			}
		}
		buf := make([]byte, n)
		if n > 0 {
			if _, err := io.ReadFull(c.br, buf); err != nil {
				return 0, nil, err
			}
			if masked {
				for i := range buf {
					buf[i] ^= mask[i%4]
				}
			}
		}
		switch op {
		case OpPing:
			_ = c.writeFrame(OpPong, buf)
			continue
		case OpPong:
			continue
		case OpClose:
			_ = c.writeFrame(OpClose, nil)
			return 0, nil, io.EOF
		case OpText, OpBinary:
			msgOp = op
			full = append(full, buf...)
		case 0:
			full = append(full, buf...)
		}
		if fin {
			return msgOp, full, nil
		}
	}
}
