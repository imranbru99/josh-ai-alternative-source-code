package mqtt

import (
	"bufio"
	"encoding/binary"
	"net"
	"strings"
	"sync"
	"time"
)

// Broker is a small broker for tests and for practising. It has no accounts and forgets everything when it stops.
type Broker struct {
	User, Pass string // when set, clients need them
	mu         sync.Mutex
	peers      map[*peer]bool
	kept       map[string]string
}

type peer struct {
	conn net.Conn
	id   string
	mu   sync.Mutex
	subs []string
}

func (p *peer) send(b []byte) {
	p.mu.Lock()
	defer p.mu.Unlock()
	_ = p.conn.SetWriteDeadline(time.Now().Add(5 * time.Second))
	_, _ = p.conn.Write(b)
}

// Serve answers clients until the listener is closed.
func (b *Broker) Serve(l net.Listener) error {
	b.mu.Lock()
	if b.peers == nil {
		b.peers, b.kept = map[*peer]bool{}, map[string]string{}
	}
	b.mu.Unlock()
	for {
		c, err := l.Accept()
		if err != nil {
			return err
		}
		go b.serve(&peer{conn: c})
	}
}

// Drop closes the connections of all clients whose name begins with prefix, as if the network had failed.
func (b *Broker) Drop(prefix string) {
	b.mu.Lock()
	defer b.mu.Unlock()
	for p := range b.peers {
		if strings.HasPrefix(p.id, prefix) {
			_ = p.conn.Close()
		}
	}
}

// Publish sends a message to everybody who asked for it.
func (b *Broker) Publish(topic, payload string, retain bool) {
	b.mu.Lock()
	if b.peers == nil {
		b.peers, b.kept = map[*peer]bool{}, map[string]string{}
	}
	if retain {
		b.kept[topic] = payload
	}
	to := []*peer{}
	for p := range b.peers {
		for _, s := range p.subs {
			if Match(s, topic) {
				to = append(to, p)
				break
			}
		}
	}
	b.mu.Unlock()
	for _, p := range to {
		p.send(packet(publish, 0, append(text(topic), payload...)))
	}
}

func (b *Broker) serve(p *peer) {
	defer func() {
		_ = p.conn.Close()
		b.mu.Lock()
		delete(b.peers, p)
		b.mu.Unlock()
	}()
	r, joined := bufio.NewReader(p.conn), false
	for {
		_ = p.conn.SetReadDeadline(time.Now().Add(90 * time.Second))
		kind, flags, body, err := read(r)
		if err != nil || !joined && kind != connect {
			return
		}
		switch kind {
		case connect:
			if joined || !b.welcome(p, body) {
				return
			}
			joined = true
		case publish:
			topic, payload, id, err := message(flags, body)
			if err != nil {
				return
			}
			if id > 0 {
				p.send(packet(puback, 0, binary.BigEndian.AppendUint16(nil, id)))
			}
			b.Publish(topic, payload, flags&1 == 1)
		case subscribe:
			if len(body) < 2 {
				return
			}
			ack, rest := append([]byte{}, body[:2]...), body[2:]
			old := map[string]string{}
			for len(rest) > 0 {
				t, x, err := cut(rest)
				if err != nil || len(x) < 1 {
					return
				}
				rest, ack = x[1:], append(ack, 0)
				b.mu.Lock()
				p.subs = append(p.subs, t)
				for k, v := range b.kept {
					if Match(t, k) {
						old[k] = v
					}
				}
				b.mu.Unlock()
			}
			p.send(packet(suback, 0, ack))
			for k, v := range old {
				p.send(packet(publish, 1, append(text(k), v...)))
			}
		case pingreq:
			p.send(packet(pingresp, 0, nil))
		case bye:
			return
		}
	}
}

func (b *Broker) welcome(p *peer, body []byte) bool {
	name, rest, err := cut(body)
	if err != nil || name != "MQTT" || len(rest) < 4 || rest[0] != 4 {
		return false
	}
	flags := rest[1]
	p.id, rest, err = cut(rest[4:])
	if err != nil {
		return false
	}
	user, pass := "", ""
	if flags&4 > 0 { // a last will is read and ignored
		for range 2 {
			if _, rest, err = cut(rest); err != nil {
				return false
			}
		}
	}
	if flags&128 > 0 {
		if user, rest, err = cut(rest); err != nil {
			return false
		}
	}
	if flags&64 > 0 {
		if pass, _, err = cut(rest); err != nil {
			return false
		}
	}
	if b.User != "" && (user != b.User || pass != b.Pass) {
		p.send(packet(connack, 0, []byte{0, 5}))
		return false
	}
	b.mu.Lock()
	b.peers[p] = true
	b.mu.Unlock()
	p.send(packet(connack, 0, []byte{0, 0}))
	return true
}
