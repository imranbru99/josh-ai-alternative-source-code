package app

import (
	"fmt"
	"net/http"
	"net/url"
	"slices"
	"strconv"
	"time"

	"github.com/imranbru99/josh-ai-alternative-source-code/internal/platform"
	"github.com/imranbru99/josh-ai-alternative-source-code/internal/speak"
)

func (s *service) peopleRoutes() {
	a := s.a
	// an invitation into a home. The person must be signed in; the link works once.
	invite := func(db reader, tok string) (Row, error) {
		j, err := db.One("SELECT j.*,h.name AS home,h.stage,h.zone,w.name AS company FROM joins j JOIN homes h ON h.id=j.home_id JOIN workspaces w ON w.id=h.workspace_id WHERE j.hash=? AND j.used_at=0 AND j.expires_at>?", platform.Hash(tok), platform.Now())
		if err == nil && j == nil {
			err = note("This invitation is not valid any more. Ask for a new one.")
		}
		return j, err
	}
	a.Public("GET /app/join/{token}", func(c *ctx) error {
		if c.User == nil {
			http.Redirect(c.W, c.R, "/login?next="+url.QueryEscape(c.R.URL.Path), http.StatusSeeOther)
			return nil
		}
		j, err := invite(a.DB, c.R.PathValue("token"))
		if err != nil {
			return err
		}
		rs, err := roomNames(a.DB, j.I("home_id"), ids(j.S("rooms")))
		if err != nil {
			return err
		}
		return c.Render("join", Row{"Title": "Invitation", "J": j, "RoomNames": rs, "Token": c.R.PathValue("token"), "From": day(j, j.I("from_at")), "Until": day(j, j.I("until_at"))})
	})
	a.Public("POST /app/join/{token}", func(c *ctx) error {
		if c.User == nil {
			return note("Sign in first.")
		}
		var home int64
		err := s.tx(func(db store) error {
			j, err := invite(db, c.R.PathValue("token"))
			if err != nil {
				return err
			}
			home = j.I("home_id")
			if db.Int("SELECT COUNT(*) FROM residents WHERE home_id=? AND user_id=? AND role IN('head','resident')", home, c.UID()) > 0 {
				return note("You already belong to this home.")
			}
			if j.S("role") == "head" && j.S("stage") != "handed" && j.S("stage") != "living" || j.S("role") != "head" && j.S("stage") != "living" {
				return note("This home is not ready for people yet.")
			}
			if err := db.Run("UPDATE joins SET used_at=? WHERE id=?", platform.Now(), j.I("id")); err != nil {
				return err
			}
			if err := db.Run("DELETE FROM residents WHERE home_id=? AND user_id=?", home, c.UID()); err != nil { // a guest who comes back
				return err
			}
			if _, err := db.Insert("residents", Row{"home_id": home, "user_id": c.UID(), "role": j.S("role"), "rooms": j.S("rooms"), "from_at": j.I("from_at"), "until_at": j.I("until_at"), "created_at": platform.Now()}); err != nil {
				return err
			}
			return s.log(db, home, "home", c.User.S("name"), "joined the home as "+j.S("role")+".")
		})
		if err != nil {
			return err
		}
		return c.Go(fmt.Sprintf("/app/living/%d", home), "")
	})

	s.lives("GET /app/living/{id}/people", family, func(c *ctx, p *person) error { return s.people(c, p, "") })
	s.lives("POST /app/living/{id}/people", heads, func(c *ctx, p *person) error {
		role := c.F("role")
		if !slices.Contains(everyone, role) {
			return note("Choose what this person may do.")
		}
		j := Row{"home_id": p.id(), "label": clean(60, c.F("label")), "role": role, "expires_at": platform.Now() + 7*86400, "user_id": p.uid}
		if role == "guest" {
			rs := []int64{}
			for _, v := range c.R.Form["room"] {
				id, _ := strconv.ParseInt(v, 10, 64)
				if a.DB.Int("SELECT COUNT(*) FROM rooms WHERE id=? AND home_id=?", id, p.id()) == 0 {
					return platform.ErrNotFound
				}
				rs = append(rs, id)
			}
			if len(rs) == 0 {
				return note("Choose at least one room for the guest.")
			}
			from, until, err := stay(p.home, c.F("from"), c.F("until"))
			if err != nil {
				return err
			}
			j["rooms"], j["from_at"], j["until_at"] = toJSON(rs), from, until
			j["expires_at"] = min(until, max(from, platform.Now())+7*86400)
		}
		tok := platform.Token(24)
		j["hash"] = platform.Hash(tok)
		if a.DB.Int("SELECT COUNT(*) FROM joins WHERE home_id=? AND used_at=0 AND expires_at>?", p.id(), platform.Now()) >= 30 {
			return note("There are already 30 open invitations. Withdraw some first.")
		}
		if err := s.tx(func(db store) error {
			if _, err := db.Insert("joins", j); err != nil {
				return err
			}
			return s.log(db, p.id(), "home", p.name, "invited “"+j.S("label")+"” as "+role+".")
		}); err != nil {
			return err
		}
		return s.people(c, p, a.Cfg.BaseURL+"/app/join/"+tok)
	})
	s.lives("POST /app/living/{id}/people/{person}", heads, func(c *ctx, p *person) error {
		back := fmt.Sprintf("/app/living/%d/people", p.id())
		if c.F("do") == "withdraw" {
			n, err := a.DB.Changed("DELETE FROM joins WHERE id=? AND home_id=? AND used_at=0", c.ID("person"), p.id())
			if err != nil {
				return err
			}
			if n == 0 {
				return platform.ErrNotFound
			}
			return c.Go(back, "The invitation was withdrawn.")
		}
		if err := s.tx(func(db store) error { return s.remove(db, p, c.ID("person")) }); err != nil {
			return err
		}
		return c.Go(back, "This person has no access any more.")
	})
	s.lives("POST /app/living/{id}/leave", everyone, func(c *ctx, p *person) error {
		if err := s.tx(func(db store) error {
			r := db.Int("SELECT id FROM residents WHERE home_id=? AND user_id=?", p.id(), p.uid)
			return s.remove(db, p, r)
		}); err != nil {
			return err
		}
		return c.Go("/app", "You have left the home.")
	})

	// the door: remote help only while the people who live there want it
	s.lives("GET /app/living/{id}/door", family, func(c *ctx, p *person) error {
		ls, err := a.DB.All("SELECT * FROM home_log WHERE home_id=? AND side='company' ORDER BY id DESC LIMIT 100", p.id())
		if err != nil {
			return err
		}
		rq, err := a.DB.All("SELECT r.*,u.name AS who FROM requests r LEFT JOIN users u ON u.id=r.user_id WHERE r.home_id=? ORDER BY r.status='open' DESC,r.id DESC LIMIT 20", p.id())
		if err != nil {
			return err
		}
		return s.show(c, p, "door", "door", Row{"Title": "The door for your installer", "Log": ls, "Requests": rq})
	})
	s.lives("POST /app/living/{id}/door", heads, func(c *ctx, p *person) error {
		back := fmt.Sprintf("/app/living/%d/door", p.id())
		if c.F("do") == "close" {
			if err := s.tx(func(db store) error {
				if err := db.Run("UPDATE homes SET door_until=0,door_mode='' WHERE id=?", p.id()); err != nil {
					return err
				}
				return s.log(db, p.id(), "home", p.name, "closed the door.")
			}); err != nil {
				return err
			}
			return c.Go(back, "The door is closed. The company sees nothing any more.")
		}
		hours, mode := c.F("hours"), c.F("mode")
		if !slices.Contains([]string{"1", "4", "24"}, hours) || mode != "look" && mode != "switch" {
			return note("Choose how long and what for.")
		}
		n, _ := strconv.ParseInt(hours, 10, 64)
		why := clean(200, c.F("note"))
		if err := s.tx(func(db store) error {
			if err := db.Run("UPDATE homes SET door_until=?,door_mode=?,door_note=? WHERE id=?", platform.Now()+n*3600, mode, why, p.id()); err != nil {
				return err
			}
			return s.log(db, p.id(), "home", p.name, "opened the door for "+hours+" h, "+map[string]string{"look": "to look", "switch": "to look and change"}[mode]+".")
		}); err != nil {
			return err
		}
		a.NotifyWorkspace(p.home.I("workspace_id"), "editor", "“"+p.home.S("name")+"” has opened the door for "+hours+" h", fmt.Sprintf("/app/homes/%d/look", p.id()))
		return c.Go(back, "The door is open. You can close it at any time.")
	})
	s.lives("POST /app/living/{id}/requests/{request}", heads, func(c *ctx, p *person) error {
		msg, sure := "You said no. Nothing was changed.", c.F("sure") == "yes"
		err := s.tx(func(db store) error {
			r, err := db.One("SELECT * FROM requests WHERE id=? AND home_id=? AND status='open'", c.ID("request"), p.id())
			if err != nil {
				return err
			}
			if r == nil {
				return note("This question has been answered already.")
			}
			st := "refused"
			if c.F("do") == "yes" {
				if !sure {
					return note("Tick the box as well. Heating limits protect the house, so they need a second yes.")
				}
				st, msg = "accepted", "Done."
				var x struct{ Device, Lo, Hi int64 }
				if err := jsonInto(r.S("data"), &x); err != nil {
					return err
				}
				if err := limits(db, p.id(), x.Device, x.Lo, x.Hi); err != nil {
					return err
				}
			}
			if err := db.Run("UPDATE requests SET status=?,answered_at=? WHERE id=?", st, platform.Now(), r.I("id")); err != nil {
				return err
			}
			return s.log(db, p.id(), "home", p.name, st+": "+r.S("text"))
		})
		if err != nil {
			return err
		}
		s.changed(p.id())
		return c.Go(fmt.Sprintf("/app/living/%d/door", p.id()), msg)
	})

	s.lives("GET /app/living/{id}/settings", family, func(c *ctx, p *person) error { return s.rules(c, p, "") })
	s.lives("POST /app/living/{id}/settings", heads, func(c *ctx, p *person) error {
		back := fmt.Sprintf("/app/living/%d/settings", p.id())
		switch c.F("do") {
		case "keep":
			n, ok := number(c.F("days"), 0, 90)
			if !ok || !slices.Contains([]int64{0, 1, 7, 30, 90}, n) {
				return note("Choose how long the history is kept.")
			}
			if err := s.tx(func(db store) error {
				if err := db.Run("UPDATE homes SET keep_days=? WHERE id=?", n, p.id()); err != nil {
					return err
				}
				if p.home.I("keep_days") == 0 && n > 0 { // the history starts with the home as it is
					if err := db.Run("INSERT INTO states(home_id,device_id,is_on,level,at) SELECT home_id,id,is_on,level,? FROM devices WHERE home_id=?", platform.Now(), p.id()); err != nil {
						return err
					}
				}
				return s.log(db, p.id(), "home", p.name, fmt.Sprintf("keeps the history for %d days.", n))
			}); err != nil {
				return err
			}
			s.forget()
			return c.Go(back, "Saved. What is older was deleted.")
		case "erase":
			if err := s.tx(func(db store) error {
				for _, q := range []string{"DELETE FROM action_items WHERE action_id IN(SELECT id FROM actions WHERE home_id=?)", "DELETE FROM actions WHERE home_id=?", "DELETE FROM states WHERE home_id=?", "DELETE FROM commands WHERE home_id=? AND status NOT IN('queued','sent')", "DELETE FROM proposals WHERE home_id=?"} {
					if err := db.Run(q, p.id()); err != nil {
						return err
					}
				}
				return s.log(db, p.id(), "home", p.name, "deleted the history.")
			}); err != nil {
				return err
			}
			return c.Go(back, "The history was deleted.")
		case "model":
			on := bit(c.F("use") == "1")
			if err := s.tx(func(db store) error {
				if err := db.Run("UPDATE homes SET use_model=? WHERE id=?", on, p.id()); err != nil {
					return err
				}
				return s.log(db, p.id(), "home", p.name, map[int64]string{0: "turned the language model off.", 1: "allowed the language model of the company."}[on])
			}); err != nil {
				return err
			}
			return c.Go(back, "Saved.")
		case "limits":
			lo, e1 := tenths(c.F("lo"))
			hi, e2 := tenths(c.F("hi"))
			dev, _ := strconv.ParseInt(c.F("device"), 10, 64)
			if e1 != nil || e2 != nil {
				return note("Write two temperatures.")
			}
			if c.F("sure") != "yes" {
				return note("Tick the box as well. Heating limits protect the house, so they need a second yes.")
			}
			if err := s.tx(func(db store) error {
				if err := limits(db, p.id(), dev, lo, hi); err != nil {
					return err
				}
				return s.log(db, p.id(), "home", p.name, "changed heating limits to "+speak.Amount("heating", lo)+" to "+speak.Amount("heating", hi)+".")
			}); err != nil {
				return err
			}
			s.changed(p.id())
			return c.Go(back, "The limits were changed.")
		case "end": // the company keeps its technical notes, but nothing about life in the home and no connection to it
			if c.F("name") != p.home.S("name") {
				return note("Type the name of the home exactly as it is written.")
			}
			if err := s.tx(func(db store) error {
				for _, q := range []string{"DELETE FROM action_items WHERE action_id IN(SELECT id FROM actions WHERE home_id=?)", "DELETE FROM actions WHERE home_id=?", "DELETE FROM states WHERE home_id=?", "DELETE FROM commands WHERE home_id=?", "DELETE FROM proposals WHERE home_id=?", "DELETE FROM home_log WHERE home_id=?", "DELETE FROM home_keys WHERE home_id=?", "DELETE FROM bridges WHERE home_id=?", "DELETE FROM pairings WHERE home_id=?", "DELETE FROM joins WHERE home_id=?", "DELETE FROM residents WHERE home_id=?", "DELETE FROM requests WHERE home_id=?",
					"DELETE FROM scene_items WHERE scene_id IN(SELECT id FROM scenes WHERE home_id=?)", "DELETE FROM scenes WHERE home_id=?", "UPDATE devices SET is_on=0,level=0,seen_at=0,seen_n=0,gone=0 WHERE home_id=?", "UPDATE homes SET stage='commission',link='sim',door_until=0,use_model=0,lived_at=0,handed_at=0 WHERE id=?"} {
					if err := db.Run(q, p.id()); err != nil {
						return err
					}
				}
				return nil
			}); err != nil {
				return err
			}
			a.NotifyWorkspace(p.home.I("workspace_id"), "manager", "The residents of “"+p.home.S("name")+"” have ended the connection", fmt.Sprintf("/app/homes/%d", p.id()))
			return c.Go("/app", "The connection has ended. Everything about life in this home was deleted.")
		}
		return platform.ErrNotFound
	})
	s.lives("POST /app/living/{id}/keys", family, func(c *ctx, p *person) error {
		name := clean(60, c.F("name"))
		if name == "" {
			return note("Give the key a name.")
		}
		if a.DB.Int("SELECT COUNT(*) FROM home_keys WHERE home_id=?", p.id()) >= 20 {
			return note("A home can have up to 20 keys.")
		}
		key := "hk_" + platform.Token(24)
		if err := s.tx(func(db store) error {
			if _, err := db.Insert("home_keys", Row{"home_id": p.id(), "user_id": p.uid, "name": name, "hash": platform.Hash(key), "can_switch": bit(c.F("switch") != ""), "created_at": platform.Now()}); err != nil {
				return err
			}
			return s.log(db, p.id(), "home", p.name, "made the key “"+name+"” for a program.")
		}); err != nil {
			return err
		}
		return s.rules(c, p, key)
	})
	s.lives("POST /app/living/{id}/keys/{key}/delete", family, func(c *ctx, p *person) error {
		n, err := a.DB.Changed("DELETE FROM home_keys WHERE id=? AND home_id=? AND (user_id=? OR ?)", c.ID("key"), p.id(), p.uid, bit(p.role == "head"))
		if err != nil {
			return err
		}
		if n == 0 {
			return platform.ErrNotFound
		}
		return c.Go(fmt.Sprintf("/app/living/%d/settings", p.id()), "The key was deleted.")
	})
}

// limits changes between which temperatures a heating may be set.
func limits(db store, home, device, lo, hi int64) error {
	if lo < 50 || hi > 300 || lo >= hi {
		return note("Heating limits must be between 5 and 30 °C, the lower one first.")
	}
	n, err := db.Changed("UPDATE devices SET lo=?,hi=?,rev=rev+1 WHERE id=? AND home_id=? AND kind='heating'", lo, hi, device, home)
	if err == nil && n == 0 {
		err = platform.ErrNotFound
	}
	return err
}

// remove takes a person out of a home, with their keys and open questions.
func (s *service) remove(db store, p *person, id int64) error {
	r, err := db.One("SELECT r.*,u.name FROM residents r JOIN users u ON u.id=r.user_id WHERE r.id=? AND r.home_id=?", id, p.id())
	if err != nil {
		return err
	}
	if r == nil {
		return platform.ErrNotFound
	}
	if r.S("role") == "head" && db.Int("SELECT COUNT(*) FROM residents WHERE home_id=? AND role='head'", p.id()) < 2 {
		return note("Somebody has to decide about this home. Invite another head first, or end the connection under Settings.")
	}
	for _, q := range []string{"DELETE FROM residents WHERE home_id=? AND user_id=?", "DELETE FROM home_keys WHERE home_id=? AND user_id=?", "DELETE FROM proposals WHERE home_id=? AND user_id=?"} {
		if err := db.Run(q, p.id(), r.I("user_id")); err != nil {
			return err
		}
	}
	return s.log(db, p.id(), "home", p.name, "ended the access of "+r.S("name")+".")
}

// stay reads the days of a guest: from the start of the first day to the end of the last, on the clock of the home.
func stay(h Row, from, until string) (int64, int64, error) {
	z := zone(h)
	f, e1 := time.ParseInLocation("2006-01-02", from, z)
	u, e2 := time.ParseInLocation("2006-01-02", until, z)
	if e1 != nil || e2 != nil {
		return 0, 0, note("A guest needs a first and a last day.")
	}
	end := time.Date(u.Year(), u.Month(), u.Day()+1, 0, 0, 0, 0, z) // not 24 hours later: the clock may change that night
	if u.Before(f) || !end.After(time.Now()) {
		return 0, 0, note("The last day must not be before the first day or in the past.")
	}
	if end.After(time.Now().AddDate(1, 0, 1)) {
		return 0, 0, note("A guest can stay up to a year. For longer, invite the person as a resident.")
	}
	return f.Unix(), end.Unix(), nil
}

func day(h Row, at int64) string {
	if at == 0 {
		return ""
	}
	return time.Unix(at, 0).In(zone(h)).Format("Mon 2 Jan 2006, 15:04")
}

func roomNames(db reader, home int64, in []int64) ([]string, error) {
	rs, err := db.All("SELECT id,name FROM rooms WHERE home_id=? ORDER BY id", home)
	out := []string{}
	for _, r := range rs {
		if slices.Contains(in, r.I("id")) {
			out = append(out, r.S("name"))
		}
	}
	return out, err
}

func (s *service) people(c *ctx, p *person, link string) error {
	db := s.a.DB
	ps, err := db.All("SELECT r.*,u.name,u.email FROM residents r JOIN users u ON u.id=r.user_id WHERE r.home_id=? ORDER BY r.role='guest',r.id", p.id())
	if err != nil {
		return err
	}
	js, err := db.All("SELECT * FROM joins WHERE home_id=? AND used_at=0 AND expires_at>? ORDER BY id", p.id(), platform.Now())
	if err != nil {
		return err
	}
	for _, l := range [][]Row{ps, js} {
		for _, r := range l {
			if r["names"], err = roomNames(db, p.id(), ids(r.S("rooms"))); err != nil {
				return err
			}
			r["from"], r["until"], r["over"] = day(p.home, r.I("from_at")), day(p.home, r.I("until_at")), r.I("until_at") > 0 && r.I("until_at") <= platform.Now()
		}
	}
	rs, err := db.All("SELECT * FROM rooms WHERE home_id=? ORDER BY floor,name", p.id())
	if err != nil {
		return err
	}
	return s.show(c, p, "people", "people", Row{"Title": "People", "People": ps, "Joins": js, "Rooms": rs, "Link": link, "Me": p.uid, "Today": time.Now().In(zone(p.home)).Format("2006-01-02")})
}

func (s *service) rules(c *ctx, p *person, key string) error {
	db := s.a.DB
	ks, err := db.All("SELECT k.*,u.name AS who FROM home_keys k JOIN users u ON u.id=k.user_id WHERE k.home_id=? ORDER BY k.id", p.id())
	if err != nil {
		return err
	}
	hs, err := db.All("SELECT * FROM devices WHERE home_id=? AND kind='heating' ORDER BY id", p.id())
	if err != nil {
		return err
	}
	for _, d := range hs {
		d["low"], d["high"] = fmt.Sprintf("%.1f", float64(d.I("lo"))/10), fmt.Sprintf("%.1f", float64(d.I("hi"))/10)
	}
	br, err := db.One("SELECT * FROM bridges WHERE home_id=? ORDER BY id DESC LIMIT 1", p.id())
	if err != nil {
		return err
	}
	return s.show(c, p, "living_settings", "settings", Row{"Title": "Settings of the home", "Keys": ks, "NewKey": key, "Heatings": hs, "Bridge": br, "ModelName": s.model(p.home.I("workspace_id")).Name, "Days": []int64{0, 1, 7, 30, 90}, "Base": s.a.Cfg.BaseURL})
}
