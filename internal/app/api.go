package app

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/imranbru99/josh-ai-alternative-source-code/internal/platform"
	"github.com/imranbru99/josh-ai-alternative-source-code/internal/speak"
)

// keyed finds the person behind the key of a home. The key is worth no more than its owner is today.
func (s *service) keyed(r *http.Request) (*person, Row, error) {
	key, ok := strings.CutPrefix(r.Header.Get("Authorization"), "Bearer hk_")
	if !ok {
		return nil, nil, platform.ErrNotFound
	}
	k, err := s.a.DB.One("SELECT * FROM home_keys WHERE hash=?", platform.Hash("hk_"+key))
	if err != nil {
		return nil, nil, err
	}
	if k == nil {
		return nil, nil, platform.ErrNotFound
	}
	p, err := s.resident(s.a.DB, k.I("user_id"), k.I("home_id"))
	if err != nil {
		return nil, nil, err
	}
	if p.role == "guest" || p.home.S("stage") != "living" {
		return nil, nil, platform.ErrNotFound
	}
	p.key = true
	_, _ = s.a.DB.Run("UPDATE home_keys SET last_used=? WHERE id=?", platform.Now(), k.I("id"))
	return p, k, nil
}

func (s *service) apiRoutes() {
	a := s.a
	home := func(pattern string, writes bool, h func(p *person, r *http.Request, body []byte) (int, any, error)) {
		s.machine(pattern, func(_ http.ResponseWriter, r *http.Request, body []byte) (int, any, error) {
			p, k, err := s.keyed(r)
			if errors.Is(err, platform.ErrNotFound) {
				return 401, Row{"error": "missing or invalid key of a home"}, nil
			}
			if err != nil {
				return 0, nil, err
			}
			if !a.Allow("home:"+k.S("id"), 120, time.Minute) {
				return 429, Row{"error": "rate limit reached: 120 requests per minute"}, nil
			}
			if writes && !k.B("can_switch") {
				return 403, Row{"error": "this key can only read"}, nil
			}
			return h(p, r, body)
		})
	}
	see := func(d Row) Row {
		out := Row{"id": d.I("id"), "name": d.S("name"), "room": d.S("room"), "kind": d.S("kind"), "says": d.S("says"), "waiting": d["waiting"] == true}
		switch d.S("kind") {
		case "heating", "sensor":
			out["degrees"] = float64(d.I("level")) / 10
		case "blind":
			out["level"] = d.I("level")
		default:
			out["on"] = d.B("is_on")
			if d.B("dims") {
				out["level"] = d.I("level")
			}
		}
		return out
	}
	home("GET /api/v1/home/devices", false, func(p *person, _ *http.Request, _ []byte) (int, any, error) {
		ds, err := things(a.DB, p.id())
		out := []Row{}
		for _, d := range ds {
			out = append(out, see(d))
		}
		return 200, Row{"home": p.home.S("name"), "data": out}, err
	})
	home("GET /api/v1/home/scenes", false, func(p *person, _ *http.Request, _ []byte) (int, any, error) {
		ss, err := a.DB.All("SELECT id,name,note FROM scenes WHERE home_id=? ORDER BY id", p.id())
		return 200, Row{"data": ss}, err
	})
	do := func(p *person, source, text string, wants []speak.Want) (int, any, error) {
		var id int64
		err := s.tx(func(db store) (err error) { id, err = s.apply(db, p, source, text, wants, false); return })
		if err != nil {
			return 0, nil, err
		}
		s.sent(p.id())
		return 202, Row{"action": id, "devices": len(wants)}, nil
	}
	home("POST /api/v1/home/devices/{id}", true, func(p *person, r *http.Request, body []byte) (int, any, error) {
		var in struct {
			On             *bool
			Level, Degrees *float64
		}
		if json.Unmarshal(body, &in) != nil || in.On == nil && in.Level == nil && in.Degrees == nil {
			return 0, nil, note("Send a JSON object with on, level or degrees.")
		}
		id, _ := strconv.ParseInt(r.PathValue("id"), 10, 64)
		d, err := a.DB.One("SELECT * FROM devices WHERE id=? AND home_id=?", id, p.id())
		if err != nil {
			return 0, nil, err
		}
		if d == nil {
			return 0, nil, platform.ErrNotFound
		}
		w := state(d)
		if in.Level != nil {
			if d.S("kind") != "blind" && !d.B("dims") {
				return 0, nil, note("This device has no level.")
			}
			if !(*in.Level >= 0 && *in.Level <= 100) {
				return 0, nil, note("The level must be from 0 to 100.")
			}
			w.Level, w.On = int64(*in.Level+.5), *in.Level >= .5
		}
		if in.Degrees != nil {
			if d.S("kind") != "heating" {
				return 0, nil, note("This device has no temperature to set.")
			}
			if w.Level, err = tenths(fmt.Sprint(*in.Degrees)); err != nil {
				return 0, nil, note("The temperature is out of range.")
			}
		}
		if in.On != nil {
			w.On = *in.On
		}
		return do(p, "api", "", []speak.Want{{Device: id, State: w}})
	})
	home("POST /api/v1/home/scenes/{id}", true, func(p *person, r *http.Request, _ []byte) (int, any, error) {
		id, _ := strconv.ParseInt(r.PathValue("id"), 10, 64)
		sc, err := theirScene(a.DB, p.id(), id)
		if err != nil || id == 0 {
			return 404, Row{"error": "not found"}, nil
		}
		wants, err := sceneWants(a.DB, id)
		if err != nil {
			return 0, nil, err
		}
		return do(p, "api", sc.S("name"), wants)
	})
	// a sentence from a program: first only the meaning, and with "do" also the change when it is clear
	home("POST /api/v1/home/say", false, func(p *person, r *http.Request, body []byte) (int, any, error) {
		var in struct {
			Text, Room string
			Do         bool
		}
		if json.Unmarshal(body, &in) != nil || strings.TrimSpace(in.Text) == "" {
			return 0, nil, note("Send a JSON object with text.")
		}
		if in.Do {
			_, k, err := s.keyed(r)
			if err != nil {
				return 0, nil, err
			}
			if !k.B("can_switch") {
				return 403, Row{"error": "this key can only read"}, nil
			}
		}
		here := a.DB.Int("SELECT id FROM rooms WHERE home_id=? AND name=?", p.id(), in.Room)
		h, _, err := s.house(a.DB, p, here)
		if err != nil {
			return 0, nil, err
		}
		x := speak.Read(clean(300, in.Text), h)
		wants := x.Wants
		if x.Scene > 0 {
			if wants, err = sceneWants(a.DB, x.Scene); err != nil {
				return 0, nil, err
			}
		}
		if x.Undo {
			x.Question = "A program cannot take changes back. Please use the page of the home."
		}
		if x.Question != "" || x.Answer != "" {
			return 200, Row{"question": x.Question, "choices": x.Choices, "answer": x.Answer, "changes": []Row{}, "done": false}, nil
		}
		rows, err := s.changesOf(a.DB, p, wants)
		if err != nil {
			return 0, nil, err
		}
		out := []Row{}
		for _, c := range rows {
			out = append(out, Row{"device": c["name"], "room": c["room"], "from": c["from"], "to": c["to"]})
		}
		if in.Do {
			if _, _, err := do(p, "api", in.Text, wants); err != nil {
				return 0, nil, err
			}
		}
		return 200, Row{"changes": out, "notes": x.Notes, "done": in.Do}, nil
	})

	// the company sees its technical records here, never what happens in a home
	a.API("GET /api/v1/homes", "viewer", func(c *ctx) error {
		hs, err := a.DB.All("SELECT id,name,address,zone,stage,link,created_at FROM homes WHERE workspace_id=? ORDER BY id LIMIT 500", c.WSID())
		if err != nil {
			return err
		}
		return c.JSON(200, Row{"data": hs})
	})
	a.API("GET /api/v1/homes/{id}", "viewer", func(c *ctx) error {
		h, err := s.home(c)
		if err != nil {
			return err
		}
		rs, ds, err := s.technical(a.DB, h.I("id"))
		if err != nil {
			return err
		}
		ps, err := s.proofs(a.DB, h.I("id"), ds)
		if err != nil {
			return err
		}
		rooms, devs := []Row{}, []Row{}
		for _, r := range rs {
			rooms = append(rooms, Row{"id": r.I("id"), "floor": r.S("floor"), "name": r.S("name"), "size": size(r)})
		}
		for i, d := range ds {
			o := Row{"open_steps": ps[i]["open"]}
			for _, k := range []string{"id", "name", "kind", "room", "type", "serial", "wiring", "place", "installed", "warranty"} {
				o[k] = d[k]
			}
			devs = append(devs, o)
		}
		return c.JSON(200, Row{"id": h.I("id"), "name": h.S("name"), "address": h.S("address"), "stage": h.S("stage"), "rooms": rooms, "devices": devs})
	})
	a.API("GET /api/v1/homes/{id}/faults", "viewer", func(c *ctx) error {
		h, err := s.home(c)
		if err != nil {
			return err
		}
		fs, err := faultsOf(a.DB, h.I("id"), "")
		if err != nil {
			return err
		}
		out := []Row{}
		for _, f := range fs {
			out = append(out, Row{"id": f.I("id"), "title": f.S("title"), "device": f.S("device"), "status": f.S("status"), "side": f.S("side"), "created_at": f.I("created_at")})
		}
		return c.JSON(200, Row{"data": out})
	})
	a.API("POST /api/v1/homes/{id}/faults", "editor", func(c *ctx) error {
		h, err := s.home(c)
		if err != nil {
			return err
		}
		var in struct {
			Title, Body string
			Device      int64
		}
		if json.NewDecoder(c.R.Body).Decode(&in) != nil {
			return note("Send a JSON object.")
		}
		var id int64
		if err := s.tx(func(db store) error {
			if id, err = addFault(db, h.I("id"), in.Device, c.UID(), "company", clean(120, in.Title), block(2000, in.Body)); err != nil {
				return err
			}
			return s.told(db, c, h, "wrote down a fault: "+clean(120, in.Title))
		}); err != nil {
			return err
		}
		return c.JSON(201, Row{"id": id, "status": "open"})
	})

	// remote help: only before the handover, or while the residents hold the door open
	a.Member("GET /app/homes/{id}/look", "viewer", func(c *ctx) error {
		h, err := s.home(c)
		if err != nil {
			return err
		}
		look, act := worker(c, h)
		if !look {
			return s.sheet(c, h, "look", Row{"Title": h.S("name") + ": the home now", "Closed": true})
		}
		if h.S("stage") == "living" {
			who := c.User.S("name")
			if a.DB.Int("SELECT COUNT(*) FROM home_log WHERE home_id=? AND who=? AND text LIKE 'looked at%' AND at>?", h.I("id"), who, platform.Now()-300) == 0 {
				if err := s.tx(func(db store) error { return s.told(db, c, h, "looked at the home.") }); err != nil {
					return err
				}
			}
		}
		rs, ds, err := s.technical(a.DB, h.I("id"))
		if err != nil {
			return err
		}
		for _, d := range ds {
			d["can"] = act && d.S("kind") != "sensor" && !(h.S("stage") == "living" && speak.Sensitive(d.S("kind")))
			if d.S("kind") == "heating" {
				d["shown"] = strings.TrimSuffix(speak.Amount("heating", d.I("level")), " °C")
			}
			if h.S("stage") == "living" && speak.Sensitive(d.S("kind")) { // also with an open door
				d["says"], d["is_on"], d["level"] = "only shown to the residents", 0, 0
			}
		}
		return s.sheet(c, h, "look", Row{"Title": h.S("name") + ": the home now", "Floors": drawing(rs, ds, true), "Devices": ds, "Closed": false})
	})
	a.Member("POST /app/homes/{id}/look", "editor", func(c *ctx) error {
		h, err := s.home(c)
		if err != nil {
			return err
		}
		if _, act := worker(c, h); !act {
			return note("The door of this home is closed for changes.")
		}
		dev, _ := strconv.ParseInt(c.F("device"), 10, 64)
		d, err := a.DB.One("SELECT * FROM devices WHERE id=? AND home_id=?", dev, h.I("id"))
		if err != nil {
			return err
		}
		if d == nil {
			return platform.ErrNotFound
		}
		w := state(d)
		if v := c.F("on"); v != "" {
			w.On = v == "1"
		}
		if v := c.F("level"); v != "" {
			if d.S("kind") == "heating" {
				if w.Level, err = tenths(v); err != nil {
					return note("Write a temperature, for example 20.5.")
				}
			} else {
				var ok bool
				if w.Level, ok = number(v, 0, 100); !ok {
					return note("Write a number from 0 to 100.")
				}
				w.On = w.Level > 0
			}
		}
		err = s.tx(func(db store) error {
			// read again inside: the door may have been closed a moment ago
			if h, err = db.One("SELECT * FROM homes WHERE id=? AND workspace_id=?", h.I("id"), c.WSID()); err != nil {
				return err
			}
			if _, act := worker(c, h); !act {
				return note("The door of this home is closed for changes.")
			}
			if _, err := s.apply(db, s.staff(c, h), "company", "", []speak.Want{{Device: dev, State: w}}, c.F("sure") == "yes"); err != nil {
				return err
			}
			return s.told(db, c, h, "switched “"+d.S("name")+"” to "+speak.Say(d.S("kind"), d.B("dims"), w)+".")
		})
		var two secondYes
		if errors.As(err, &two) {
			return note("This moves a lock, a garage door or an alarm. Tick the box next to it as well.")
		}
		if err != nil {
			return err
		}
		s.sent(h.I("id"))
		time.Sleep(400 * time.Millisecond) // so that the page usually shows the answer
		return c.Go(fmt.Sprintf("/app/homes/%d/look", h.I("id")), "")
	})
}

// desk is the first page after signing in.
func (s *service) desk(c *ctx) (string, Row, error) {
	db, d := s.a.DB, Row{"Title": "Overview"}
	mine, err := db.All("SELECT h.id,h.name,h.address,h.stage,r.role AS part,r.until_at FROM residents r JOIN homes h ON h.id=r.home_id WHERE r.user_id=? AND (r.until_at=0 OR r.until_at>?) AND r.from_at<=? AND (h.stage='living' OR h.stage='handed' AND r.role='head') ORDER BY r.id", c.UID(), platform.Now(), platform.Now())
	if err != nil {
		return "", nil, err
	}
	hs, err := db.All(`SELECT h.*,(SELECT COUNT(*) FROM devices d WHERE d.home_id=h.id) AS devices,(SELECT COUNT(*) FROM faults f WHERE f.home_id=h.id AND f.status<>'closed') AS faults FROM homes h WHERE h.workspace_id=? ORDER BY h.id DESC LIMIT 200`, c.WSID())
	if err != nil {
		return "", nil, err
	}
	by := map[string]int{}
	work := []Row{}
	for _, h := range hs {
		by[h.S("stage")]++
		h["door"] = h.I("door_until") > platform.Now()
		if h.S("stage") == "commission" {
			h["left"] = s.unproven(db, h.I("id"))
		}
		if h.S("stage") != "living" || h["door"] == true {
			work = append(work, h)
		}
	}
	line := []Row{}
	for _, st := range stages {
		line = append(line, Row{"name": st.S("name"), "n": by[st.S("key")]})
	}
	fs, err := db.All("SELECT f.*,h.name AS home,d.name AS device FROM faults f JOIN homes h ON h.id=f.home_id LEFT JOIN devices d ON d.id=f.device_id WHERE h.workspace_id=? AND f.status<>'closed' ORDER BY f.id DESC LIMIT 6", c.WSID())
	if err != nil {
		return "", nil, err
	}
	vs, err := db.All("SELECT v.*,h.name AS home FROM visits v JOIN homes h ON h.id=v.home_id WHERE h.workspace_id=? AND v.status='planned' ORDER BY v.day LIMIT 6", c.WSID())
	if err != nil {
		return "", nil, err
	}
	low, err := db.All("SELECT * FROM parts WHERE workspace_id=? AND stock<=low ORDER BY name LIMIT 6", c.WSID())
	if err != nil {
		return "", nil, err
	}
	d["Mine"], d["Work"], d["Line"], d["FaultList"], d["Visits"], d["Low"], d["Any"] = mine, work, line, fs, vs, low, len(hs) > 0
	d["Today"] = time.Now().Format("2006-01-02")
	return "dashboard", d, nil
}
