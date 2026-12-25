package app

import (
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/imranbru99/josh-ai-alternative-source-code/internal/platform"
	"github.com/imranbru99/josh-ai-alternative-source-code/internal/speak"
)

// Step is one line of a commissioning list. Numbers are kept in tenths of the unit.
type Step struct {
	Key, Label, Unit string
	Lo, Hi           int64
	Yes              bool // answered with yes or no
	Auto             bool // measured by the program
}

var answer = Step{Key: "answer", Label: "Answers a command from here", Unit: "ms", Lo: 0, Hi: 30000, Auto: true}

// steps lists what has to be proven for a kind of device. The ranges are house rules to catch mistakes, not a legal standard.
func steps(d Row) []Step {
	switch d.S("kind") {
	case "light":
		out := []Step{answer, {Key: "load", Label: "Measured load", Unit: "W", Lo: 5, Hi: 36000}}
		if d.B("dims") {
			out = append(out, Step{Key: "low", Label: "Lowest brightness without flicker", Unit: "%", Lo: 10, Hi: 300})
		}
		return out
	case "socket":
		return []Step{answer, {Key: "earth", Label: "Resistance of the protective earth", Unit: "Ω", Lo: 0, Hi: 10}}
	case "blind":
		return []Step{answer, {Key: "travel", Label: "Time from open to closed", Unit: "s", Lo: 30, Hi: 1800}, {Key: "stop", Label: "Stops when something is in the way", Yes: true}}
	case "heating":
		return []Step{answer, {Key: "rise", Label: "Room gets warmer within an hour by", Unit: "°C", Lo: 3, Hi: 80}}
	case "lock":
		return []Step{answer, {Key: "inside", Label: "Opens by hand from the inside without power", Yes: true}, {Key: "key", Label: "Opens with the key from the outside", Yes: true}}
	case "garage":
		return []Step{answer, {Key: "force", Label: "Closing force, measured", Unit: "N", Lo: 10, Hi: 4000}, {Key: "stop", Label: "Turns back when something is in the way", Yes: true}}
	case "alarm":
		return []Step{answer, {Key: "siren", Label: "Loudness of the siren at one metre", Unit: "dB", Lo: 800, Hi: 1200}, {Key: "delay", Label: "Time to leave the house", Unit: "s", Lo: 100, Hi: 1200}}
	}
	return []Step{{Key: "compare", Label: "Difference to a second thermometer", Unit: "°C", Lo: 0, Hi: 10}}
}

func (st Step) amount(v int64) string {
	if st.Yes {
		return map[bool]string{true: "yes", false: "no"}[v == 1]
	}
	return strings.TrimSuffix(fmt.Sprintf("%d.%d", v/10, v%10), ".0") + " " + st.Unit
}

// Range is the text for the accepted values.
func (st Step) Range() string {
	if st.Yes {
		return "yes"
	}
	if st.Lo == 0 {
		return "up to " + st.amount(st.Hi)
	}
	return strings.TrimSuffix(st.amount(st.Lo), " "+st.Unit) + " to " + st.amount(st.Hi)
}

// proofs returns the commissioning list of each device with the newest result of every step.
func (s *service) proofs(db reader, home int64, devices []Row) ([]Row, error) {
	ps, err := db.All("SELECT p.*,u.name AS who FROM proofs p LEFT JOIN users u ON u.id=p.user_id WHERE p.id IN(SELECT MAX(id) FROM proofs WHERE home_id=? GROUP BY device_id,step)", home)
	if err != nil {
		return nil, err
	}
	m := map[string]Row{}
	for _, p := range ps {
		m[p.S("device_id")+p.S("step")] = p
	}
	out := []Row{}
	for _, d := range devices {
		lines, open := []Row{}, 0
		for _, st := range steps(d) {
			l := Row{"step": st, "result": "open"}
			if p := m[d.S("id")+st.Key]; p != nil {
				l["result"], l["value"], l["who"], l["at"], l["reason"] = p.S("result"), st.amount(p.I("value")), p.S("who"), p.I("at"), p.S("reason")
			}
			if r := l.S("result"); r != "passed" && r != "excepted" {
				open++
			}
			lines = append(lines, l)
		}
		out = append(out, Row{"device": d, "lines": lines, "open": open, "all": len(lines)})
	}
	return out, nil
}

// unproven counts the devices that still have an open line.
func (s *service) unproven(db reader, home int64) int {
	ds, err := db.All("SELECT * FROM devices WHERE home_id=?", home)
	if err != nil {
		return -1
	}
	ps, err := s.proofs(db, home, ds)
	if err != nil {
		return -1
	}
	n := 0
	for _, p := range ps {
		if p["open"].(int) > 0 {
			n++
		}
	}
	return n
}

func (s *service) staff(c *ctx, h Row) *person {
	return &person{home: h, uid: c.UID(), name: c.User.S("name"), role: "staff"}
}

func (s *service) proofRoutes() {
	a := s.a
	a.Member("GET /app/homes/{id}/proofs", "viewer", func(c *ctx) error {
		h, err := s.home(c)
		if err != nil {
			return err
		}
		_, ds, err := s.technical(a.DB, h.I("id"))
		if err != nil {
			return err
		}
		ps, err := s.proofs(a.DB, h.I("id"), ds)
		if err != nil {
			return err
		}
		left := 0
		for _, p := range ps {
			left += int(bit(p["open"].(int) > 0))
		}
		js, err := a.DB.All("SELECT * FROM joins WHERE home_id=? AND role='head' AND used_at=0 AND expires_at>? ORDER BY id DESC LIMIT 1", h.I("id"), platform.Now())
		if err != nil {
			return err
		}
		return s.sheet(c, h, "proofs", Row{"Title": h.S("name") + ": commissioning", "Proofs": ps, "Left": left, "Devices": ds, "Waiting": len(js) > 0})
	})
	// a number that somebody has measured
	a.Member("POST /app/homes/{id}/devices/{device}/proofs", "editor", func(c *ctx) error {
		h, err := s.home(c)
		if err != nil {
			return err
		}
		if err := s.mayMove(c, h); err != nil {
			return err
		}
		d, err := a.DB.One("SELECT * FROM devices WHERE id=? AND home_id=?", c.ID("device"), h.I("id"))
		if err != nil {
			return err
		}
		if d == nil {
			return platform.ErrNotFound
		}
		var st *Step
		for _, x := range steps(d) {
			if x.Key == c.F("step") {
				st = &x
				break
			}
		}
		if st == nil {
			return platform.ErrNotFound
		}
		back := fmt.Sprintf("/app/homes/%d/devices/%d", h.I("id"), d.I("id"))
		p := Row{"home_id": h.I("id"), "device_id": d.I("id"), "step": st.Key, "user_id": c.UID(), "at": platform.Now()}
		msg := "Written down: passed."
		if c.F("do") == "except" {
			if !c.Can("manager") {
				return platform.ErrForbidden
			}
			why := clean(300, c.F("reason"))
			if len([]rune(why)) < 10 {
				return note("Write down why this step may stay open. The residents read it in their handover book.")
			}
			p["result"], p["reason"], msg = "excepted", why, "The exception is in the list and will be printed in the handover book."
		} else {
			if st.Auto {
				return note("This step is measured by the program. Use the test button.")
			}
			var v int64
			if st.Yes {
				v = bit(c.F("value") == "yes")
			} else if v, err = tenths(c.F("value")); err != nil || v < 0 {
				return note("Write the measured number, for example 12.5.")
			}
			p["value"], p["result"] = v, "passed"
			if st.Yes && v != 1 || !st.Yes && (v < st.Lo || v > st.Hi) {
				p["result"], msg = "failed", "Written down, but the value is outside the expected range ("+st.Range()+")."
			}
		}
		if err := s.tx(func(db store) error {
			if _, err := db.Insert("proofs", p); err != nil {
				return err
			}
			return s.told(db, c, h, "measured “"+d.S("name")+"”: "+strings.ToLower(st.Label)+", "+p.S("result")+".")
		}); err != nil {
			return err
		}
		if p.S("result") == "failed" {
			return c.Fail(back, msg)
		}
		return c.Go(back, msg)
	})
	// the program switches the device and measures how long the answer takes
	a.Member("POST /app/homes/{id}/devices/{device}/test", "editor", func(c *ctx) error {
		h, err := s.home(c)
		if err != nil {
			return err
		}
		if err := s.mayMove(c, h); err != nil {
			return err
		}
		var act int64
		var d Row
		back := fmt.Sprintf("/app/homes/%d/devices/%d", h.I("id"), c.ID("device"))
		err = s.tx(func(db store) error {
			ds, err := things(db, h.I("id"))
			if err != nil {
				return err
			}
			for _, x := range ds {
				if x.I("id") == c.ID("device") {
					d = x
				}
			}
			if d == nil {
				return platform.ErrNotFound
			}
			if d.S("kind") == "sensor" {
				return note("A sensor takes no commands.")
			}
			st := state(d)
			switch d.S("kind") {
			case "blind":
				st.Level = 100 * bit(st.Level < 50)
			case "heating":
				if st.Level++; st.Level > d.I("hi") {
					st.Level = d.I("lo")
				}
			default:
				st.On = !st.On
			}
			act, err = s.apply(db, s.staff(c, h), "test", "", []speak.Want{{Device: d.I("id"), State: st}}, c.F("sure") == "yes")
			if err != nil {
				return err
			}
			return s.told(db, c, h, "tested the device “"+d.S("name")+"”.")
		})
		var two secondYes
		if errors.As(err, &two) {
			return c.Fail(back, "This moves a lock, a garage door or an alarm. Look that nobody is in the way, then tick the box and test again.")
		}
		if err != nil {
			return err
		}
		s.sent(h.I("id"))
		var cmd Row
		for range 70 { // up to seven seconds
			if cmd, err = a.DB.One("SELECT * FROM commands WHERE action_id=?", act); err != nil {
				return err
			}
			if cmd == nil || cmd.S("status") != "queued" && cmd.S("status") != "sent" {
				break
			}
			select {
			case <-c.R.Context().Done():
				return nil
			case <-time.After(100 * time.Millisecond):
			}
		}
		ms := cmd.I("done_ms") - cmd.I("created_ms")
		res := Row{"home_id": h.I("id"), "device_id": d.I("id"), "step": "answer", "user_id": c.UID(), "at": platform.Now(), "value": ms * 10, "result": "passed"}
		switch {
		case cmd.S("status") != "done":
			res["value"], res["result"] = 0, "failed"
		case ms*10 > answer.Hi:
			res["result"] = "failed"
		}
		if _, err := a.DB.Insert("proofs", res); err != nil {
			return err
		}
		if res.S("result") == "failed" {
			why := cmd.S("note")
			if why == "" {
				why = "It took too long, or no answer came."
			}
			return c.Fail(back, "The test failed. "+why)
		}
		return c.Go(back, fmt.Sprintf("“%s” answered after %d ms.", d.S("name"), ms))
	})
	a.Member("POST /app/homes/{id}/commission", "editor", func(c *ctx) error {
		h, err := s.home(c)
		if err != nil {
			return err
		}
		n, err := a.DB.Changed("UPDATE homes SET stage='commission' WHERE id=? AND stage='plan' AND EXISTS(SELECT 1 FROM devices WHERE home_id=homes.id)", h.I("id"))
		if err != nil {
			return err
		}
		if n == 0 {
			return note("Draw the rooms and add the devices first.")
		}
		return c.Go(fmt.Sprintf("/app/homes/%d/proofs", h.I("id")), "The plan is done. Now prove every device.")
	})
	a.Member("POST /app/homes/{id}/handover", "manager", func(c *ctx) error {
		h, err := s.home(c)
		if err != nil {
			return err
		}
		id, back := h.I("id"), fmt.Sprintf("/app/homes/%d/proofs", h.I("id"))
		if c.F("do") == "back" {
			n, err := a.DB.Changed("UPDATE homes SET stage='commission' WHERE id=? AND stage='handed'", id)
			if err != nil {
				return err
			}
			if n == 0 {
				return note("This home is not waiting for a handover.")
			}
			_, _ = a.DB.Run("DELETE FROM joins WHERE home_id=? AND used_at=0", id)
			return c.Go(back, "The handover was taken back.")
		}
		email := strings.ToLower(clean(120, c.F("email")))
		if email != "" && (!strings.Contains(email, "@") || strings.ContainsAny(email, " <>\",")) {
			return note("That email address does not look right.")
		}
		tok := platform.Token(24)
		err = s.tx(func(db store) error {
			h, err := db.One("SELECT * FROM homes WHERE id=?", id)
			if err != nil {
				return err
			}
			switch h.S("stage") {
			case "commission":
				if n := s.unproven(db, id); n != 0 {
					return note(fmt.Sprintf("%d devices still have open lines. Prove them, or write down an exception.", n))
				}
				// nothing from the time of the tests stays behind
				for _, q := range []string{"DELETE FROM action_items WHERE action_id IN(SELECT id FROM actions WHERE home_id=?)", "DELETE FROM actions WHERE home_id=?", "DELETE FROM states WHERE home_id=?", "DELETE FROM commands WHERE home_id=?", "DELETE FROM proposals WHERE home_id=?", "DELETE FROM home_log WHERE home_id=?", "DELETE FROM residents WHERE home_id=?"} {
					if err := db.Run(q, id); err != nil {
						return err
					}
				}
				if err := db.Run("UPDATE homes SET stage='handed',handed_at=? WHERE id=?", platform.Now(), id); err != nil {
					return err
				}
			case "handed": // a new link replaces the old one
			default:
				return note("This home cannot be handed over now.")
			}
			if err := db.Run("DELETE FROM joins WHERE home_id=?", id); err != nil {
				return err
			}
			_, err = db.Insert("joins", Row{"home_id": id, "hash": platform.Hash(tok), "label": email, "role": "head", "expires_at": platform.Now() + 14*86400, "user_id": c.UID()})
			return err
		})
		if err != nil {
			return err
		}
		c.Audit("home.handover", h.S("name"))
		link := a.Cfg.BaseURL + "/app/join/" + tok
		if email != "" {
			a.MailPrivate(email, "Your home is ready", "Hello,\n\n"+c.WS.S("name")+" has finished the work on “"+h.S("name")+"” and hands it over to you.\n\nCreate an account at "+a.Cfg.BaseURL+"/register first, or sign in. Then open this link:\n"+link+"\n\nThe link works once, for 14 days. Do not pass it on: whoever opens it decides about this home.")
		}
		return c.Render("handed", Row{"Title": "Handover", "Home": h, "Link": link, "Email": email})
	})
	a.Member("GET /app/homes/{id}/book", "viewer", func(c *ctx) error {
		h, err := s.home(c)
		if err != nil {
			return err
		}
		d, err := s.book(h)
		if err != nil {
			return err
		}
		d["Back"] = fmt.Sprintf("/app/homes/%d/proofs", h.I("id"))
		return c.Render("book", d)
	})
}

// book collects what the residents of a home should have on paper. It never says what a device does at the moment.
func (s *service) book(h Row) (Row, error) {
	db := s.a.DB
	rs, ds, err := s.technical(db, h.I("id"))
	if err != nil {
		return nil, err
	}
	ps, err := s.proofs(db, h.I("id"), ds)
	if err != nil {
		return nil, err
	}
	care, seen := []Row{}, map[string]bool{}
	for _, d := range ds {
		if t := d.S("type"); d.S("care") != "" && !seen[t] {
			seen[t] = true
			care = append(care, Row{"name": t, "care": d.S("care"), "months": d.I("check_months")})
		}
	}
	scenes, err := db.All("SELECT * FROM scenes WHERE home_id=? ORDER BY name", h.I("id"))
	if err != nil {
		return nil, err
	}
	rooms := []Row{}
	for _, r := range rs {
		in := []Row{}
		for i, d := range ds {
			if d.I("room_id") == r.I("id") {
				in = append(in, ps[i])
			}
		}
		rooms = append(rooms, Row{"room": r, "proofs": in, "size": size(r)})
	}
	none := []Row{}
	for i, d := range ds {
		if d.I("room_id") == 0 {
			none = append(none, ps[i])
		}
	}
	if len(none) > 0 {
		rooms = append(rooms, Row{"room": Row{"name": "For the whole home"}, "proofs": none})
	}
	co, err := db.One("SELECT w.name,c.* FROM workspaces w LEFT JOIN company c ON c.workspace_id=w.id WHERE w.id=?", h.I("workspace_id"))
	if err != nil {
		return nil, err
	}
	return Row{"Title": "Handover book: " + h.S("name"), "Home": h, "Floors": drawing(rs, ds, false), "RoomList": rooms, "Care": care, "Scenes": scenes, "Company": co, "Today": platform.Now(), "Count": len(ds)}, nil
}
