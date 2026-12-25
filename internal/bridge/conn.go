// Package bridge is the small program that runs in a home. It connects outwards to the
// server and speaks MQTT and plain HTTP with the devices.
package bridge

import (
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"net"
	"net/url"
	"strconv"
	"strings"
)

// Conn says how the bridge reaches one device.
type Conn struct {
	Via      string `json:"via"`                 // mqtt or http
	Set      string `json:"set,omitempty"`       // topic or address for on and off
	SetLevel string `json:"set_level,omitempty"` // topic or address for the level
	State    string `json:"state,omitempty"`     // topic or address that tells the state
	On       string `json:"on,omitempty"`        // what to send, and what to expect, for on
	Off      string `json:"off,omitempty"`
	Key      string `json:"key,omitempty"`       // field in a JSON state that says on or off
	LevelKey string `json:"level_key,omitempty"` // field in a JSON state with the level
	Scale    int64  `json:"scale,omitempty"`     // the number that means 100 percent; for heating the number per degree
	Method   string `json:"method,omitempty"`    // GET, PUT or POST for http
	Secret   string `json:"secret,omitempty"`    // name of a password that is kept in the file of the bridge
}

// Parse reads a stored connection. A broken one is empty.
func Parse(s string) Conn {
	c := Conn{}
	_ = json.Unmarshal([]byte(s), &c)
	return c
}

// Check validates a connection and returns it in a tidy form.
func Check(s, kind string) (string, error) {
	c := Conn{}
	dec := json.NewDecoder(strings.NewReader(s))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&c); err != nil {
		return "", errors.New("The connection must be a JSON object with the fields from the documentation.")
	}
	if c.On == "" {
		c.On = "ON"
	}
	if c.Off == "" {
		c.Off = "OFF"
	}
	if c.Scale == 0 {
		c.Scale = 100
		if kind == "heating" || kind == "sensor" {
			c.Scale = 1
		}
	}
	if c.Scale < 1 || c.Scale > 100000 {
		return "", errors.New("The scale must be from 1 to 100000.")
	}
	for _, v := range []string{c.Set, c.SetLevel, c.State, c.On, c.Off, c.Key, c.LevelKey, c.Secret} {
		if len(v) > 300 || strings.ContainsFunc(v, func(r rune) bool { return r < 32 || r == 127 }) {
			return "", errors.New("A field of the connection is too long or has control characters.")
		}
	}
	levelOnly := kind == "blind" || kind == "heating"
	if kind == "sensor" {
		c.Set, c.SetLevel = "", ""
		if c.State == "" {
			return "", errors.New("A sensor needs “state”: where its value is found.")
		}
	} else if levelOnly && c.SetLevel == "" {
		return "", errors.New("This device needs “set_level”: where its level is sent.")
	} else if !levelOnly && c.Set == "" {
		return "", errors.New("This device needs “set”: where on and off are sent.")
	}
	switch c.Via {
	case "mqtt":
		c.Method, c.Secret = "", ""
		for _, t := range []string{c.Set, c.SetLevel} {
			if strings.ContainsAny(t, "+#") || strings.HasPrefix(t, "$") {
				return "", errors.New("A topic must name one device, without + or #.")
			}
		}
		if strings.ContainsAny(c.State, "+#") || strings.HasPrefix(c.State, "$") {
			return "", errors.New("A topic must name one device, without + or #.")
		}
	case "http":
		if c.Method == "" {
			c.Method = "GET"
		}
		if c.Method != "GET" && c.Method != "PUT" && c.Method != "POST" {
			return "", errors.New("The method must be GET, PUT or POST.")
		}
		for _, a := range []string{c.Set, c.SetLevel, c.State} {
			if a == "" {
				continue
			}
			u, err := url.Parse(strings.NewReplacer("{value}", "0", "{level}", "0").Replace(a))
			if err != nil || u.Scheme != "http" && u.Scheme != "https" || u.User != nil {
				return "", errors.New("Addresses must start with http:// or https:// and have no password in them.")
			}
			ip := net.ParseIP(u.Hostname())
			if ip == nil || !Inside(ip) {
				return "", errors.New("Devices are reached by their number in the home, such as 192.168.1.20.")
			}
		}
	default:
		return "", errors.New("The field “via” must be mqtt or http.")
	}
	b, err := json.Marshal(c)
	return string(b), err
}

// Inside reports whether an address belongs to a home network.
func Inside(ip net.IP) bool { return ip.IsPrivate() }

// scale turns a level into the number a device expects.
func (c Conn) out(kind string, level int64) string {
	if kind == "heating" {
		return strings.TrimSuffix(fmt.Sprintf("%.1f", float64(level)/10*float64(c.Scale)), ".0")
	}
	return strconv.FormatInt(int64(math.Round(float64(level)*float64(c.Scale)/100)), 10)
}

// in turns the number of a device into a level.
func (c Conn) in(kind, s string) (int64, bool) {
	f, err := strconv.ParseFloat(strings.TrimSpace(s), 64)
	if err != nil || math.IsNaN(f) || math.Abs(f) > 1e9 {
		return 0, false
	}
	if kind == "heating" || kind == "sensor" {
		return int64(math.Round(f * 10 / float64(c.Scale))), true
	}
	return int64(math.Round(f * 100 / float64(c.Scale))), true
}

// Reading is what a message says about a device.
type Reading struct {
	On, HasOn       bool
	Level           int64
	HasLevel, Known bool
}

// Read understands the state message of a device: plain text, or JSON when key or level_key is set.
func (c Conn) Read(kind, body string) Reading {
	r := Reading{}
	body = strings.TrimSpace(body)
	word := func(s string) {
		switch {
		case strings.EqualFold(s, c.On) || c.On == "ON" && (s == "true" || s == "1"):
			r.On, r.HasOn = true, true
		case strings.EqualFold(s, c.Off) || c.Off == "OFF" && (s == "false" || s == "0"):
			r.HasOn = true
		}
	}
	if c.Key == "" && c.LevelKey == "" {
		if n, ok := c.in(kind, body); ok && (kind == "blind" || kind == "heating" || kind == "sensor") {
			r.Level, r.HasLevel = n, true
		} else {
			word(body)
		}
	} else {
		m := map[string]any{}
		dec := json.NewDecoder(strings.NewReader(body))
		dec.UseNumber()
		if dec.Decode(&m) != nil {
			return r
		}
		if v, ok := m[c.Key]; ok && c.Key != "" {
			word(fmt.Sprint(v))
		}
		if v, ok := m[c.LevelKey]; ok && c.LevelKey != "" {
			r.Level, r.HasLevel = c.in(kind, fmt.Sprint(v))
		}
	}
	r.Known = r.HasOn || r.HasLevel
	return r
}
