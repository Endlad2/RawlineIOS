package rlios

import (
	"context"
	"crypto/subtle"
	"encoding/binary"
	"errors"
	"io"
	"net"
	"strconv"
	"time"
)

// serveSOCKS answers SOCKS5 CONNECT on listener (RFC 1928) with the per-launch user/password
// (RFC 1929) and dials through dial: the bridge for transports that hand back a network stack, not a
// SOCKS port of their own. Returns when ctx ends or the listener closes.
func serveSOCKS(ctx context.Context, listener net.Listener, user, pass string, dial func(context.Context, string, string) (net.Conn, error)) {
	go func() {
		<-ctx.Done()
		_ = listener.Close()
	}()
	for {
		conn, err := listener.Accept()
		if err != nil {
			return
		}
		go func() {
			defer conn.Close()
			_ = conn.SetDeadline(time.Now().Add(30 * time.Second))
			target, err := socksHandshake(conn, user, pass)
			if err != nil {
				return
			}
			dialCtx, cancel := context.WithTimeout(ctx, 20*time.Second)
			remote, err := dial(dialCtx, "tcp", target)
			cancel()
			if err != nil {
				_, _ = conn.Write([]byte{5, 5, 0, 1, 0, 0, 0, 0, 0, 0})
				return
			}
			defer remote.Close()
			if _, err := conn.Write([]byte{5, 0, 0, 1, 0, 0, 0, 0, 0, 0}); err != nil {
				return
			}
			_ = conn.SetDeadline(time.Time{})
			done := make(chan struct{}, 2)
			go func() { _, _ = io.Copy(remote, conn); closeWrite(remote); done <- struct{}{} }()
			go func() { _, _ = io.Copy(conn, remote); closeWrite(conn); done <- struct{}{} }()
			select {
			case <-done:
				<-done
			case <-ctx.Done():
			}
		}()
	}
}

func closeWrite(c net.Conn) {
	if w, ok := c.(interface{ CloseWrite() error }); ok {
		_ = w.CloseWrite()
	} else {
		_ = c.Close()
	}
}

// socksHandshake reads the greeting, the authentication and a CONNECT request; it returns host:port.
func socksHandshake(conn net.Conn, user, pass string) (string, error) {
	head := make([]byte, 2)
	if _, err := io.ReadFull(conn, head); err != nil || head[0] != 5 {
		return "", errors.New("not socks5")
	}
	methods := make([]byte, head[1])
	if _, err := io.ReadFull(conn, methods); err != nil {
		return "", err
	}
	want := byte(0)
	if user != "" || pass != "" {
		want = 2
	}
	found := false
	for _, m := range methods {
		found = found || m == want
	}
	if !found {
		_, _ = conn.Write([]byte{5, 0xff})
		return "", errors.New("no acceptable method")
	}
	if _, err := conn.Write([]byte{5, want}); err != nil {
		return "", err
	}
	if want == 2 {
		var ver [1]byte
		if _, err := io.ReadFull(conn, ver[:]); err != nil || ver[0] != 1 {
			return "", errors.New("bad auth version")
		}
		u, err := readShort(conn)
		if err != nil {
			return "", err
		}
		p, err := readShort(conn)
		if err != nil {
			return "", err
		}
		ok := subtle.ConstantTimeCompare(u, []byte(user)) == 1 && subtle.ConstantTimeCompare(p, []byte(pass)) == 1
		if !ok {
			_, _ = conn.Write([]byte{1, 1})
			return "", errors.New("bad credentials")
		}
		if _, err := conn.Write([]byte{1, 0}); err != nil {
			return "", err
		}
	}
	req := make([]byte, 4)
	if _, err := io.ReadFull(conn, req); err != nil || req[0] != 5 {
		return "", errors.New("bad request")
	}
	if req[1] != 1 {
		_, _ = conn.Write([]byte{5, 7, 0, 1, 0, 0, 0, 0, 0, 0})
		return "", errors.New("only CONNECT")
	}
	var host string
	switch req[3] {
	case 1, 4:
		ip := make([]byte, map[byte]int{1: 4, 4: 16}[req[3]])
		if _, err := io.ReadFull(conn, ip); err != nil {
			return "", err
		}
		host = net.IP(ip).String()
	case 3:
		name, err := readShort(conn)
		if err != nil {
			return "", err
		}
		host = string(name)
	default:
		return "", errors.New("bad address type")
	}
	var port [2]byte
	if _, err := io.ReadFull(conn, port[:]); err != nil {
		return "", err
	}
	return net.JoinHostPort(host, strconv.Itoa(int(binary.BigEndian.Uint16(port[:])))), nil
}

func readShort(r io.Reader) ([]byte, error) {
	var n [1]byte
	if _, err := io.ReadFull(r, n[:]); err != nil {
		return nil, err
	}
	b := make([]byte, n[0])
	_, err := io.ReadFull(r, b)
	return b, err
}
