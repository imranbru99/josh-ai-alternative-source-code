package app

import (
	"fmt"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/imranbru99/josh-ai-alternative-source-code/internal/platform"
)

var faultStates = []string{"open", "planned", "waiting", "closed"}

// addFault writes down a fault. side says who noticed it: home or company.
func addFault(db store, home, device, uid int64, side, title, body string) (int64, error) {
	if title == "" {
		return 0, note("Say in a few words what is wrong.")
	}
	if device > 0 && db.Int("SELECT COUNT(*) FROM devices WHERE id=? AND home_id=?", device, home) == 0 {
		return 0, platform.ErrNotFound
	}
	if db.Int("SELECT COUNT(*) FROM faults WHERE home_id=? AND status<>'closed'", home) >= 100 {
		return 0, note("There are already 100 open faults in this home.")
	}
	id, err := db.Insert("faults", Row{"home_id": home, "device_id": device, "title": title, "side": side, "user_id": uid, "created_at": platform.Now()})
	if err == nil && body != "" {
		_, err = db.Insert("fault_notes", Row{"fault_id": id, "side": side, "user_id": uid, "body": body, "at": platform.Now()})
	}
	return id, err
}

func faultsOf(db reader, home int64, where string, args ...any) ([]Row, error) {
	fs, err := db.All("SELECT f.*,d.name AS device,u.name AS who,(SELECT COUNT(*) FROM fault_notes n WHERE n.fault_id=f.id) AS notes FROM faults f LEFT JOIN devices d ON d.id=f.device_id LEFT JOIN users u ON u.id=f.user_id WHERE f.home_id=? "+where+" ORDER BY f.status='closed',f.id DESC LIMIT 200", append([]any{home}, args...)...)
	return fs, err
}

func notesOf(db reader, fault int64) ([]Row, error) {
	return db.All("SELECT n.*,u.name AS who FROM fault_notes n LEFT JOIN users u ON u.id=n.user_id WHERE n.fault_id=? ORDER BY n.id", fault)
}

// due lists what will need attention: warranties that end and checks that the device type asks for.
func due(ds []Row, today time.Time) []Row {
	out := []Row{}
	for _, d := range ds {
		if t, err := time.Parse("2006-01-02", d.S("warranty")); err == nil && t.Before(today.AddDate(0, 3, 0)) && t.After(today.AddDate(0, -1, 0)) {
			w := "ends"
			if t.Before(today) {
				w = "ended"
			}
			out = append(out, Row{"device": d, "day": d.S("warranty"), "text": "Warranty " + w})
		}
		if m := int(d.I("check_months")); m > 0 {
			if t, err := time.Parse("2006-01-02", d.S("installed")); err == nil {
				if l, err := time.Parse("2006-01-02", d.S("checked")); err == nil && l.After(t) {
					t = l
				}
				if n := t.AddDate(0, m, 0); n.Before(today.AddDate(0, 1, 0)) {
					out = append(out, Row{"device": d, "day": n.Format("2006-01-02"), "text": "Regular check"})
				}
			}
		}
	}
	slices.SortFunc(out, func(a, b Row) int { return strings.Compare(a.S("day"), b.S("day")) })
	return out
}

func (s *service) careRoutes() {
	a := s.a
	a.Member("GET /app/care", "viewer", func(c *ctx) error {
		fs, err := a.DB.All("SELECT f.*,h.name AS home,d.name AS device FROM faults f JOIN homes h ON h.id=f.home_id LEFT JOIN devices d ON d.id=f.device_id WHERE h.workspace_id=? AND f.status<>'closed' ORDER BY f.id DESC LIMIT 200", c.WSID())
		if err != nil {
			return err
		}
		vs, err := a.DB.All("SELECT v.*,h.name AS home,h.address FROM visits v JOIN homes h ON h.id=v.home_id WHERE h.workspace_id=? AND v.status='planned' ORDER BY v.day,v.id LIMIT 200", c.WSID())
		if err != nil {
			return err
		}
		ds, err := a.DB.All("SELECT d.*,h.name AS home,t.check_months,"+checked+" AS checked FROM devices d JOIN homes h ON h.id=d.home_id LEFT JOIN types t ON t.id=d.type_id WHERE h.workspace_id=? AND h.stage='living' AND (d.warranty<>'' OR t.check_months>0) LIMIT 5000", c.WSID())
		if err != nil {
			return err
		}
		ps, err := a.DB.All("SELECT * FROM parts WHERE workspace_id=? AND stock<=low ORDER BY name LIMIT 50", c.WSID())
		if err != nil {
			return err
		}
		return c.Render("care", Row{"Title": "Care", "FaultList": fs, "Visits": vs, "Due": due(ds, time.Now()), "Low": ps, "Today": time.Now().Format("2006-01-02")})
	})
	a.Member("GET /app/homes/{id}/care", "viewer", func(c *ctx) error {
		h, err := s.home(c)
		if err != nil {
			return err
		}
		fs, err := faultsOf(a.DB, h.I("id"), "")
		if err != nil {
			return err
		}
		vs, err := visitsOf(a.DB, h.I("id"))
		if err != nil {
			return err
		}
		ds, err := a.DB.All("SELECT d.*,t.check_months,"+checked+" AS checked FROM devices d LEFT JOIN types t ON t.id=d.type_id WHERE d.home_id=? ORDER BY d.name", h.I("id"))
		if err != nil {
			return err
		}
		ps, err := a.DB.All("SELECT * FROM parts WHERE workspace_id=? ORDER BY name LIMIT 500", c.WSID())
		if err != nil {
			return err
		}
		return s.sheet(c, h, "care", Row{"Title": h.S("name") + ": care", "FaultList": fs, "Visits": vs, "Devices": ds, "Parts": ps, "Due": due(ds, time.Now()), "Today": time.Now().In(zone(h)).Format("2006-01-02")})
	})
	a.Member("POST /app/homes/{id}/faults", "editor", func(c *ctx) error {
		h, err := s.home(c)
		if err != nil {
			return err
		}
		dev, _ := strconv.ParseInt(c.F("device"), 10, 64)
		var id int64
		if err := s.tx(func(db store) error {
			id, err = addFault(db, h.I("id"), dev, c.UID(), "company", clean(120, c.F("title")), block(2000, c.F("body")))
			if err != nil {
				return err
			}
			return s.told(db, c, h, "wrote down a fault: "+clean(120, c.F("title")))
		}); err != nil {
			return err
		}
		return c.Go(fmt.Sprintf("/app/homes/%d/faults/%d", h.I("id"), id), "Written down.")
	})
	fault := func(c *ctx) (h, f Row, err error) {
		if h, err = s.home(c); err != nil {
			return
		}
		fs, err := faultsOf(a.DB, h.I("id"), "AND f.id=?", c.ID("fault"))
		if err == nil && len(fs) == 0 {
			err = platform.ErrNotFound
		}
		if err != nil {
			return nil, nil, err
		}
		return h, fs[0], nil
	}
	a.Member("GET /app/homes/{id}/faults/{fault}", "viewer", func(c *ctx) error {
		h, f, err := fault(c)
		if err != nil {
			return err
		}
		ns, err := notesOf(a.DB, f.I("id"))
		if err != nil {
			return err
		}
		return s.sheet(c, h, "fault", Row{"Title": f.S("title"), "F": f, "Notes": ns, "States": faultStates})
	})
	a.Member("POST /app/homes/{id}/faults/{fault}", "editor", func(c *ctx) error {
		h, f, err := fault(c)
		if err != nil {
			return err
		}
		st, body := c.F("status"), block(2000, c.F("body"))
		if !slices.Contains(faultStates, st) {
			return note("Choose a state from the list.")
		}
		if body == "" && st == f.S("status") {
			return note("Write a note or choose another state.")
		}
		if err := s.tx(func(db store) error {
			if body != "" {
				if _, err := db.Insert("fault_notes", Row{"fault_id": f.I("id"), "side": "company", "user_id": c.UID(), "body": body, "at": platform.Now()}); err != nil {
					return err
				}
			}
			if err := db.Run("UPDATE faults SET status=?,closed_at=? WHERE id=?", st, bit(st == "closed")*platform.Now(), f.I("id")); err != nil {
				return err
			}
			return s.told(db, c, h, "answered the fault “"+f.S("title")+"”.")
		}); err != nil {
			return err
		}
		if h.S("stage") == "living" && f.S("side") == "home" {
			a.Notify(f.I("user_id"), "News about a fault: "+f.S("title"), fmt.Sprintf("/app/living/%d/care", h.I("id")))
		}
		return c.Go(fmt.Sprintf("/app/homes/%d/faults/%d", h.I("id"), f.I("id")), "Saved.")
	})
	a.Member("POST /app/homes/{id}/visits", "editor", func(c *ctx) error {
		h, err := s.home(c)
		if err != nil {
			return err
		}
		day, title := c.F("day"), clean(120, c.F("title"))
		if _, err := time.Parse("2006-01-02", day); err != nil || title == "" {
			return note("A visit needs a day and a reason.")
		}
		if err := s.tx(func(db store) error {
			if _, err := db.Insert("visits", Row{"home_id": h.I("id"), "day": day, "title": title, "user_id": c.UID(), "created_at": platform.Now()}); err != nil {
				return err
			}
			return s.told(db, c, h, "planned a visit on "+day+": "+title)
		}); err != nil {
			return err
		}
		if h.S("stage") == "living" {
			s.tell(h, "A visit is planned for "+day)
		}
		return c.Go(fmt.Sprintf("/app/homes/%d/care", h.I("id")), "The visit is planned.")
	})
	a.Member("POST /app/homes/{id}/visits/{visit}", "editor", func(c *ctx) error {
		h, err := s.home(c)
		if err != nil {
			return err
		}
		v, err := a.DB.One("SELECT * FROM visits WHERE id=? AND home_id=?", c.ID("visit"), h.I("id"))
		if err != nil {
			return err
		}
		if v == nil {
			return platform.ErrNotFound
		}
		back, msg := fmt.Sprintf("/app/homes/%d/care", h.I("id")), ""
		err = s.tx(func(db store) error {
			switch c.F("do") {
			case "part": // take a part off the shelf for this visit
				part, _ := strconv.ParseInt(c.F("part"), 10, 64)
				qty, ok := number(c.F("qty"), 1, 1000)
				if !ok {
					return note("Write how many pieces were used.")
				}
				dev, _ := strconv.ParseInt(c.F("device"), 10, 64)
				if dev > 0 && db.Int("SELECT COUNT(*) FROM devices WHERE id=? AND home_id=?", dev, h.I("id")) == 0 {
					return platform.ErrNotFound
				}
				p, err := db.One("SELECT * FROM parts WHERE id=? AND workspace_id=?", part, c.WSID())
				if err != nil {
					return err
				}
				if p == nil {
					return note("Choose a part from your shelf.")
				}
				n, err := db.Changed("UPDATE parts SET stock=stock-?,updated_at=? WHERE id=? AND workspace_id=? AND stock>=?", qty, platform.Now(), part, c.WSID(), qty)
				if err != nil {
					return err
				}
				if n == 0 {
					return note(fmt.Sprintf("There are only %d of “%s” on the shelf.", p.I("stock"), p.S("name")))
				}
				msg = "The part was taken off the shelf."
				_, err = db.Insert("visit_parts", Row{"visit_id": v.I("id"), "part_id": part, "part": p.S("name"), "qty": qty, "device_id": dev})
				return err
			case "done":
				rep := block(3000, c.F("report"))
				if rep == "" {
					return note("Write what was done. The residents can read it.")
				}
				n, err := db.Changed("UPDATE visits SET status='done',report=?,done_at=? WHERE id=? AND status='planned'", rep, platform.Now(), v.I("id"))
				if err != nil {
					return err
				}
				if n == 0 {
					return note("This visit is not open any more.")
				}
				msg = "The visit is finished."
				return s.told(db, c, h, "finished the visit “"+v.S("title")+"”.")
			case "cancel":
				if db.Int("SELECT COUNT(*) FROM visit_parts WHERE visit_id=?", v.I("id")) > 0 {
					return note("Parts were already used on this visit. Finish it instead.")
				}
				n, err := db.Changed("UPDATE visits SET status='cancelled' WHERE id=? AND status='planned'", v.I("id"))
				if err != nil {
					return err
				}
				if n == 0 {
					return note("This visit is not open any more.")
				}
				msg = "The visit was cancelled."
				return s.told(db, c, h, "cancelled the visit “"+v.S("title")+"” on "+v.S("day")+".")
			}
			return note("Choose what to do with the visit.")
		})
		if err != nil {
			return err
		}
		return c.Go(back, msg)
	})
}

// checked is the day of the last finished visit to the home of device d.
const checked = "(SELECT MAX(v.day) FROM visits v WHERE v.home_id=d.home_id AND v.status='done')"

func visitsOf(db reader, home int64) ([]Row, error) {
	vs, err := db.All("SELECT * FROM visits WHERE home_id=? ORDER BY status='planned' DESC,day DESC,id DESC LIMIT 100", home)
	if err != nil {
		return nil, err
	}
	for _, v := range vs {
		if v["used"], err = db.All("SELECT p.*,d.name AS device FROM visit_parts p LEFT JOIN devices d ON d.id=p.device_id WHERE p.visit_id=? ORDER BY p.id", v.I("id")); err != nil {
			return nil, err
		}
	}
	return vs, nil
}
