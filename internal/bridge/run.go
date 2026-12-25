package bridge

import (
	"bytes"
	"context"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"math/rand/v2"
	"net"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"time"

	"github.com/imranbru99/josh-ai-alternative-source-code/internal/mqtt"
)

// Safe reports whether a server address may be used: https, or http inside the home.
func Safe(server string) error {
	u, err := url.Parse(server)
	if err != nil || u.Host == "" || u.User != nil {
		return errors.New("the server address must look like https://homes.example.com")
	}
	ip := net.ParseIP(u.Hostname())
	if u.Scheme == "https" || u.Scheme == "http" && (u.Hostname() == "localhost" || ip != nil && (ip.IsPrivate() || ip.IsLoopback())) {
		return nil
	}
	return errors.New("the server address must start with https://")
}

func straight(timeout time.Duration) *http.Client {
	return &http.Client{Timeout: timeout, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
}

// Pair trades a code for a key and stores it at path. The words must be the same as on the page of the home.
func Pair(ctx context.Context, server, code, name, path string) (words string, err error) {
	server = strings.TrimRight(server, "/")
	if err := Safe(server); err != nil {
		return "", err
	}
	b, _ := json.Marshal(map[string]string{"code": code, "name": name})
	r, err := http.NewRequestWithContext(ctx, "POST", server+"/api/v1/bridge/pair", bytes.NewReader(b))
	if err != nil {
		return "", err
	}
	r.Header.Set("Content-Type", "application/json")
	res, err := straight(20 * time.Second).Do(r)
	if err != nil {
		return "", err
	}
	defer func() { _ = res.Body.Close() }()
	var out struct {
		ID                   int64
		Secret, Words, Error string
	}
	_ = json.NewDecoder(io.LimitReader(res.Body, 1<<16)).Decode(&out)
	switch {
	case res.StatusCode == 404:
		return "", errors.New("this code is wrong or older than ten minutes")
	case res.StatusCode != 201 || out.ID == 0 || out.Secret == "":
		return "", fmt.Errorf("the server refused the code (%d) %s", res.StatusCode, out.Error)
	}
	f, err := Load(path) // settings for the devices survive a new pairing
	if err != nil {
		f = &File{path: path}
	}
	f.Server, f.ID, f.Secret = server, out.ID, out.Secret
	return out.Words, f.Save()
}

type known struct {
	Report
	at    time.Time // when it became like this
	heard time.Time // when the device last said anything
	sent  bool
}

type runner struct {
	f      *File
	log    *slog.Logger
	api    *http.Client
	mu     sync.Mutex
	rev    string
	active bool
	devs   map[int64]Device
	have   map[int64]*known
	newest map[int64]int64       // the last order for each device
	turn   map[int64]*sync.Mutex // one order at a time for each device
	broker *mqtt.Client
	subs   map[string]bool
	bell   chan struct{} // something to tell the server
	done   []Result
}

// Run carries commands and states until ctx ends.
func Run(ctx context.Context, f *File, log *slog.Logger) error {
	if err := Safe(f.Server); err != nil {
		return err
	}
	r := &runner{f: f, log: log, api: straight(45 * time.Second), devs: map[int64]Device{}, have: map[int64]*known{}, newest: map[int64]int64{}, turn: map[int64]*sync.Mutex{}, subs: map[string]bool{}, bell: make(chan struct{}, 1)}
	if f.MQTT != "" {
		go r.keepBroker(ctx)
	}
	go r.poll(ctx)
	go r.tell(ctx)
	pause := time.Second
	for ctx.Err() == nil {
		a, err := r.call(ctx, Sync{Rev: r.rev, Wait: 20})
		if err == nil && a.Status == "active" {
			pause = time.Second
			r.take(ctx, a)
			continue
		}
		if ctx.Err() != nil {
			break
		}
		if errors.Is(err, errOrder) {
			continue
		}
		r.mu.Lock()
		r.active = r.active && err != nil
		r.mu.Unlock()
		if err != nil {
			log.Warn("no answer from the server", "err", err, "again_in", pause.String())
		} else {
			log.Info("waiting until somebody compares the words on the page of the home and confirms this bridge")
			pause = 2 * time.Second
		}
		r.rest(ctx, pause)
		pause = min(pause*2, 30*time.Second)
	}
	return nil
}

func (r *runner) rest(ctx context.Context, d time.Duration) {
	select {
	case <-ctx.Done():
	case <-time.After(d + time.Duration(rand.IntN(300))*time.Millisecond):
	}
}

func (r *runner) ring() {
	select {
	case r.bell <- struct{}{}:
	default:
	}
}

// take works through an answer: a new list of devices, or new orders.
func (r *runner) take(ctx context.Context, a Answer) {
	r.mu.Lock()
	if !r.active { // tell everything once this bridge is confirmed
		r.active = true
		for _, k := range r.have {
			k.sent = false
		}
		r.ring()
	}
	if a.Devices != nil {
		r.rev = a.Rev
		r.devs = map[int64]Device{}
		for _, d := range a.Devices {
			r.devs[d.ID] = d
		}
		for id := range r.have {
			if _, ok := r.devs[id]; !ok {
				delete(r.have, id)
			}
		}
		r.log.Info("devices of this home", "count", len(r.devs))
	}
	for _, c := range a.Commands {
		r.newest[c.Device] = c.ID
		if r.turn[c.Device] == nil {
			r.turn[c.Device] = &sync.Mutex{}
		}
		go r.carry(ctx, c, time.Now(), r.turn[c.Device])
	}
	r.mu.Unlock()
	if a.Devices != nil {
		r.subscribe()
	}
}

// tell sends states and results as soon as there are any. It has its own requests, so that an order
// on its way to the home is never lost because something was told at the same moment.
func (r *runner) tell(ctx context.Context) {
	for {
		select {
		case <-ctx.Done():
			return
		case <-r.bell:
		}
		r.mu.Lock()
		in, told := Sync{Push: true, Results: r.done[:min(len(r.done), 500)]}, map[int64]int64{}
		var err error
		for id, k := range r.have {
			if k.sent || !r.active || err != nil || len(in.States) >= 500 {
				continue
			}
			if k.N, err = r.f.Count(); err == nil {
				k.Device, k.Age = id, int64(time.Since(k.at).Seconds())
				in.States = append(in.States, k.Report)
				told[id] = k.N
			}
		}
		r.mu.Unlock()
		if len(in.States)+len(in.Results) == 0 {
			continue
		}
		var a Answer
		if err == nil {
			a, err = r.call(ctx, in)
		}
		if err != nil || a.Status != "active" {
			if !errors.Is(err, errOrder) {
				r.rest(ctx, 2*time.Second)
			}
			r.ring() // nothing is forgotten; the server ignores what is too old by then
			continue
		}
		r.mu.Lock()
		r.done = r.done[len(in.Results):]
		more := len(r.done) > 0
		for id, k := range r.have {
			k.sent = k.sent || told[id] > 0 && told[id] == k.N
			more = more || !k.sent
		}
		r.mu.Unlock()
		if more {
			r.ring()
		}
	}
}

// errOrder means that a request overtook another one. It is asked again with a new number.
var errOrder = errors.New("the requests crossed")

func (r *runner) call(ctx context.Context, in Sync) (Answer, error) {
	const path = "/api/v1/bridge/sync"
	b, err := json.Marshal(in)
	if err != nil {
		return Answer{}, err
	}
	n, err := r.f.Count()
	if err != nil {
		return Answer{}, err
	}
	q, err := http.NewRequestWithContext(ctx, "POST", r.f.Server+path, bytes.NewReader(b))
	if err != nil {
		return Answer{}, err
	}
	q.Header.Set("Content-Type", "application/json")
	q.Header.Set("X-Bridge", strconv.FormatInt(r.f.ID, 10))
	q.Header.Set("X-Count", strconv.FormatInt(n, 10))
	q.Header.Set("X-Version", Version)
	q.Header.Set("X-Sign", hex.EncodeToString(Sign(r.f.Secret, "POST", path, n, b)))
	res, err := r.api.Do(q)
	if err != nil {
		return Answer{}, err
	}
	defer func() { _ = res.Body.Close() }()
	if res.StatusCode == 409 {
		return Answer{}, errOrder
	}
	if res.StatusCode == 401 {
		return Answer{}, errors.New("the server does not know this bridge any more: pair it again")
	}
	if res.StatusCode != 200 {
		return Answer{}, fmt.Errorf("the server answered %d", res.StatusCode)
	}
	a := Answer{}
	return a, json.NewDecoder(io.LimitReader(res.Body, 4<<20)).Decode(&a)
}

// carry brings one order to its device. An order that is too old by now is dropped.
func (r *runner) carry(ctx context.Context, c Command, got time.Time, turn *sync.Mutex) {
	turn.Lock()
	defer turn.Unlock()
	r.mu.Lock()
	d, ok := r.devs[c.Device]
	old := r.newest[c.Device] != c.ID
	r.mu.Unlock()
	life := time.Duration(min(c.Life, 60)) * time.Second
	x, stop := context.WithDeadline(ctx, got.Add(life))
	defer stop()
	err := errors.New("This device is not known to the bridge.")
	if old {
		err = errNewer
	} else if ok && time.Since(got) < life {
		err = r.order(x, d, c)
	} else if ok {
		err = errors.New("The order came too late and was dropped.")
	}
	res := Result{Command: c.ID, OK: err == nil}
	if err != nil {
		res.Note = err.Error()
		r.log.Warn("order failed", "device", d.Name, "err", err)
	} else {
		r.log.Info("order done", "device", d.Name, "on", c.On, "level", c.Level)
	}
	r.mu.Lock()
	r.done = append(r.done, res)
	r.mu.Unlock()
	r.ring()
}

func (r *runner) order(ctx context.Context, d Device, c Command) error {
	word := d.Conn.On
	if !c.On {
		word = d.Conn.Off
	}
	level := d.Conn.SetLevel != "" && (c.On || d.Kind == "blind" || d.Kind == "heating")
	power := d.Conn.Set != "" && d.Kind != "blind" && d.Kind != "heating"
	started := time.Now()
	send := func(to, value string) error {
		if d.Conn.Via == "http" {
			_, err := r.fetch(ctx, d.Conn, d.Conn.Method, to, value)
			return err
		}
		r.mu.Lock()
		b := r.broker
		r.mu.Unlock()
		if b == nil {
			return errors.New("The bridge has no connection to the MQTT broker.")
		}
		if b.Publish(to, value) != nil {
			return errors.New("The MQTT broker did not take the order.")
		}
		return nil
	}
	if level {
		if err := send(d.Conn.SetLevel, d.Conn.out(d.Kind, c.Level)); err != nil {
			return err
		}
	}
	if power {
		if err := send(d.Conn.Set, word); err != nil {
			return err
		}
	}
	if d.Conn.State == "" { // the device cannot answer: what was sent is the best that is known
		r.learn(d, Reading{On: c.On, HasOn: true, Level: c.Level, HasLevel: true, Known: true})
		return nil
	}
	want := func(k *known) bool {
		if k == nil || k.Gone || k.heard.Before(started) { // what the device said before the order proves nothing
			return false
		}
		switch d.Kind {
		case "blind", "heating":
			return abs(k.Level-c.Level) <= 1
		}
		return k.On == c.On && (!level || d.Conn.LevelKey == "" || abs(k.Level-c.Level) <= 1)
	}
	for {
		if d.Conn.Via == "http" {
			if body, err := r.fetch(ctx, d.Conn, "GET", d.Conn.State, ""); err == nil {
				r.learn(d, d.Conn.Read(d.Kind, body))
			}
		}
		r.mu.Lock()
		k := r.have[d.ID]
		ok, old := want(k), r.newest[d.ID] != c.ID
		r.mu.Unlock()
		if ok {
			return nil
		}
		if old {
			return errNewer
		}
		select {
		case <-ctx.Done():
			return errors.New("The device did not confirm the order.")
		case <-time.After(150 * time.Millisecond):
		}
	}
}

var errNewer = errors.New("A newer order replaced this one.")

func abs(n int64) int64 { return max(n, -n) }

// learn remembers what a device says about itself.
func (r *runner) learn(d Device, x Reading) {
	if !x.Known {
		return
	}
	r.mu.Lock()
	k := r.have[d.ID]
	fresh := k == nil
	if fresh {
		k = &known{at: time.Now()}
		k.On = d.Kind == "heating" || d.Kind == "sensor"
		r.have[d.ID] = k
	}
	k.heard = time.Now()
	on, level := k.On, k.Level
	if x.HasOn {
		on = x.On
	}
	if x.HasLevel {
		level = x.Level
		if !x.HasOn && d.Kind == "light" {
			on = level > 0
		}
	}
	fresh = fresh || on != k.On || level != k.Level || k.Gone
	if fresh {
		k.On, k.Level, k.Gone, k.at, k.sent, k.N = on, level, false, time.Now(), false, 0
	}
	r.mu.Unlock()
	if fresh {
		r.ring()
	}
}

func (r *runner) lost(d Device) {
	r.mu.Lock()
	k := r.have[d.ID]
	if k == nil {
		k = &known{at: time.Now()}
		r.have[d.ID] = k
	}
	fresh := !k.Gone
	if fresh {
		k.Gone, k.sent, k.N = true, false, 0
	}
	r.mu.Unlock()
	if fresh {
		r.ring()
	}
}

// poll asks HTTP devices for their state, because somebody may have used the switch on the wall.
func (r *runner) poll(ctx context.Context) {
	fails := map[int64]int{}
	for {
		r.mu.Lock()
		ds := []Device{}
		for _, d := range r.devs {
			if d.Conn.Via == "http" && d.Conn.State != "" {
				ds = append(ds, d)
			}
		}
		r.mu.Unlock()
		var wg sync.WaitGroup
		var mu sync.Mutex
		gate := make(chan struct{}, 8)
		for _, d := range ds {
			wg.Go(func() {
				gate <- struct{}{}
				defer func() { <-gate }()
				x, stop := context.WithTimeout(ctx, 5*time.Second)
				defer stop()
				body, err := r.fetch(x, d.Conn, "GET", d.Conn.State, "")
				mu.Lock()
				defer mu.Unlock()
				if err != nil {
					if fails[d.ID]++; fails[d.ID] == 3 {
						r.lost(d)
					}
					return
				}
				fails[d.ID] = 0
				r.learn(d, d.Conn.Read(d.Kind, body))
			})
		}
		wg.Wait()
		select {
		case <-ctx.Done():
			return
		case <-time.After(2 * time.Second):
		}
	}
}

// fetch talks to a device. The address is checked at the moment of connecting, redirects are not followed.
func (r *runner) fetch(ctx context.Context, c Conn, method, address, value string) (string, error) {
	esc := url.QueryEscape(value)
	full := strings.NewReplacer("{value}", esc, "{level}", esc).Replace(address)
	u, err := url.Parse(full)
	if err != nil {
		return "", errors.New("The address of the device is broken.")
	}
	var body io.Reader
	if method != "GET" && value != "" && full == address {
		body = strings.NewReader(value)
	}
	q, err := http.NewRequestWithContext(ctx, method, full, body)
	if err != nil {
		return "", errors.New("The address of the device is broken.")
	}
	if c.Secret != "" {
		s, ok := r.f.Secrets[c.Secret]
		if !ok || s.Host != u.Host { // a password only ever goes to the device it was written down for
			return "", errors.New("The password for this device is not in the file of the bridge, or belongs to another address.")
		}
		q.Header.Set("Authorization", s.Value)
	}
	cl := straight(8 * time.Second)
	cl.Transport = &http.Transport{Proxy: nil, DisableKeepAlives: true, DialContext: (&net.Dialer{Timeout: 4 * time.Second, Control: func(_, addr string, _ syscall.RawConn) error {
		h, _, err := net.SplitHostPort(addr)
		if ip := net.ParseIP(h); err != nil || ip == nil || !Inside(ip) && !(r.f.AllowLocal && ip.IsLoopback()) {
			return errors.New("not an address in the home")
		}
		return nil
	}}).DialContext}
	res, err := cl.Do(q)
	if err != nil {
		return "", errors.New("The device cannot be reached.")
	}
	defer func() { _ = res.Body.Close() }()
	b, err := io.ReadAll(io.LimitReader(res.Body, 64<<10))
	if err != nil || res.StatusCode < 200 || res.StatusCode > 299 {
		return "", fmt.Errorf("The device answered with %d.", res.StatusCode)
	}
	return string(b), nil
}

func (r *runner) subscribe() {
	r.mu.Lock()
	b, want := r.broker, []string{}
	for _, d := range r.devs {
		if d.Conn.Via == "mqtt" && d.Conn.State != "" && !r.subs[d.Conn.State] {
			r.subs[d.Conn.State] = true
			want = append(want, d.Conn.State)
		}
	}
	if b == nil {
		r.subs = map[string]bool{}
	}
	r.mu.Unlock()
	if b != nil {
		_ = b.Subscribe(want...)
	}
}

func (r *runner) keepBroker(ctx context.Context) {
	for ctx.Err() == nil {
		b, err := mqtt.Dial(ctx, r.f.MQTT, fmt.Sprintf("home-bridge-%d", r.f.ID), r.f.MQTTUser, r.f.MQTTPass, func(topic, payload string, _ bool) {
			r.mu.Lock()
			ds := []Device{}
			for _, d := range r.devs {
				if d.Conn.Via == "mqtt" && d.Conn.State == topic {
					ds = append(ds, d)
				}
			}
			r.mu.Unlock()
			for _, d := range ds {
				r.learn(d, d.Conn.Read(d.Kind, payload))
			}
		})
		if err == nil {
			r.log.Info("connected to the MQTT broker")
			r.mu.Lock()
			r.broker, r.subs = b, map[string]bool{}
			r.mu.Unlock()
			r.subscribe()
			select {
			case <-ctx.Done():
				b.Close()
				return
			case <-b.End:
			}
			r.mu.Lock()
			r.broker, r.subs = nil, map[string]bool{}
			r.mu.Unlock()
			r.log.Warn("the MQTT broker is gone")
		} else {
			r.log.Warn("no MQTT broker", "err", err)
		}
		select {
		case <-ctx.Done():
		case <-time.After(3 * time.Second):
		}
	}
}
