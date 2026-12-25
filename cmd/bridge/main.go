// Command bridge runs in a home. It connects outwards to the server and speaks MQTT and HTTP with the devices.
package main

import (
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"log/slog"
	"net"
	"net/http"
	"os"
	"os/signal"
	"strconv"
	"sync"
	"syscall"
	"time"

	"github.com/imranbru99/josh-ai-alternative-source-code/internal/bridge"
	"github.com/imranbru99/josh-ai-alternative-source-code/internal/mqtt"
)

const usage = `bridge connects the devices of a home to the server.

  bridge pair -server https://homes.example.com -code ABCD-EFGH
  bridge run
  bridge practice

Every command explains its options with -h.
`

func main() {
	if len(os.Args) < 2 {
		fmt.Fprint(os.Stderr, usage)
		os.Exit(2)
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	log := slog.New(slog.NewTextHandler(os.Stderr, nil))
	var err error
	switch os.Args[1] {
	case "pair":
		err = pair(ctx, os.Args[2:])
	case "run":
		err = run(ctx, os.Args[2:], log)
	case "practice":
		err = practice(ctx, os.Args[2:], log)
	default:
		fmt.Fprint(os.Stderr, usage)
		os.Exit(2)
	}
	if err != nil && !errors.Is(err, context.Canceled) {
		fmt.Fprintln(os.Stderr, "bridge:", err)
		os.Exit(1)
	}
}

func pair(ctx context.Context, args []string) error {
	f := flag.NewFlagSet("pair", flag.ExitOnError)
	server, code := f.String("server", "", "address of the server"), f.String("code", "", "code from the bridge page of the home")
	name, file := f.String("name", "Bridge", "a name to recognise this computer"), f.String("file", "bridge.json", "where the key is kept")
	broker := f.String("mqtt", "", "MQTT broker, for example mqtt://192.168.1.10:1883")
	_ = f.Parse(args)
	words, err := bridge.Pair(ctx, *server, *code, *name, *file)
	if err != nil {
		return err
	}
	if *broker != "" {
		x, err := bridge.Load(*file)
		if err != nil {
			return err
		}
		x.MQTT = *broker
		if err := x.Save(); err != nil {
			return err
		}
	}
	fmt.Printf("Paired. The words are: %s\nCompare them with the page of the home and confirm there. Then start: bridge run -file %s\n", words, *file)
	return nil
}

func run(ctx context.Context, args []string, log *slog.Logger) error {
	f := flag.NewFlagSet("run", flag.ExitOnError)
	file := f.String("file", "bridge.json", "the file made by pair")
	_ = f.Parse(args)
	x, err := bridge.Load(*file)
	if err != nil {
		return err
	}
	return bridge.Run(ctx, x, log)
}

// practice plays a small home: a broker, two MQTT lights, a thermostat and an HTTP relay.
func practice(ctx context.Context, args []string, log *slog.Logger) error {
	f := flag.NewFlagSet("practice", flag.ExitOnError)
	brokerAt, httpAt := f.String("mqtt", "127.0.0.1:1883", "address of the practice broker"), f.String("http", "127.0.0.1:8090", "address of the practice relay")
	_ = f.Parse(args)
	l, err := net.Listen("tcp", *brokerAt)
	if err != nil {
		return err
	}
	defer func() { _ = l.Close() }()
	b := &mqtt.Broker{}
	go func() { _ = b.Serve(l) }()
	var mu sync.Mutex
	type lamp struct {
		State      string `json:"state"`
		Brightness int    `json:"brightness"`
	}
	lamps, warm, relay, orders := map[string]*lamp{"lamp1": {"OFF", 128}, "lamp2": {"ON", 255}}, "20.5", false, 0
	say := func(n string) { x, _ := json.Marshal(lamps[n]); b.Publish("practice/"+n, string(x), true) }
	mu.Lock()
	say("lamp1")
	say("lamp2")
	b.Publish("practice/thermostat", warm, true)
	mu.Unlock()
	host, port, err := net.SplitHostPort(l.Addr().String())
	if err != nil {
		return err
	}
	c, err := mqtt.Dial(ctx, "mqtt://"+net.JoinHostPort(host, port), "practice-devices", "", "", func(topic, payload string, _ bool) {
		mu.Lock()
		defer mu.Unlock()
		for n, x := range lamps {
			switch topic {
			case "practice/" + n + "/set":
				if orders++; payload == "ON" || payload == "OFF" {
					x.State = payload
					say(n)
				}
			case "practice/" + n + "/brightness":
				if v, err := strconv.Atoi(payload); err == nil && v >= 0 && v <= 255 {
					x.Brightness, x.State = v, map[bool]string{true: "ON", false: "OFF"}[v > 0]
					say(n)
				}
			}
		}
		if topic == "practice/thermostat/set" {
			orders++
			warm = payload
			b.Publish("practice/thermostat", warm, true)
		}
	})
	if err != nil {
		return err
	}
	defer c.Close()
	if err := c.Subscribe("practice/+/set", "practice/+/brightness"); err != nil {
		return err
	}
	mux := http.NewServeMux()
	mux.HandleFunc("GET /relay", func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		defer mu.Unlock()
		if v := r.URL.Query().Get("turn"); v == "on" || v == "off" {
			relay = v == "on"
			orders++
		}
		_ = json.NewEncoder(w).Encode(map[string]any{"ison": relay})
	})
	mux.HandleFunc("GET /all", func(w http.ResponseWriter, _ *http.Request) {
		mu.Lock()
		defer mu.Unlock()
		_ = json.NewEncoder(w).Encode(map[string]any{"lamps": lamps, "thermostat": warm, "relay": relay, "orders": orders})
	})
	mux.HandleFunc("POST /wall/{lamp}", func(w http.ResponseWriter, r *http.Request) { // somebody presses the switch on the wall
		mu.Lock()
		defer mu.Unlock()
		x := lamps[r.PathValue("lamp")]
		if x == nil {
			http.NotFound(w, r)
			return
		}
		x.State = map[string]string{"ON": "OFF", "OFF": "ON"}[x.State]
		say(r.PathValue("lamp"))
	})
	mux.HandleFunc("POST /drop", func(http.ResponseWriter, *http.Request) { b.Drop("home-bridge") })
	srv := &http.Server{Addr: *httpAt, Handler: mux, ReadHeaderTimeout: 5 * time.Second}
	go func() { <-ctx.Done(); _ = srv.Close() }()
	log.Info("practice home", "mqtt", *brokerAt, "relay", "http://"+*httpAt+"/relay", "everything", "http://"+*httpAt+"/all")
	if err := srv.ListenAndServe(); !errors.Is(err, http.ErrServerClosed) {
		return err
	}
	return nil
}
