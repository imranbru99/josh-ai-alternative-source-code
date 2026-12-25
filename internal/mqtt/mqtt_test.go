package mqtt

import (
	"bufio"
	"bytes"
	"context"
	"net"
	"strings"
	"testing"
	"time"
)

func TestMatch(t *testing.T) {
	for _, c := range []struct {
		filter, topic string
		want          bool
	}{{"a/b", "a/b", true}, {"a/+", "a/b", true}, {"a/+", "a/b/c", false}, {"a/#", "a/b/c", true}, {"a/#", "a", true}, {"#", "a/b", true}, {"#", "$SYS/x", false}, {"+/b", "$SYS/b", false}, {"a", "a/b", false}, {"a/b", "a", false}} {
		if Match(c.filter, c.topic) != c.want {
			t.Errorf("%s %s", c.filter, c.topic)
		}
	}
}

func TestConversation(t *testing.T) {
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	b := &Broker{User: "home", Pass: "geheim"}
	go func() { _ = b.Serve(l) }()
	defer l.Close()
	ctx, stop := context.WithTimeout(context.Background(), 10*time.Second)
	defer stop()
	at := "mqtt://" + l.Addr().String()
	if _, err := Dial(ctx, at, "x", "home", "wrong", nil); err == nil {
		t.Fatal("a wrong password was accepted")
	}
	type msg struct {
		topic, text string
		old         bool
	}
	got := make(chan msg, 10)
	c, err := Dial(ctx, at, "x", "home", "geheim", func(topic, text string, old bool) { got <- msg{topic, text, old} })
	if err != nil {
		t.Fatal(err)
	}
	defer c.Close()
	b.Publish("lamp/state", "ON", true)
	if err := c.Subscribe("lamp/+"); err != nil {
		t.Fatal(err)
	}
	next := func() msg {
		select {
		case m := <-got:
			return m
		case <-ctx.Done():
			t.Fatal("no message")
			return msg{}
		}
	}
	if m := next(); m != (msg{"lamp/state", "ON", true}) {
		t.Error(m)
	}
	long := strings.Repeat("ä", 20000) // needs three bytes of length
	if err := c.Publish("lamp/set", long); err != nil {
		t.Fatal(err)
	}
	if m := next(); m.text != long || m.old {
		t.Error("the long message is different", len(m.text))
	}
}

func FuzzRead(f *testing.F) {
	f.Add([]byte{0x30, 5, 0, 1, 'a', 'x', 'y'})
	f.Add([]byte{0x32, 0xff, 0xff, 0xff, 0x7f})
	f.Fuzz(func(t *testing.T, b []byte) {
		_, flags, body, err := read(bufio.NewReader(bytes.NewReader(b)))
		if err == nil {
			_, _, _, _ = message(flags, body)
			_, _, _ = cut(body)
		}
	})
}
