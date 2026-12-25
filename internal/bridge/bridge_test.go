package bridge

import (
	"bytes"
	"net"
	"os"
	"path/filepath"
	"testing"
)

func TestCount(t *testing.T) {
	p := filepath.Join(t.TempDir(), "bridge.json")
	f := &File{path: p}
	if err := f.Save(); err != nil {
		t.Fatal(err)
	}
	if st, _ := os.Stat(p); st.Mode().Perm() != 0o600 {
		t.Error("others can read the key", st.Mode())
	}
	last := int64(0)
	for range 4 { // four restarts without a clean end
		f, err := Load(p)
		if err != nil {
			t.Fatal(err)
		}
		for range 1500 {
			n, err := f.Count()
			if err != nil || n <= last {
				t.Fatal("number used again", n, last, err)
			}
			last = n
		}
	}
	if err := os.WriteFile(p, []byte("{"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := Load(p); err == nil {
		t.Error("a damaged file was read")
	}
}

func TestSign(t *testing.T) {
	a := Sign("key", "POST", "/x", 1, []byte("body"))
	for _, b := range [][]byte{Sign("other", "POST", "/x", 1, []byte("body")), Sign("key", "PUT", "/x", 1, []byte("body")), Sign("key", "POST", "/y", 1, []byte("body")), Sign("key", "POST", "/x", 2, []byte("body")), Sign("key", "POST", "/x", 1, []byte("Body"))} {
		if bytes.Equal(a, b) {
			t.Error("two requests with the same signature")
		}
	}
}

func TestConnections(t *testing.T) {
	for _, c := range []struct {
		json, kind string
		ok         bool
	}{
		{`{"via":"mqtt","set":"a/set","state":"a"}`, "socket", true},
		{`{"via":"mqtt","set":"a/#","state":"a"}`, "socket", false},
		{`{"via":"http","set":"http://192.168.1.20/relay?turn={value}"}`, "socket", true},
		{`{"via":"http","set":"file:///etc/passwd"}`, "socket", false},
		{`{"via":"http","set":"http://user:pass@192.168.1.20/"}`, "socket", false},
		{`{"via":"serial","set":"a"}`, "socket", false},
		{`{"via":"mqtt"}`, "sensor", false},
		{`[]`, "light", false},
		{`{"via":"mqtt","set":"a","password":"x"}`, "socket", false},
	} {
		if _, err := Check(c.json, c.kind); (err == nil) != c.ok {
			t.Errorf("%s %s: %v", c.kind, c.json, err)
		}
	}
	c := Conn{Via: "mqtt", State: "a", On: "ON", Off: "OFF", Key: "state", LevelKey: "brightness", Scale: 255}
	r := c.Read("light", `{"state":"ON","brightness":128}`)
	if !r.On || !r.HasLevel || r.Level != 50 {
		t.Errorf("%+v", r)
	}
	if r := c.Read("light", `nonsense`); r.Known {
		t.Errorf("nonsense became %+v", r)
	}
}

func TestOnlyInside(t *testing.T) {
	for ip, want := range map[string]bool{"192.168.1.4": true, "10.0.0.1": true, "172.20.1.1": true, "fd00::1": true, "8.8.8.8": false, "169.254.169.254": false, "127.0.0.1": false, "::1": false, "0.0.0.0": false, "::ffff:8.8.8.8": false} {
		if Inside(net.ParseIP(ip)) != want {
			t.Error(ip)
		}
	}
	for s, ok := range map[string]bool{"https://homes.example.com": true, "http://homes.example.com": false, "http://127.0.0.1:8080": true, "ftp://x": false, "https://a:b@x.org": false} {
		if (Safe(s) == nil) != ok {
			t.Error(s)
		}
	}
}

func FuzzCheck(f *testing.F) {
	f.Add(`{"via":"mqtt","set":"a/set","scale":255}`, `{"state":"ON"}`, "light")
	f.Fuzz(func(t *testing.T, conn, body, kind string) {
		if s, err := Check(conn, kind); err == nil {
			c := Parse(s)
			_ = c.Read(kind, body)
			_ = c.out(kind, 40)
		}
	})
}
