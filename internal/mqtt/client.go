package mqtt

import (
	"bufio"
	"context"
	"crypto/tls"
	"encoding/binary"
	"errors"
	"fmt"
	"net"
	"net/url"
	"sync"
	"time"
)

// Client holds one connection to a broker.
type Client struct {
	conn net.Conn
	mu   sync.Mutex
	id   uint16
	End  chan struct{} // closed when the connection is gone
}

// Dial connects to mqtt://host:1883 or mqtts://host:8883. Messages arrive in on, one after the other.
func Dial(ctx context.Context, address, id, user, pass string, on func(topic, payload string, retained bool)) (*Client, error) {
	u, err := url.Parse(address)
	if err != nil || u.Host == "" || u.Scheme != "mqtt" && u.Scheme != "mqtts" {
		return nil, errors.New("the broker address must look like mqtt://192.168.1.10:1883")
	}
	host, d := u.Host, net.Dialer{Timeout: 10 * time.Second}
	if u.Port() == "" {
		host = net.JoinHostPort(u.Hostname(), map[string]string{"mqtt": "1883", "mqtts": "8883"}[u.Scheme])
	}
	var c net.Conn
	if u.Scheme == "mqtts" {
		c, err = (&tls.Dialer{NetDialer: &d, Config: &tls.Config{ServerName: u.Hostname(), MinVersion: tls.VersionTLS12}}).DialContext(ctx, "tcp", host)
	} else {
		c, err = d.DialContext(ctx, "tcp", host)
	}
	if err != nil {
		return nil, err
	}
	flags := byte(2) // a clean session: nothing old is delivered after a break
	body := append(text("MQTT"), 4)
	if user != "" {
		flags |= 128
	}
	if pass != "" {
		flags |= 64
	}
	body = append(append(body, flags, 0, 30), text(id)...)
	if user != "" {
		body = append(body, text(user)...)
	}
	if pass != "" {
		body = append(body, text(pass)...)
	}
	_ = c.SetDeadline(time.Now().Add(10 * time.Second))
	if _, err := c.Write(packet(connect, 0, body)); err != nil {
		_ = c.Close()
		return nil, err
	}
	r := bufio.NewReader(c)
	kind, _, b, err := read(r)
	if err != nil || kind != connack || len(b) != 2 || b[1] != 0 {
		_ = c.Close()
		if err == nil {
			err = errors.New("the broker refused the connection")
			if kind == connack && len(b) == 2 {
				err = fmt.Errorf("the broker refused the connection (reason %d)", b[1])
			}
		}
		return nil, err
	}
	_ = c.SetDeadline(time.Time{})
	cl := &Client{conn: c, End: make(chan struct{})}
	go cl.listen(r, on)
	go cl.beat()
	return cl, nil
}

func (c *Client) listen(r *bufio.Reader, on func(string, string, bool)) {
	defer close(c.End)
	defer func() { _ = c.conn.Close() }()
	for {
		_ = c.conn.SetReadDeadline(time.Now().Add(45 * time.Second)) // an answer to a beat comes every 20 seconds
		kind, flags, b, err := read(r)
		if err != nil {
			return
		}
		if kind != publish {
			continue
		}
		topic, payload, id, err := message(flags, b)
		if err != nil {
			return
		}
		if id > 0 && c.send(packet(puback, 0, binary.BigEndian.AppendUint16(nil, id))) != nil {
			return
		}
		on(topic, payload, flags&1 == 1)
	}
}

func (c *Client) beat() {
	t := time.NewTicker(20 * time.Second)
	defer t.Stop()
	for {
		select {
		case <-c.End:
			return
		case <-t.C:
			if c.send(packet(pingreq, 0, nil)) != nil {
				return
			}
		}
	}
}

func (c *Client) send(b []byte) error {
	c.mu.Lock()
	defer c.mu.Unlock()
	_ = c.conn.SetWriteDeadline(time.Now().Add(10 * time.Second))
	_, err := c.conn.Write(b)
	return err
}

// Subscribe asks for the messages of a topic.
func (c *Client) Subscribe(topics ...string) error {
	if len(topics) == 0 {
		return nil
	}
	c.mu.Lock()
	c.id++
	body := binary.BigEndian.AppendUint16(nil, c.id)
	c.mu.Unlock()
	for _, t := range topics {
		body = append(append(body, text(t)...), 0)
	}
	return c.send(packet(subscribe, 2, body))
}

// Publish sends a message once. It is never kept by the broker, so a device that comes back does not get an old order.
func (c *Client) Publish(topic, payload string) error {
	return c.send(packet(publish, 0, append(text(topic), payload...)))
}

// Close ends the connection.
func (c *Client) Close() { _ = c.send(packet(bye, 0, nil)); _ = c.conn.Close() }
