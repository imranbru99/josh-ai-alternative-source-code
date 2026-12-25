package app

import (
	"bytes"
	"crypto/hmac"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"math/rand/v2"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/imranbru99/josh-ai-alternative-source-code/internal/bridge"
	"github.com/imranbru99/josh-ai-alternative-source-code/internal/platform"
	"github.com/imranbru99/josh-ai-alternative-source-code/internal/speak"
)

const letters = "ABCDEFGHJKLMNPQRSTUVWXYZ23456789" // none that look alike

func pick(n int, from string) string {
	b := []byte{}
	seed := platform.Token(n)
	for i := range n {
		v, _ := strconv.ParseUint(seed[i*2:i*2+2], 16, 8)
		b = append(b, from[int(v)%len(from)])
	}
	return string(b)
}

var wordsA = strings.Fields("amber birch cedar copper coral cotton flint forest ginger granite harbour hazel indigo ivory jasper lemon linen maple marble meadow misty olive orchid pebble pepper river saffron silver velvet walnut willow winter")
var wordsB = strings.Fields("anchor basket beacon bridge button candle carpet castle chimney compass curtain feather garden hammer kettle ladder lantern mirror needle parcel pillow quarry ribbon saddle saucer shutter spindle stable teapot timber whistle window")

func checkWords() string {
	t := platform.Token(2)
	a, _ := strconv.ParseUint(t[:2], 16, 8)
	b, _ := strconv.ParseUint(t[2:4], 16, 8)
	return wordsA[int(a)%len(wordsA)] + " " + wordsB[int(b)%len(wordsB)] + " " + strconv.Itoa(10+rand.IntN(90))
}

// answers to programs are always JSON, and never tell more than needed
func (s *service) machine(pattern string, h func(w http.ResponseWriter, r *http.Request, body []byte) (int, any, error)) {
	s.a.Mux.HandleFunc(pattern, func(w http.ResponseWriter, r *http.Request) {
		body, err := io.ReadAll(http.MaxBytesReader(w, r.Body, 1<<20))
		code, out := 400, any(Row{"error": "the request could not be read"})
		if err == nil {
			code, out, err = h(w, r, body)
			var ue platform.UserError
			switch {
			case err == nil:
			case errors.As(err, &ue):
				code, out = 422, Row{"error": ue.Error()}
			case errors.Is(err, platform.ErrNotFound):
				code, out = 404, Row{"error": "not found"}
			case errors.Is(err, platform.ErrForbidden):
				code, out = 403, Row{"error": "not allowed"}
			default:
				slog.Error("request failed", "path", r.URL.Path, "err", err)
				code, out = 500, Row{"error": "internal error"}
			}
		}
		w.Header().Set("Content-Type", "application/json")
		w.Header().Set("Cache-Control", "no-store")
		w.WriteHeader(code)
		_ = json.NewEncoder(w).Encode(out)
	})
}

func (s *service) ip(r *http.Request) string { return (&ctx{R: r, App: s.a}).IP() }

var (
	errSign  = errors.New("signature")
	errOrder = errors.New("repeated request")
)

// signed checks who sends a request. The counter must grow with every request, so a copy of an old one is refused.
func (s *service) signed(r *http.Request, body []byte) (Row, error) {
	id, _ := strconv.ParseInt(r.Header.Get("X-Bridge"), 10, 64)
	n, _ := strconv.ParseInt(r.Header.Get("X-Count"), 10, 64)
	b, err := s.a.DB.One("SELECT * FROM bridges WHERE id=?", id)
	if err != nil {
		return nil, err
	}
	key := s.a.Open(b.S("secret"))
	got, err := hex.DecodeString(r.Header.Get("X-Sign"))
	if b == nil || key == "" || err != nil || n <= 0 || !hmac.Equal(got, bridge.Sign(key, r.Method, r.URL.Path, n, body)) {
		return nil, errSign
	}
	ok, err := s.a.DB.Changed("UPDATE bridges SET count=?,seen_at=?,version=? WHERE id=? AND count<?", n, platform.Now(), clean(40, r.Header.Get("X-Version")), id, n)
	if err != nil {
		return nil, err
	}
	if ok == 0 {
		return nil, errOrder
	}
	return b, nil
}

func (s *service) bridgeRoutes() {
	a := s.a
	a.Member("GET /app/homes/{id}/bridge", "viewer", func(c *ctx) error { return s.bridgePage(c, "") })
	a.Member("POST /app/homes/{id}/bridge", "editor", func(c *ctx) error {
		h, err := s.home(c)
		if err != nil {
			return err
		}
		if err := s.mayMove(c, h); err != nil {
			return err
		}
		id, back := h.I("id"), fmt.Sprintf("/app/homes/%d/bridge", h.I("id"))
		switch c.F("do") {
		case "code":
			code := pick(8, letters)
			if err := s.tx(func(db store) error {
				if err := db.Run("DELETE FROM pairings WHERE home_id=? AND used_at=0", id); err != nil {
					return err
				}
				if _, err := db.Insert("pairings", Row{"home_id": id, "hash": platform.Hash(code), "expires_at": platform.Now() + 600}); err != nil {
					return err
				}
				return s.told(db, c, h, "made a code to connect a new bridge.")
			}); err != nil {
				return err
			}
			return s.bridgePage(c, code[:4]+"-"+code[4:])
		case "confirm", "refuse":
			b, _ := strconv.ParseInt(c.F("bridge"), 10, 64)
			if h.S("stage") == "living" && c.F("do") == "confirm" {
				return note("People live here, so the head of the home confirms a new bridge under Settings.")
			}
			if err := s.tx(func(db store) error { return s.decide(db, id, b, c.F("do") == "confirm") }); err != nil {
				return err
			}
			s.sent(id)
			return c.Go(back, map[string]string{"confirm": "The bridge is connected. The simulated devices are gone.", "refuse": "The bridge was refused."}[c.F("do")])
		case "sim":
			if h.S("stage") == "living" {
				return note("A home where people live cannot be turned into a simulation.")
			}
			if err := s.tx(func(db store) error {
				if err := db.Run("DELETE FROM bridges WHERE home_id=?", id); err != nil {
					return err
				}
				return db.Run("UPDATE homes SET link='sim' WHERE id=?", id)
			}); err != nil {
				return err
			}
			return c.Go(back, "The bridge was disconnected. The devices are simulated again.")
		}
		return platform.ErrNotFound
	})
	s.lives("POST /app/living/{id}/bridge", heads, func(c *ctx, p *person) error {
		b, _ := strconv.ParseInt(c.F("bridge"), 10, 64)
		if err := s.tx(func(db store) error {
			if err := s.decide(db, p.id(), b, c.F("do") == "confirm"); err != nil {
				return err
			}
			return s.log(db, p.id(), "home", p.name, map[bool]string{true: "confirmed", false: "refused"}[c.F("do") == "confirm"]+" a new bridge.")
		}); err != nil {
			return err
		}
		s.sent(p.id())
		return c.Go(fmt.Sprintf("/app/living/%d/settings", p.id()), "Saved.")
	})

	s.machine("POST /api/v1/bridge/pair", func(_ http.ResponseWriter, r *http.Request, body []byte) (int, any, error) {
		if !a.Allow("pair:"+s.ip(r), 10, 10*time.Minute) {
			return 429, Row{"error": "too many attempts, wait ten minutes"}, nil
		}
		var in struct{ Code, Name string }
		if json.Unmarshal(body, &in) != nil {
			return 400, Row{"error": "send a JSON object"}, nil
		}
		code := strings.ToUpper(strings.NewReplacer("-", "", " ", "").Replace(in.Code))
		secret, words := platform.Token(32), checkWords()
		var id int64
		used := false
		err := s.tx(func(db store) error {
			p, err := db.One("SELECT * FROM pairings WHERE hash=? AND expires_at>?", platform.Hash(code), platform.Now())
			if err != nil {
				return err
			}
			if p == nil {
				return platform.ErrNotFound
			}
			if p.I("used_at") > 0 { // two programs know the code: one of them should not. Neither gets in.
				used = true
				return db.Run("DELETE FROM bridges WHERE id=? AND status='waiting'", p.I("bridge_id"))
			}
			if err := db.Run("DELETE FROM bridges WHERE home_id=? AND status='waiting'", p.I("home_id")); err != nil {
				return err
			}
			name := clean(60, in.Name)
			if name == "" {
				name = "Bridge"
			}
			if id, err = db.Insert("bridges", Row{"home_id": p.I("home_id"), "name": name, "secret": a.Seal(secret), "words": words, "created_at": platform.Now()}); err != nil {
				return err
			}
			return db.Run("UPDATE pairings SET used_at=?,bridge_id=? WHERE id=?", platform.Now(), id, p.I("id"))
		})
		if err != nil {
			return 0, nil, err
		}
		if used {
			return 409, Row{"error": "this code was used before; for safety the first bridge was refused too. Make a new code"}, nil
		}
		return 201, Row{"id": id, "secret": secret, "words": words}, nil
	})
	s.machine("POST /api/v1/bridge/sync", func(_ http.ResponseWriter, r *http.Request, body []byte) (int, any, error) {
		b, err := s.signed(r, body)
		if errors.Is(err, errSign) {
			return 401, Row{"error": "unknown bridge or wrong signature"}, nil
		}
		if errors.Is(err, errOrder) {
			return 409, Row{"error": "a request with this or a higher number was here before"}, nil
		}
		if err != nil {
			return 0, nil, err
		}
		if b.S("status") != "active" {
			return 200, bridge.Answer{Status: "waiting"}, nil
		}
		var in bridge.Sync
		if json.NewDecoder(bytes.NewReader(body)).Decode(&in) != nil || len(in.States) > 1000 || len(in.Results) > 1000 {
			return 400, Row{"error": "send a JSON object"}, nil
		}
		home, news := b.I("home_id"), false
		err = s.tx(func(db store) error {
			acts := map[int64]int64{}
			for _, x := range in.Results {
				cmd, err := s.done(db, home, x.Command, x.OK, x.Note)
				if err != nil {
					return err
				}
				if cmd != nil {
					news = true
					if x.OK {
						acts[cmd.I("device_id")] = cmd.I("action_id")
					}
				}
			}
			for _, x := range in.States {
				age := max(0, min(x.Age, 30*86400))
				ch, err := s.report(db, home, x.Device, speak.State{On: x.On, Level: x.Level}, x.Gone, platform.Now()-age, x.N, acts[x.Device])
				if err != nil {
					return err
				}
				news = news || ch
			}
			return nil
		})
		if err != nil {
			return 0, nil, err
		}
		if news {
			s.changed(home)
		}
		if in.Push {
			return 200, bridge.Answer{Status: "active"}, nil
		}
		ds, err := a.DB.All("SELECT id,name,kind,dims,conn FROM devices WHERE home_id=? AND conn<>'' ORDER BY id", home)
		if err != nil {
			return 0, nil, err
		}
		out := bridge.Answer{Status: "active", Rev: platform.Hash(toJSON(ds))[:16]}
		if in.Rev != out.Rev {
			out.Devices = []bridge.Device{}
			for _, d := range ds {
				out.Devices = append(out.Devices, bridge.Device{ID: d.I("id"), Name: d.S("name"), Kind: d.S("kind"), Conn: bridge.Parse(d.S("conn"))})
			}
			return 200, out, nil
		}
		end := time.After(time.Duration(max(0, min(in.Wait, 25))) * time.Second)
		for {
			bell := s.news(home) // before looking, so that nothing falls in between
			if out.Commands, err = s.fetch(home); err != nil || len(out.Commands) > 0 {
				return 200, out, err
			}
			select {
			case <-bell:
				if x, err := a.DB.One("SELECT status FROM bridges WHERE id=?", b.I("id")); err != nil || x.S("status") != "active" {
					return 200, bridge.Answer{Status: "waiting"}, err
				}
				if n, err := a.DB.All("SELECT id,name,kind,dims,conn FROM devices WHERE home_id=? AND conn<>'' ORDER BY id", home); err != nil || platform.Hash(toJSON(n))[:16] != out.Rev {
					return 200, out, err // the bridge asks again and gets the new list
				}
			case <-end:
				return 200, out, nil
			case <-r.Context().Done():
				return 200, out, nil
			case <-s.bg.Done():
				return 200, out, nil
			}
		}
	})
}

// fetch hands out the waiting commands of a home. Each one leaves the server once: if the answer gets lost,
// the command counts as not confirmed and is never repeated.
func (s *service) fetch(home int64) ([]bridge.Command, error) {
	out := []bridge.Command{}
	err := s.tx(func(db store) error {
		cs, err := db.All("SELECT c.*,d.conn FROM commands c JOIN devices d ON d.id=c.device_id JOIN homes h ON h.id=c.home_id AND h.link='bridge' WHERE c.home_id=? AND c.status='queued' AND c.expires_at>? ORDER BY c.id LIMIT 200", home, platform.Now())
		if err != nil {
			return err
		}
		for _, c := range cs {
			if c.S("conn") == "" {
				if err := db.Run("UPDATE commands SET status='failed',note='This device has no connection yet.' WHERE id=?", c.I("id")); err != nil {
					return err
				}
				continue
			}
			if err := db.Run("UPDATE commands SET status='sent' WHERE id=? AND status='queued'", c.I("id")); err != nil {
				return err
			}
			out = append(out, bridge.Command{ID: c.I("id"), Device: c.I("device_id"), On: c.B("is_on"), Level: c.I("level"), Life: c.I("expires_at") - platform.Now()})
		}
		return nil
	})
	return out, err
}

// decide activates or refuses a bridge that waits for somebody to compare the words.
func (s *service) decide(db store, home, id int64, yes bool) error {
	n := db.Int("SELECT COUNT(*) FROM bridges WHERE id=? AND home_id=? AND status='waiting'", id, home)
	if n == 0 {
		return note("This bridge is not waiting any more. Make a new code.")
	}
	if !yes {
		return db.Run("DELETE FROM bridges WHERE id=?", id)
	}
	for _, q := range []string{"DELETE FROM bridges WHERE home_id=? AND status='active'", "UPDATE commands SET status='replaced' WHERE home_id=? AND status IN('queued','sent')", "UPDATE devices SET seen_n=0,rev=rev+1 WHERE home_id=?", "UPDATE homes SET link='bridge' WHERE id=?", "DELETE FROM pairings WHERE home_id=?"} {
		if err := db.Run(q, home); err != nil {
			return err
		}
	}
	return db.Run("UPDATE bridges SET status='active' WHERE id=?", id)
}

func (s *service) bridgePage(c *ctx, code string) error {
	h, err := s.home(c)
	if err != nil {
		return err
	}
	bs, err := s.a.DB.All("SELECT * FROM bridges WHERE home_id=? ORDER BY id DESC", h.I("id"))
	if err != nil {
		return err
	}
	ds, err := s.a.DB.All("SELECT id,name,kind,conn FROM devices WHERE home_id=? ORDER BY name", h.I("id"))
	if err != nil {
		return err
	}
	n := 0
	for _, d := range ds {
		if x := bridge.Parse(d.S("conn")); x.Via != "" {
			d["via"], n = x.Via, n+1
		}
	}
	return s.sheet(c, h, "bridge", Row{"Title": h.S("name") + ": bridge", "Bridges": bs, "Code": code, "Devices": ds, "Connected": n, "Base": s.a.Cfg.BaseURL})
}
