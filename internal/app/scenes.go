package app

import (
	"fmt"
	"slices"
	"strings"

	"github.com/imranbru99/josh-ai-alternative-source-code/internal/platform"
	"github.com/imranbru99/josh-ai-alternative-source-code/internal/speak"
)

// scenesFor returns the scenes that a person may start: every device in it must be one they may use.
func (s *service) scenesFor(db reader, p *person, mine []Row) ([]Row, error) {
	ss, err := db.All("SELECT s.*,(SELECT COUNT(*) FROM scene_items i WHERE i.scene_id=s.id) AS n FROM scenes s WHERE s.home_id=? ORDER BY s.id", p.id())
	if err != nil {
		return nil, err
	}
	is, err := db.All("SELECT i.scene_id,i.device_id FROM scene_items i JOIN scenes s ON s.id=i.scene_id WHERE s.home_id=?", p.id())
	if err != nil {
		return nil, err
	}
	can := map[int64]bool{}
	for _, d := range mine {
		can[d.I("id")] = true
	}
	return slices.DeleteFunc(ss, func(x Row) bool {
		return p.role == "guest" && (x.I("n") == 0 || slices.ContainsFunc(is, func(i Row) bool { return i.I("scene_id") == x.I("id") && !can[i.I("device_id")] }))
	}), nil
}

// sceneItems lists every device of a home with its part in a scene.
func sceneItems(db reader, p *person, scene int64) ([]Row, error) {
	ds, err := things(db, p.id())
	if err != nil {
		return nil, err
	}
	is, err := db.All("SELECT * FROM scene_items WHERE scene_id=?", scene)
	if err != nil {
		return nil, err
	}
	m := map[int64]Row{}
	for _, i := range is {
		m[i.I("device_id")] = i
	}
	out := []Row{}
	for _, d := range ds {
		if d.S("kind") == "sensor" {
			continue
		}
		r := Row{"device": d, "in": false, "on": d.S("kind") == "lock", "level": map[string]int64{"light": 60, "heating": 200, "blind": 0}[d.S("kind")]}
		if i := m[d.I("id")]; i != nil {
			st := state(i)
			r["in"], r["on"], r["level"], r["fixed"], r["lo"], r["hi"] = true, st.On, st.Level, i.B("fixed"), i.I("lo"), i.I("hi")
			r["says"] = speak.Say(d.S("kind"), d.B("dims"), st)
		}
		if d.S("kind") == "heating" {
			r["shown"] = strings.TrimSuffix(speak.Amount("heating", r.I("level")), " °C")
		} else {
			r["shown"] = r.S("level")
		}
		r["low"], r["high"] = r.S("lo"), r.S("hi")
		if d.S("kind") == "heating" {
			r["low"], r["high"] = strings.TrimSuffix(speak.Amount("heating", r.I("lo")), " °C"), strings.TrimSuffix(speak.Amount("heating", r.I("hi")), " °C")
		}
		out = append(out, r)
	}
	return out, nil
}

// saveScene writes a scene. The company sets which parts are fixed and between which values the residents may choose.
func (s *service) saveScene(c *ctx, db store, p *person, id int64) (int64, error) {
	name := clean(40, c.F("name"))
	if name == "" || !speak.Speakable(name) {
		return 0, note("A scene needs a name that is not a command by itself.")
	}
	if n := db.Int("SELECT COUNT(*) FROM scenes WHERE home_id=? AND id<>? AND lower(name)=lower(?)", p.id(), id, name); n > 0 {
		return 0, note("There is already a scene with this name.")
	}
	items, err := sceneItems(db, p, id)
	if err != nil {
		return 0, err
	}
	if id == 0 {
		if db.Int("SELECT COUNT(*) FROM scenes WHERE home_id=?", p.id()) >= 40 {
			return 0, note("A home can have up to 40 scenes.")
		}
		if id, err = db.Insert("scenes", Row{"home_id": p.id(), "name": name, "note": clean(200, c.F("note")), "by_company": bit(p.staff())}); err != nil {
			return 0, err
		}
	} else if err := db.Run("UPDATE scenes SET name=?,note=? WHERE id=?", name, clean(200, c.F("note")), id); err != nil {
		return 0, err
	}
	for _, it := range items {
		d := it["device"].(Row)
		k := d.S("id")
		in := c.F("in"+k) != ""
		if it.B("fixed") || it["fixed"] == true {
			if !p.staff() {
				continue // set by the installer: stays as it is, whatever the form says
			}
		}
		if !in {
			if err := db.Run("DELETE FROM scene_items WHERE scene_id=? AND device_id=?", id, d.I("id")); err != nil {
				return 0, err
			}
			continue
		}
		w := speak.State{On: c.F("on"+k) != "off"}
		if d.S("kind") == "heating" {
			v, err := tenths(c.F("level" + k))
			if err != nil {
				return 0, note("Write a temperature for “" + d.S("name") + "”.")
			}
			w.Level = v
		} else if d.S("kind") == "blind" || d.B("dims") {
			v, ok := number(c.F("level"+k), 0, 100)
			if !ok {
				return 0, note("Write a number from 0 to 100 for “" + d.S("name") + "”.")
			}
			w.Level = v
			if d.B("dims") && v == 0 {
				w.On = false
			}
		}
		if w, err = check(p, d, w); err != nil {
			return 0, err
		}
		if d.S("kind") == "light" && !w.On {
			w.Level = 0
		}
		row := Row{"fixed": int64(0), "lo": it.I("lo"), "hi": it.I("hi")}
		if p.staff() {
			row["fixed"] = bit(c.F("fixed"+k) != "")
			row["lo"], row["hi"] = int64(0), int64(0)
			if c.F("lo"+k) != "" || c.F("hi"+k) != "" {
				lo, e1 := tenths(c.F("lo" + k))
				hi, e2 := tenths(c.F("hi" + k))
				if d.S("kind") != "heating" {
					lo, hi = lo/10, hi/10
				}
				if e1 != nil || e2 != nil || lo >= hi || lo < 0 {
					return 0, note("The range of “" + d.S("name") + "” needs a lower and a higher number.")
				}
				row["lo"], row["hi"] = lo, hi
			}
		}
		if hi := row.I("hi"); hi > 0 && (d.S("kind") == "heating" || d.S("kind") == "blind" || w.On) && (w.Level < row.I("lo") || w.Level > hi) {
			return 0, note("In this scene “" + d.S("name") + "” stays between " + speak.Amount(d.S("kind"), row.I("lo")) + " and " + speak.Amount(d.S("kind"), hi) + ".")
		}
		if err := db.Run("INSERT INTO scene_items(scene_id,device_id,is_on,level,fixed,lo,hi) VALUES(?,?,?,?,?,?,?) ON CONFLICT(scene_id,device_id) DO UPDATE SET is_on=excluded.is_on,level=excluded.level,fixed=excluded.fixed,lo=excluded.lo,hi=excluded.hi",
			id, d.I("id"), bit(w.On), w.Level, row["fixed"], row["lo"], row["hi"]); err != nil {
			return 0, err
		}
	}
	if db.Int("SELECT COUNT(*) FROM scene_items WHERE scene_id=?", id) == 0 {
		return 0, note("Choose at least one device for the scene.")
	}
	return id, nil
}

// theirScene loads a scene of a home. 0 is a new one.
func theirScene(db reader, home, id int64) (Row, error) {
	if id == 0 {
		return Row{"id": int64(0), "name": "", "note": ""}, nil
	}
	r, err := db.One("SELECT * FROM scenes WHERE id=? AND home_id=?", id, home)
	if err == nil && r == nil {
		err = platform.ErrNotFound
	}
	return r, err
}

func (s *service) sceneRoutes() {
	a := s.a
	// the company prepares scenes until the handover; after that they belong to the residents
	mine := func(h Row) error {
		if h.S("stage") == "plan" || h.S("stage") == "commission" {
			return nil
		}
		return note("Scenes belong to the people who live here now.")
	}
	a.Member("GET /app/homes/{id}/scenes", "viewer", func(c *ctx) error {
		h, err := s.home(c)
		if err != nil {
			return err
		}
		// after the handover the company only sees that there are scenes, not what the residents made of them
		open := mine(h) == nil
		ss := []Row{}
		if open {
			if ss, err = a.DB.All("SELECT s.*,(SELECT COUNT(*) FROM scene_items i WHERE i.scene_id=s.id) AS n FROM scenes s WHERE home_id=? ORDER BY s.id", h.I("id")); err != nil {
				return err
			}
		}
		return s.sheet(c, h, "scenes", Row{"Title": h.S("name") + ": scenes", "Scenes": ss, "Open": open})
	})
	a.Member("GET /app/homes/{id}/scenes/{scene}", "editor", func(c *ctx) error {
		h, err := s.home(c)
		if err != nil {
			return err
		}
		if err := mine(h); err != nil {
			return err
		}
		sc, err := theirScene(a.DB, h.I("id"), c.ID("scene"))
		if err != nil {
			return err
		}
		is, err := sceneItems(a.DB, s.staff(c, h), sc.I("id"))
		if err != nil {
			return err
		}
		return s.sheet(c, h, "scene", Row{"Title": "Scene", "Scene": sc, "Items": is, "Company": true, "To": fmt.Sprintf("/app/homes/%d/scenes/%d", h.I("id"), sc.I("id"))})
	})
	a.Member("POST /app/homes/{id}/scenes/{scene}", "editor", func(c *ctx) error {
		h, err := s.home(c)
		if err != nil {
			return err
		}
		if err := mine(h); err != nil {
			return err
		}
		err = s.tx(func(db store) error {
			sc, err := theirScene(db, h.I("id"), c.ID("scene"))
			if err != nil {
				return err
			}
			if c.F("do") == "delete" {
				return dropScene(db, sc.I("id"))
			}
			_, err = s.saveScene(c, db, s.staff(c, h), sc.I("id"))
			return err
		})
		if err != nil {
			return err
		}
		return c.Go(fmt.Sprintf("/app/homes/%d/scenes", h.I("id")), "Saved.")
	})
}

func dropScene(db store, id int64) error {
	if err := db.Run("DELETE FROM scene_items WHERE scene_id=?", id); err != nil {
		return err
	}
	return db.Run("DELETE FROM scenes WHERE id=?", id)
}
