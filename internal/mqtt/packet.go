// Package mqtt has the small part of MQTT 3.1.1 that a home needs: a client, and a broker for trying things out.
package mqtt

import (
	"bufio"
	"encoding/binary"
	"errors"
	"io"
	"strings"
)

const (
	connect   = 1
	connack   = 2
	publish   = 3
	puback    = 4
	subscribe = 8
	suback    = 9
	pingreq   = 12
	pingresp  = 13
	bye       = 14
)

const limit = 256 << 10 // the largest message that is read

var errBad = errors.New("mqtt: broken message")

func text(s string) []byte {
	return append(binary.BigEndian.AppendUint16(nil, uint16(len(s))), s...)
}

func packet(kind, flags byte, body []byte) []byte {
	out, n := []byte{kind<<4 | flags}, len(body)
	for {
		b := byte(n % 128)
		if n /= 128; n > 0 {
			b |= 128
		}
		out = append(out, b)
		if n == 0 {
			return append(out, body...)
		}
	}
}

func read(r *bufio.Reader) (kind, flags byte, body []byte, err error) {
	h, err := r.ReadByte()
	if err != nil {
		return
	}
	n, shift := 0, 0
	for {
		b, e := r.ReadByte()
		if e != nil {
			return 0, 0, nil, e
		}
		n |= int(b&127) << shift
		if b < 128 {
			break
		}
		if shift += 7; shift > 21 {
			return 0, 0, nil, errBad
		}
	}
	if n > limit {
		return 0, 0, nil, errBad
	}
	body = make([]byte, n)
	_, err = io.ReadFull(r, body)
	return h >> 4, h & 15, body, err
}

// cut takes a text with its length off the front.
func cut(b []byte) (string, []byte, error) {
	if len(b) < 2 {
		return "", nil, errBad
	}
	n := int(binary.BigEndian.Uint16(b))
	if len(b) < 2+n {
		return "", nil, errBad
	}
	return string(b[2 : 2+n]), b[2+n:], nil
}

// message reads the body of a publish packet.
func message(flags byte, b []byte) (topic, payload string, id uint16, err error) {
	topic, b, err = cut(b)
	if err != nil {
		return
	}
	if flags>>1&3 > 0 {
		if len(b) < 2 {
			return "", "", 0, errBad
		}
		id, b = binary.BigEndian.Uint16(b), b[2:]
	}
	return topic, string(b), id, nil
}

// Match reports whether a topic fits a filter with + and #.
func Match(filter, topic string) bool {
	if strings.HasPrefix(topic, "$") && !strings.HasPrefix(filter, "$") { // messages of a broker about itself
		return false
	}
	f, t := strings.Split(filter, "/"), strings.Split(topic, "/")
	for i, p := range f {
		if p == "#" {
			return i == len(f)-1
		}
		if i >= len(t) || p != "+" && p != t[i] {
			return false
		}
	}
	return len(f) == len(t)
}
