package desktop

import (
	"bufio"
	"crypto/rand"
	"crypto/sha1"
	"encoding/base64"
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os/exec"
	"strings"
)

type client struct {
	cmd *exec.Cmd
	in  io.WriteCloser
	out *bufio.Reader
}

func startProxy(cmd *exec.Cmd) (*client, error) {
	in, err := cmd.StdinPipe()
	if err != nil {
		return nil, err
	}
	out, err := cmd.StdoutPipe()
	if err != nil {
		in.Close()
		return nil, err
	}
	if err := cmd.Start(); err != nil {
		return nil, err
	}
	return &client{cmd, in, bufio.NewReader(out)}, nil
}

func (c *client) close() {
	c.in.Close()
	c.cmd.Process.Kill()
	c.cmd.Wait()
}

func (c *client) upgrade() error {
	nonce := make([]byte, 16)
	rand.Read(nonce)
	key := base64.StdEncoding.EncodeToString(nonce)
	_, err := fmt.Fprintf(c.in, "GET / HTTP/1.1\r\nHost: localhost\r\nUpgrade: websocket\r\nConnection: Upgrade\r\nSec-WebSocket-Key: %s\r\nSec-WebSocket-Version: 13\r\n\r\n", key)
	if err != nil {
		return err
	}
	r, err := http.ReadResponse(c.out, nil)
	if err != nil {
		return err
	}
	defer r.Body.Close()
	digest := sha1.Sum([]byte(key + "258EAFA5-E914-47DA-95CA-C5AB0DC85B11"))
	if r.StatusCode != 101 || !strings.EqualFold(r.Header.Get("Upgrade"), "websocket") || r.Header.Get("Sec-WebSocket-Accept") != base64.StdEncoding.EncodeToString(digest[:]) {
		return errors.New("failed Codex WebSocket handshake")
	}
	return nil
}

func (c *client) writeFrame(op byte, data []byte) error {
	frame := []byte{128 | op}
	switch n := len(data); {
	case n < 126:
		frame = append(frame, 128|byte(n))
	case n <= 65535:
		frame = binary.BigEndian.AppendUint16(append(frame, 254), uint16(n))
	default:
		frame = binary.BigEndian.AppendUint64(append(frame, 255), uint64(n))
	}
	var mask [4]byte
	rand.Read(mask[:])
	frame = append(frame, mask[:]...)
	for i, v := range data {
		frame = append(frame, v^mask[i%4])
	}
	_, err := c.in.Write(frame)
	return err
}

const maxMessage = 16 << 20

func (c *client) message() ([]byte, error) {
	var data []byte
	for {
		flag, part, err := c.frame(maxMessage - len(data))
		if err != nil {
			return nil, err
		}
		switch {
		case flag&15 <= 1:
			data = append(data, part...)
			if flag&128 != 0 {
				return data, nil
			}
		default:
			if err := c.control(flag&15, part); err != nil {
				return nil, err
			}
		}
	}
}

func (c *client) frame(limit int) (byte, []byte, error) {
	var header [2]byte
	if _, err := io.ReadFull(c.out, header[:]); err != nil {
		return 0, nil, err
	}
	n := uint64(header[1])
	switch n {
	case 126:
		var size uint16
		if err := binary.Read(c.out, binary.BigEndian, &size); err != nil {
			return 0, nil, err
		}
		n = uint64(size)
	case 127:
		if err := binary.Read(c.out, binary.BigEndian, &n); err != nil {
			return 0, nil, err
		}
	}
	if n > uint64(limit) || header[1] >= 128 {
		return 0, nil, errors.New("invalid Codex frame size or masking")
	}
	data := make([]byte, n)
	_, err := io.ReadFull(c.out, data)
	return header[0], data, err
}

func (c *client) control(op byte, part []byte) error {
	switch op {
	case 9:
		return c.writeFrame(10, part)
	case 10:
		return nil
	default:
		return errors.New("closed Codex WebSocket or unsupported frame")
	}
}
