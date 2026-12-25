package app

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/imranbru99/josh-ai-alternative-source-code/internal/platform"
	"github.com/imranbru99/josh-ai-alternative-source-code/internal/speak"
)

// lives registers a page for the people who live in a home. It does not depend on any workspace:
// a suspended company or account of a company never takes the light switch away from a resident.
func (s *service) lives(pattern string, roles []string, h func(*ctx, *person) error) {
	s.a.Public(pattern, func(c *ctx) error {
		if c.User == nil {
			http.Redirect(c.W, c.R, "/login?next="+url.QueryEscape(c.R.URL.Path), http.StatusSeeOther)
			return nil
		}
		p, err := s.resident(s.a.DB, c.UID(), c.ID("id"))
		if err != nil {
			return err
		}
		if !slices.Contains(roles, p.role) {
			return platform.ErrForbidden
		}
		if p.home.S("stage") == "handed" && !strings.HasSuffix(c.R.URL.Path, "/accept") && !strings.HasSuffix(c.R.URL.Path, "/book") {
			if c.R.Method != "GET" {
				return note("Accept the handover first.")
			}
			http.Redirect(c.W, c.R, fmt.Sprintf("/app/living/%d/accept", p.id()), http.StatusSeeOther)
			return nil
		}
		return h(c, p)
	})
}

var (
	everyone = []string{"head", "resident", "guest"}
	family   = []string{"head", "resident"}
	heads    = []string{"head"}
)

// room renders a page inside the home.
func (s *service) show(c *ctx, p *person, tmpl, tab string, d Row) error {
	d["P"] = Row{"role": p.role, "until": p.until, "name": p.name}
	d["Home"], d["Tab"], d["Now"] = p.home, tab, platform.Now()
	d["Door"] = p.home.I("door_until") > platform.Now()
	d["DoorUntil"], d["Asked"] = day(p.home, p.home.I("door_until")), int64(0)
	if p.role == "head" {
		d["Asked"] = s.a.DB.Int("SELECT COUNT(*) FROM requests WHERE home_id=? AND status='open'", p.id())
	}
	if d["Title"] == nil {
		d["Title"] = p.home.S("name")
	}
	return c.Render(tmpl, d)
}

// now collects what the first page of a home shows.
func (s *service) now(c *ctx, p *person) (Row, error) {
	h, mine, err := s.house(s.a.DB, p, 0)
	if err != nil {
		return nil, err
	}
	rs, err := s.a.DB.All("SELECT * FROM rooms WHERE home_id=? ORDER BY floor,y,x,id", p.id())
	if err != nil {
		return nil, err
	}
	rooms := []Row{}
	own := []Row{}
	for _, r := range append(rs, Row{"id": int64(0), "name": "For the whole home"}) {
		if p.role == "guest" && !slices.Contains(p.rooms, r.I("id")) {
			continue
		}
		if r.I("id") > 0 {
			own = append(own, r)
		}
		in := []Row{}
		for _, d := range mine {
			if d.I("room_id") == r.I("id") {
				if d.S("kind") == "heating" {
					d["shown"] = strings.TrimSuffix(speak.Amount("heating", d.I("level")), " °C")
				}
				in = append(in, d)
			}
		}
		if len(in) > 0 {
			rooms = append(rooms, Row{"room": r, "devices": in})
		}
	}
	scenes, err := s.scenesFor(s.a.DB, p, mine)
	if err != nil {
		return nil, err
	}
	late, err := s.a.DB.All("SELECT c.note,d.name,d.id,d.room_id,d.kind,d.home_id FROM commands c JOIN devices d ON d.id=c.device_id WHERE c.home_id=? AND c.status IN('late','failed') AND c.created_ms>? AND c.id=(SELECT MAX(id) FROM commands x WHERE x.device_id=d.id)", p.id(), time.Now().Add(-10*time.Minute).UnixMilli())
	if err != nil {
		return nil, err
	}
	late = slices.DeleteFunc(late, func(d Row) bool { return !p.uses(d) })
	d := Row{"RoomList": rooms, "Floors": drawing(own, mine, true), "Scenes": scenes, "Late": late, "House": len(h.Devices)}
	if id := last(s.a.DB, p); id > 0 {
		if d["Last"], err = s.a.DB.One("SELECT * FROM actions WHERE id=?", id); err != nil {
			return nil, err
		}
	}
	d["Away"] = false
	if p.home.S("link") == "bridge" {
		seen := s.a.DB.Int("SELECT MAX(seen_at) FROM bridges WHERE home_id=? AND status='active'", p.id())
		d["Away"], d["Seen"] = seen < platform.Now()-60, seen
	}
	return d, nil
}

// changesOf describes a list of wishes for people.
func (s *service) changesOf(db reader, p *person, wants []speak.Want) ([]Row, error) {
	ds, err := things(db, p.id())
	if err != nil {
		return nil, err
	}
	out := []Row{}
	for _, w := range wants {
		for _, d := range ds {
			if d.I("id") == w.Device {
				to, err := check(p, d, w.State)
				if err != nil {
					return nil, err
				}
				out = append(out, Row{"name": d.S("name"), "room": d.S("room"), "kind": d.S("kind"), "from": d.S("says"), "to": speak.Say(d.S("kind"), d.B("dims"), to), "same": to == state(d), "sensitive": d["sensitive"]})
			}
		}
	}
	return out, nil
}

// propose shows exactly what would change and asks for a yes.
func (s *service) propose(c *ctx, p *person, source, text string, wants []speak.Want, notes []string) error {
	var rows []Row
	var tok string
	err := s.tx(func(db store) (err error) {
		if rows, err = s.changesOf(db, p, wants); err != nil {
			return err
		}
		tok, err = s.offer(db, p, 1, source, text, wants)
		return err
	})
	if err != nil {
		return err
	}
	d, err := s.now(c, p)
	if err != nil {
		return err
	}
	d["Offer"], d["Token"], d["Text"], d["Notes"], d["Source"] = rows, tok, text, notes, source
	return s.show(c, p, "living", "home", d)
}

// run applies wishes and sends the person to the right next page: back home, or to the second question.
func (s *service) run(c *ctx, p *person, source, text string, wants []speak.Want) error {
	home := fmt.Sprintf("/app/living/%d", p.id())
	var tok string
	err := s.tx(func(db store) error {
		_, err := s.apply(db, p, source, text, wants, false)
		var two secondYes
		if errors.As(err, &two) {
			tok, err = s.offer(db, p, 2, source, text, wants)
		}
		return err
	})
	if err != nil {
		return err
	}
	if tok != "" {
		return c.Go(home+"/sure/"+tok, "")
	}
	s.sent(p.id())
	return c.Go(home, "")
}

// carry applies a confirmed proposal. A way back remembers which action it takes back.
func (s *service) carry(db store, p *person, source, text string, wants []speak.Want, yes bool) error {
	src, ref, _ := strings.Cut(source, ":")
	if _, err := s.apply(db, p, src, text, wants, yes); err != nil || src != "undo" {
		return err
	}
	return db.Run("UPDATE actions SET undone=1 WHERE id=? AND home_id=? AND user_id=?", ref, p.id(), p.uid)
}

func (s *service) livingRoutes() {
	a := s.a
	s.lives("GET /app/living/{id}", everyone, func(c *ctx, p *person) error {
		d, err := s.now(c, p)
		if err != nil {
			return err
		}
		return s.show(c, p, "living", "home", d)
	})
	// tells the page that something has changed, without saying what
	s.lives("GET /app/living/{id}/live", everyone, func(c *ctx, p *person) error {
		end := time.Now().Add(5 * time.Minute) // then the browser asks again, and is refused if the person has left
		if p.until > 0 && time.Unix(p.until, 0).Before(end) {
			end = time.Unix(p.until, 0)
		}
		x, stop := context.WithDeadline(c.R.Context(), end)
		defer stop()
		a.Hub.Stream(c.W, c.R.WithContext(x), topic(p.id()))
		return nil
	})
	// a press on the page of one device; the form always says what is wanted, never "the other way round"
	s.lives("POST /app/living/{id}/devices/{device}", everyone, func(c *ctx, p *person) error {
		d, err := a.DB.One("SELECT * FROM devices WHERE id=? AND home_id=?", c.ID("device"), p.id())
		if err != nil {
			return err
		}
		if d == nil || !p.uses(d) {
			return platform.ErrNotFound
		}
		w := state(d)
		switch c.F("on") {
		case "1":
			w.On = true
		case "0":
			w.On = false
		case "":
		default:
			return note("That is neither on nor off.")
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
		} else if c.F("on") == "" {
			return note("Nothing was chosen.")
		}
		return s.run(c, p, "page", "", []speak.Want{{Device: d.I("id"), State: w}})
	})
	s.lives("POST /app/living/{id}/say", everyone, func(c *ctx, p *person) error { return s.say(c, p) })
	s.lives("POST /app/living/{id}/scenes/{scene}/start", everyone, func(c *ctx, p *person) error { return s.start(c, p, c.ID("scene"), "") })
	// the first yes
	s.lives("POST /app/living/{id}/do", everyone, func(c *ctx, p *person) error {
		home := fmt.Sprintf("/app/living/%d", p.id())
		if c.F("do") == "no" {
			_, _ = a.DB.Run("DELETE FROM proposals WHERE hash=? AND user_id=?", platform.Hash(c.F("token")), p.uid)
			return c.Go(home, "Nothing was changed.")
		}
		var tok, source, text string
		var wants []speak.Want
		stale := false
		err := s.tx(func(db store) error {
			r, err := take(db, p, 1, c.F("token"))
			if err != nil {
				return err
			}
			if err := unpack(r.S("wants"), &wants); err != nil {
				return err
			}
			source, text = r.S("source"), r.S("text")
			now, err := revisions(db, p.id(), wants)
			if err != nil {
				return err
			}
			if now != r.S("revs") {
				stale = true
				return nil
			}
			err = s.carry(db, p, source, text, wants, false)
			var two secondYes
			if errors.As(err, &two) {
				tok, err = s.offer(db, p, 2, source, text, wants)
			}
			return err
		})
		if err != nil {
			return err
		}
		if stale {
			switch {
			case source == "sentence":
				c.R.Form.Set("text", text)
				c.R.Form.Set("changed", "1")
				return s.say(c, p)
			case strings.HasPrefix(source, "undo"):
				return c.Fail(home, "The home has changed since the question, so nothing was taken back. Please try again.")
			}
			return s.propose(c, p, source, text, wants, []string{"Somebody has changed the home since the question. This is how it looks now."})
		}
		if tok != "" {
			return c.Go(home+"/sure/"+tok, "")
		}
		s.sent(p.id())
		return c.Go(home, "")
	})
	s.lives("GET /app/living/{id}/sure/{token}", family, func(c *ctx, p *person) error {
		r, err := a.DB.One("SELECT * FROM proposals WHERE hash=? AND home_id=? AND user_id=? AND step=2 AND expires_at>?", platform.Hash(c.R.PathValue("token")), p.id(), p.uid, platform.Now())
		if err != nil {
			return err
		}
		if r == nil {
			return c.Fail(fmt.Sprintf("/app/living/%d", p.id()), "This question is no longer open. Nothing was changed.")
		}
		var wants []speak.Want
		if err := unpack(r.S("wants"), &wants); err != nil {
			return err
		}
		rows, err := s.changesOf(a.DB, p, wants)
		if err != nil {
			return err
		}
		return s.show(c, p, "sure", "home", Row{"Title": "Are you sure?", "Offer": rows, "Token": c.R.PathValue("token"), "Left": r.I("expires_at") - platform.Now()})
	})
	s.lives("POST /app/living/{id}/sure/{token}", family, func(c *ctx, p *person) error {
		home := fmt.Sprintf("/app/living/%d", p.id())
		if c.F("do") != "yes" {
			_, _ = a.DB.Run("DELETE FROM proposals WHERE hash=? AND user_id=?", platform.Hash(c.R.PathValue("token")), p.uid)
			return c.Go(home, "Nothing was changed.")
		}
		stale := false
		err := s.tx(func(db store) error {
			r, err := take(db, p, 2, c.R.PathValue("token"))
			if err != nil {
				return err
			}
			var wants []speak.Want
			if err := unpack(r.S("wants"), &wants); err != nil {
				return err
			}
			now, err := revisions(db, p.id(), wants)
			if err != nil {
				return err
			}
			if stale = now != r.S("revs"); stale {
				return nil
			}
			return s.carry(db, p, r.S("source"), r.S("text"), wants, true)
		})
		if err != nil {
			return err
		}
		if stale {
			return c.Fail(home, "Something in the home has changed since the question. Nothing was done. Please start again.")
		}
		s.sent(p.id())
		return c.Go(home, "")
	})
	s.lives("POST /app/living/{id}/undo", everyone, func(c *ctx, p *person) error { return s.undo(c, p) })

	s.lives("GET /app/living/{id}/history", family, func(c *ctx, p *person) error {
		as, err := a.DB.All("SELECT * FROM actions WHERE home_id=? ORDER BY id DESC LIMIT 60", p.id())
		if err != nil {
			return err
		}
		for _, x := range as {
			is, err := a.DB.All("SELECT i.*,d.name,d.kind,d.dims,(SELECT c.status FROM commands c WHERE c.action_id=i.action_id AND c.device_id=i.device_id) AS st FROM action_items i JOIN devices d ON d.id=i.device_id WHERE i.action_id=? ORDER BY d.name", x.I("id"))
			if err != nil {
				return err
			}
			for _, i := range is {
				i["to"] = speak.Say(i.S("kind"), i.B("dims"), speak.State{On: i.B("a_on"), Level: i.I("a_level")})
			}
			x["items"], x["when"] = is, time.Unix(x.I("at"), 0).In(zone(p.home)).Format("Mon 2 Jan, 15:04")
		}
		wall, err := a.DB.All("SELECT s.*,d.name,d.kind,d.dims FROM states s JOIN devices d ON d.id=s.device_id WHERE s.home_id=? AND s.action_id=0 AND d.kind<>'sensor' ORDER BY s.id DESC LIMIT 40", p.id())
		if err != nil {
			return err
		}
		for _, x := range wall {
			x["to"], x["when"] = speak.Say(x.S("kind"), x.B("dims"), state(x)), time.Unix(x.I("at"), 0).In(zone(p.home)).Format("Mon 2 Jan, 15:04")
		}
		ls, err := a.DB.All("SELECT * FROM home_log WHERE home_id=? ORDER BY id DESC LIMIT 100", p.id())
		if err != nil {
			return err
		}
		return s.show(c, p, "living_history", "history", Row{"Actions": as, "Wall": wall, "Log": ls})
	})
	s.lives("GET /app/living/{id}/scenes/{scene}", family, func(c *ctx, p *person) error {
		sc, err := theirScene(a.DB, p.id(), c.ID("scene"))
		if err != nil {
			return err
		}
		is, err := sceneItems(a.DB, p, sc.I("id"))
		if err != nil {
			return err
		}
		if sc.I("id") == 0 { // begin with the home as it is now
			for _, i := range is {
				d := i["device"].(Row)
				if !speak.Sensitive(d.S("kind")) {
					i["on"], i["level"], i["shown"] = d.B("is_on"), d.I("level"), d.S("level")
					if d.S("kind") == "heating" {
						i["shown"] = strings.TrimSuffix(speak.Amount("heating", d.I("level")), " °C")
					}
				}
			}
		}
		return s.show(c, p, "living_scene", "scenes", Row{"Title": "Scene", "Scene": sc, "Items": is, "Company": false, "To": fmt.Sprintf("/app/living/%d/scenes/%d", p.id(), sc.I("id"))})
	})
	s.lives("GET /app/living/{id}/scenes", family, func(c *ctx, p *person) error {
		ss, err := a.DB.All("SELECT s.*,(SELECT COUNT(*) FROM scene_items i WHERE i.scene_id=s.id) AS n,(SELECT COUNT(*) FROM scene_items i WHERE i.scene_id=s.id AND i.fixed=1) AS fixed FROM scenes s WHERE home_id=? ORDER BY s.id", p.id())
		if err != nil {
			return err
		}
		return s.show(c, p, "living_scenes", "scenes", Row{"Title": "Scenes", "Scenes": ss})
	})
	s.lives("POST /app/living/{id}/scenes/{scene}", family, func(c *ctx, p *person) error {
		if err := s.tx(func(db store) error {
			sc, err := theirScene(db, p.id(), c.ID("scene"))
			if err != nil {
				return err
			}
			if c.F("do") == "delete" {
				if db.Int("SELECT COUNT(*) FROM scene_items WHERE scene_id=? AND fixed=1", sc.I("id")) > 0 {
					return note("Your installer has fixed a part of this scene, so it cannot be deleted. You can change the rest.")
				}
				return dropScene(db, sc.I("id"))
			}
			_, err = s.saveScene(c, db, p, sc.I("id"))
			return err
		}); err != nil {
			return err
		}
		return c.Go(fmt.Sprintf("/app/living/%d/scenes", p.id()), "Saved.")
	})
	s.lives("GET /app/living/{id}/care", family, func(c *ctx, p *person) error {
		fs, err := faultsOf(a.DB, p.id(), "")
		if err != nil {
			return err
		}
		for _, f := range fs {
			if f["list"], err = notesOf(a.DB, f.I("id")); err != nil {
				return err
			}
		}
		vs, err := visitsOf(a.DB, p.id())
		if err != nil {
			return err
		}
		ds, err := a.DB.All("SELECT id,name FROM devices WHERE home_id=? ORDER BY name", p.id())
		if err != nil {
			return err
		}
		return s.show(c, p, "living_care", "care", Row{"Title": "Care", "FaultList": fs, "Visits": vs, "Devices": ds})
	})
	s.lives("POST /app/living/{id}/faults", everyone, func(c *ctx, p *person) error {
		dev, _ := strconv.ParseInt(c.F("device"), 10, 64)
		if p.role == "guest" {
			d, err := a.DB.One("SELECT * FROM devices WHERE id=?", dev)
			if err != nil {
				return err
			}
			if d == nil || !p.uses(d) {
				return platform.ErrNotFound
			}
		}
		title := clean(120, c.F("title"))
		if err := s.tx(func(db store) error {
			_, err := addFault(db, p.id(), dev, p.uid, "home", title, block(2000, c.F("body")))
			return err
		}); err != nil {
			return err
		}
		a.NotifyWorkspace(p.home.I("workspace_id"), "editor", "Fault in “"+p.home.S("name")+"”: "+title, fmt.Sprintf("/app/homes/%d/care", p.id()))
		to := "/care"
		if p.role == "guest" {
			to = ""
		}
		return c.Go(fmt.Sprintf("/app/living/%d%s", p.id(), to), "Your installer has been told.")
	})
	s.lives("POST /app/living/{id}/faults/{fault}", family, func(c *ctx, p *person) error {
		body := block(2000, c.F("body"))
		if body == "" {
			return note("Write a few words.")
		}
		f, err := a.DB.One("SELECT * FROM faults WHERE id=? AND home_id=?", c.ID("fault"), p.id())
		if err != nil {
			return err
		}
		if f == nil {
			return platform.ErrNotFound
		}
		if err := s.tx(func(db store) error {
			if err := db.Run("UPDATE faults SET status='open',closed_at=0 WHERE id=? AND status='closed'", f.I("id")); err != nil {
				return err
			}
			_, err := db.Insert("fault_notes", Row{"fault_id": f.I("id"), "side": "home", "user_id": p.uid, "body": body, "at": platform.Now()})
			return err
		}); err != nil {
			return err
		}
		a.NotifyWorkspace(p.home.I("workspace_id"), "editor", "Answer from “"+p.home.S("name")+"”: "+f.S("title"), fmt.Sprintf("/app/homes/%d/faults/%d", p.id(), f.I("id")))
		return c.Go(fmt.Sprintf("/app/living/%d/care", p.id()), "Your note was added.")
	})
	s.lives("GET /app/living/{id}/book", family, func(c *ctx, p *person) error {
		d, err := s.book(p.home)
		if err != nil {
			return err
		}
		d["Back"], d["Lives"] = fmt.Sprintf("/app/living/%d", p.id()), true
		return c.Render("book", d)
	})
	s.lives("GET /app/living/{id}/accept", heads, func(c *ctx, p *person) error {
		if p.home.S("stage") != "handed" {
			return c.Go(fmt.Sprintf("/app/living/%d", p.id()), "")
		}
		w, err := a.DB.One("SELECT name FROM workspaces WHERE id=?", p.home.I("workspace_id"))
		if err != nil {
			return err
		}
		ex := a.DB.Int("SELECT COUNT(*) FROM proofs WHERE result='excepted' AND id IN(SELECT MAX(id) FROM proofs WHERE home_id=? GROUP BY device_id,step)", p.id())
		return s.show(c, p, "accept", "home", Row{"Title": "Welcome home", "By": w.S("name"), "Except": ex, "Count": a.DB.Int("SELECT COUNT(*) FROM devices WHERE home_id=?", p.id())})
	})
	s.lives("POST /app/living/{id}/accept", heads, func(c *ctx, p *person) error {
		if err := s.tx(func(db store) error {
			n, err := db.Changed("UPDATE homes SET stage='living',lived_at=?,door_until=0 WHERE id=? AND stage='handed'", platform.Now(), p.id())
			if err != nil {
				return err
			}
			if n == 0 {
				return note("The handover is not open any more.")
			}
			// the history begins today, with the home as it is
			if err := db.Run("INSERT INTO states(home_id,device_id,is_on,level,at) SELECT home_id,id,is_on,level,? FROM devices WHERE home_id=?", platform.Now(), p.id()); err != nil {
				return err
			}
			return s.log(db, p.id(), "home", p.name, "accepted the handover. From now on the company sees nothing of what happens here unless you open the door.")
		}); err != nil {
			return err
		}
		a.NotifyWorkspace(p.home.I("workspace_id"), "manager", "“"+p.home.S("name")+"” was accepted", fmt.Sprintf("/app/homes/%d", p.id()))
		return c.Go(fmt.Sprintf("/app/living/%d", p.id()), "Welcome home.")
	})
}

func unpack(s string, v any) error {
	if err := jsonInto(s, v); err != nil {
		slog.Error("broken proposal", "err", err)
		return note("This question is no longer open. Please say again what you want.")
	}
	return nil
}
