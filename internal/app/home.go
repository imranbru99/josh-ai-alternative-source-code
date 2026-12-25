package app

import (
	"errors"
	"fmt"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/imranbru99/josh-ai-alternative-source-code/internal/bridge"
	"github.com/imranbru99/josh-ai-alternative-source-code/internal/platform"
	"github.com/imranbru99/josh-ai-alternative-source-code/internal/speak"
)

var zones = []string{"UTC", "Europe/London", "Europe/Amsterdam", "Europe/Berlin", "Europe/Madrid", "Europe/Athens", "Europe/Istanbul", "Africa/Cairo", "Africa/Lagos", "Africa/Johannesburg", "Asia/Dubai", "Asia/Karachi", "Asia/Kolkata", "Asia/Dhaka", "Asia/Bangkok", "Asia/Singapore", "Asia/Tokyo", "Australia/Sydney", "Pacific/Auckland", "America/Sao_Paulo", "America/New_York", "America/Chicago", "America/Denver", "America/Los_Angeles"}

// stages are the steps in the life of a home.
var stages = []Row{{"key": "plan", "name": "Plan"}, {"key": "commission", "name": "Commission"}, {"key": "handed", "name": "Hand over"}, {"key": "living", "name": "Live in and look after"}}

func (s *service) home(c *ctx) (Row, error) { return s.a.Record("homes", c.WSID(), c.ID("id")) }

// sheet is the data that every page of a home in the company panel shows.
func (s *service) sheet(c *ctx, h Row, tab string, more Row) error {
	id := h.I("id")
	look, act := worker(c, h)
	d := Row{"Title": h.S("name"), "Home": h, "Tab": tab, "Look": look, "Act": act, "Stages": stages, "Writes": c.Can("editor"), "Manages": c.Can("manager"), "Moves": moves(c, h),
		"Faults": s.a.DB.Int("SELECT COUNT(*) FROM faults WHERE home_id=? AND status<>'closed'", id), "Now": platform.Now(), "DoorUntil": day(h, h.I("door_until"))}
	for k, v := range more {
		d[k] = v
	}
	return c.Render("home_"+tab, d)
}

// moves reports whether a colleague may change what a home does: its rooms, devices and connections.
// Once people live there, only while they hold the door open for changes.
func moves(c *ctx, h Row) bool {
	if h.S("stage") == "handed" {
		return false
	}
	_, act := worker(c, h)
	return act
}

func (s *service) mayMove(c *ctx, h Row) error {
	if moves(c, h) {
		return nil
	}
	if h.S("stage") == "living" {
		return note("People live here. Ask them to open the door for changes first.")
	}
	return note("This home waits for its residents. Take the handover back to change it.")
}

// told writes down for the residents what the company did, once somebody lives there.
func (s *service) told(db store, c *ctx, h Row, text string) error {
	if h.S("stage") != "living" {
		return nil
	}
	return s.log(db, h.I("id"), "company", c.User.S("name"), text)
}

func (s *service) homeRoutes() {
	a := s.a
	a.Member("GET /app/homes", "viewer", func(c *ctx) error {
		q := c.F("q")
		hs, err := a.DB.All(`SELECT h.*,(SELECT COUNT(*) FROM devices d WHERE d.home_id=h.id) AS devices,(SELECT COUNT(*) FROM rooms r WHERE r.home_id=h.id) AS rooms,
			(SELECT COUNT(*) FROM faults f WHERE f.home_id=h.id AND f.status<>'closed') AS faults,(SELECT MIN(day) FROM visits v WHERE v.home_id=h.id AND v.status='planned') AS visit,(SELECT MAX(seen_at) FROM bridges b WHERE b.home_id=h.id AND b.status='active') AS seen
			FROM homes h WHERE h.workspace_id=? AND (h.name LIKE ? OR h.address LIKE ?) ORDER BY h.name COLLATE NOCASE LIMIT 500`, c.WSID(), "%"+q+"%", "%"+q+"%")
		if err != nil {
			return err
		}
		by := map[string][]Row{}
		for _, h := range hs {
			h["door"] = h.I("door_until") > platform.Now()
			by[h.S("stage")] = append(by[h.S("stage")], h)
		}
		groups := []Row{}
		for _, st := range stages {
			if l := by[st.S("key")]; len(l) > 0 {
				groups = append(groups, Row{"name": st.S("name"), "homes": l})
			}
		}
		return c.Render("homes", Row{"Title": "Homes", "Groups": groups, "Q": q, "Zones": zones, "Writes": c.Can("editor"), "Left": s.homesLeft(c), "Now": platform.Now()})
	})
	a.Member("POST /app/homes", "editor", func(c *ctx) error {
		name := clean(80, c.F("name"))
		if name == "" {
			return note("Give the home a name.")
		}
		z := c.F("zone")
		if _, err := time.LoadLocation(z); err != nil || z == "" || z == "Local" {
			return note("Choose a time zone from the list.")
		}
		var id int64
		err := s.tx(func(db store) error {
			if n := c.Plan().Limits["homes"]; n >= 0 && db.Int("SELECT COUNT(*) FROM homes WHERE workspace_id=?", c.WSID()) >= n {
				return note(fmt.Sprintf("Your plan includes %d homes. Choose a larger plan under Billing.", n))
			}
			var err error
			id, err = db.Insert("homes", Row{"workspace_id": c.WSID(), "name": name, "address": clean(160, c.F("address")), "zone": z, "created_by": c.UID(), "created_at": platform.Now()})
			return err
		})
		if err != nil {
			return err
		}
		c.Audit("home.create", name)
		return c.Go(fmt.Sprintf("/app/homes/%d", id), "The home was added. Draw its rooms first.")
	})
	a.Member("GET /app/homes/{id}", "viewer", func(c *ctx) error {
		h, err := s.home(c)
		if err != nil {
			return err
		}
		look, _ := worker(c, h)
		rs, ds, err := s.technical(a.DB, h.I("id"))
		if err != nil {
			return err
		}
		return s.sheet(c, h, "plan", Row{"Floors": drawing(rs, ds, look), "Rooms": rs, "Devices": ds, "Kinds": kinds, "Zones": zones, "Unproven": s.unproven(a.DB, h.I("id")), "Drawn": len(rs) > 0})
	})
	a.Member("POST /app/homes/{id}", "editor", func(c *ctx) error {
		h, err := s.home(c)
		if err != nil {
			return err
		}
		name, z := clean(80, c.F("name")), c.F("zone")
		if _, err := time.LoadLocation(z); err != nil || name == "" || z == "" || z == "Local" {
			return note("A name and a time zone are needed.")
		}
		if h.S("stage") == "living" && z != h.S("zone") {
			if err := s.mayMove(c, h); err != nil {
				return err
			}
		}
		if err := s.tx(func(db store) error {
			if err := db.Run("UPDATE homes SET name=?,address=?,zone=? WHERE id=?", name, clean(160, c.F("address")), z, h.I("id")); err != nil {
				return err
			}
			return s.told(db, c, h, "changed the name, the address or the time zone of the home.")
		}); err != nil {
			return err
		}
		return c.Go(fmt.Sprintf("/app/homes/%d", h.I("id")), "Saved.")
	})
	a.Member("POST /app/homes/{id}/delete", "manager", func(c *ctx) error {
		h, err := s.home(c)
		if err != nil {
			return err
		}
		if h.S("stage") == "living" {
			return note("People live here. They can leave the company on their own page. After that you can delete the home.")
		}
		if c.F("name") != h.S("name") {
			return note("Type the name of the home exactly as it is written.")
		}
		if err := s.tx(func(db store) error { return erase(db, h.I("id")) }); err != nil {
			return err
		}
		c.Audit("home.delete", h.S("name"))
		return c.Go("/app/homes", "The home and everything that belongs to it was deleted.")
	})
	a.Member("GET /app/company", "manager", func(c *ctx) error {
		r, err := a.DB.One("SELECT * FROM company WHERE workspace_id=?", c.WSID())
		if err != nil {
			return err
		}
		if r == nil {
			r = Row{}
		}
		return c.Render("company", Row{"Title": "Company card", "Card": r})
	})
	a.Member("POST /app/company", "manager", func(c *ctx) error {
		_, err := a.DB.Run("INSERT INTO company(workspace_id,phone,email,hours,words) VALUES(?,?,?,?,?) ON CONFLICT(workspace_id) DO UPDATE SET phone=excluded.phone,email=excluded.email,hours=excluded.hours,words=excluded.words",
			c.WSID(), clean(60, c.F("phone")), clean(120, c.F("email")), clean(160, c.F("hours")), block(1500, c.F("words")))
		if err != nil {
			return err
		}
		return c.Go("/app/company", "Saved. Every handover book shows it from now on.")
	})
}

func (s *service) homesLeft(c *ctx) int64 {
	n := c.Plan().Limits["homes"]
	if n < 0 {
		return -1
	}
	return max(0, n-s.a.DB.Int("SELECT COUNT(*) FROM homes WHERE workspace_id=?", c.WSID()))
}

// erase deletes a home with everything that belongs to it.
func erase(db store, id int64) error {
	for _, q := range []string{
		"DELETE FROM scene_items WHERE scene_id IN(SELECT id FROM scenes WHERE home_id=?)", "DELETE FROM fault_notes WHERE fault_id IN(SELECT id FROM faults WHERE home_id=?)",
		"DELETE FROM visit_parts WHERE visit_id IN(SELECT id FROM visits WHERE home_id=?)", "DELETE FROM action_items WHERE action_id IN(SELECT id FROM actions WHERE home_id=?)",
	} {
		if err := db.Run(q, id); err != nil {
			return err
		}
	}
	for _, t := range []string{"rooms", "devices", "scenes", "proofs", "faults", "visits", "residents", "joins", "actions", "states", "proposals", "commands", "bridges", "pairings", "home_keys", "home_log", "requests"} {
		if err := db.Run("DELETE FROM "+t+" WHERE home_id=?", id); err != nil {
			return err
		}
	}
	return db.Run("DELETE FROM homes WHERE id=?", id)
}

// technical returns rooms and devices with their type, without saying what the devices do.
func (s *service) technical(db reader, home int64) (rooms, devices []Row, err error) {
	if rooms, err = db.All("SELECT * FROM rooms WHERE home_id=? ORDER BY floor,y,x,id", home); err != nil {
		return
	}
	if devices, err = things(db, home); err != nil {
		return
	}
	ts, err := db.All("SELECT t.* FROM types t JOIN homes h ON h.workspace_id=t.workspace_id WHERE h.id=?", home)
	m := map[int64]Row{}
	for _, t := range ts {
		m[t.I("id")] = t
	}
	for _, d := range devices {
		d["type"], d["care"], d["check_months"] = m[d.I("type_id")].S("name"), m[d.I("type_id")].S("care"), m[d.I("type_id")].I("check_months")
	}
	return rooms, devices, err
}

const grid = 24 // pixels on the drawing for half a metre

// drawing prepares the floors of a home for the page. Only when look is true does it show what the devices do.
func drawing(rooms, devices []Row, look bool) []Row {
	floors, at := []Row{}, map[string]int{}
	for _, r := range rooms {
		i, ok := at[r.S("floor")]
		if !ok {
			i = len(floors)
			at[r.S("floor")] = i
			floors = append(floors, Row{"name": r.S("floor"), "rooms": []Row{}, "devices": []Row{}, "x0": r.I("x"), "y0": r.I("y"), "x1": int64(0), "y1": int64(0)})
		}
		f := floors[i]
		f["x0"], f["y0"] = min(f.I("x0"), r.I("x")), min(f.I("y0"), r.I("y"))
		f["x1"], f["y1"] = max(f.I("x1"), r.I("x")+r.I("w")), max(f.I("y1"), r.I("y")+r.I("h"))
		sum, n, k := int64(0), int64(0), int64(0)
		for _, d := range devices {
			if d.I("room_id") != r.I("id") {
				continue
			}
			px, py := d.I("px"), d.I("py")
			if px <= 0 && py <= 0 { // not placed yet: in a row along the lower wall
				px, py = 10+k*18, r.I("h")*10-12
			}
			k++
			px, py = max(6, min(px, r.I("w")*10-6)), max(16, min(py, r.I("h")*10-6))
			g := Row{"id": d.I("id"), "name": d.S("name"), "kind": d.S("kind"), "x": r.I("x")*grid + px*grid/10, "y": r.I("y")*grid + py*grid/10, "px": px, "py": py, "room": r.I("id")}
			if look {
				g["says"], g["on"] = d.S("says"), d.B("is_on") || d.S("kind") == "blind" && d.I("level") < 50
				if d.S("kind") == "light" {
					n++
					if d.B("is_on") {
						sum += max(d.I("level"), 100*bit(!d.B("dims")))
					}
				}
			}
			f["devices"] = append(f["devices"].([]Row), g)
		}
		glow := 0.
		if n > 0 {
			glow = float64(sum) / float64(n) / 100
		}
		name := r.S("name")
		f["rooms"] = append(f["rooms"].([]Row), Row{"id": r.I("id"), "name": name, "x": r.I("x") * grid, "y": r.I("y") * grid, "w": r.I("w") * grid, "h": r.I("h") * grid, "gx": r.I("x"), "gy": r.I("y"), "gw": r.I("w"), "gh": r.I("h"),
			"glow": strconv.FormatFloat(glow*.9, 'f', 2, 64), "size": size(r), "short": platform.Trunc(int(max(4, r.I("w")*grid/9)), name)})
	}
	for _, f := range floors {
		x, y := f.I("x0")*grid-20, f.I("y0")*grid-20
		f["box"] = fmt.Sprintf("%d %d %d %d", x, y, f.I("x1")*grid+20-x, f.I("y1")*grid+20-y)
		f["wide"] = min(f.I("x1")*grid+20-x, 620) * 5 / 4 // small rooms are not drawn huge
		f["wide"] = f.I("x1")*grid + 20 - x
	}
	return floors
}

func size(r Row) string {
	return strings.ReplaceAll(fmt.Sprintf("%.1f × %.1f m", float64(r.I("w"))/2, float64(r.I("h"))/2), ".0", "")
}

func number(s string, lo, hi int64) (int64, bool) {
	n, err := strconv.ParseInt(strings.TrimSpace(s), 10, 64)
	return max(lo, min(n, hi)), err == nil && n >= lo && n <= hi
}

// tenths reads "21.5" or "21,5" as 215.
func tenths(s string) (int64, error) {
	f, err := strconv.ParseFloat(strings.ReplaceAll(strings.TrimSpace(s), ",", "."), 64)
	if err != nil || !(f > -1e6 && f < 1e6) {
		return 0, errors.New("not a number")
	}
	if f < 0 {
		return int64(f*10 - .5), nil
	}
	return int64(f*10 + .5), nil
}

func (s *service) planRoutes() {
	a := s.a
	room := func(c *ctx, h Row) (Row, error) {
		r := Row{"name": clean(40, c.F("name")), "aka": strings.Join(list(clean(120, c.F("aka"))), ", "), "floor": clean(30, c.F("floor"))}
		if r.S("name") == "" || r.S("floor") == "" {
			return nil, note("A room needs a name and a floor.")
		}
		for _, n := range append([]string{r.S("name")}, list(r.S("aka"))...) {
			if !speak.Speakable(n) {
				return nil, note("“" + n + "” means something else in a sentence, or has no letters. Please choose another name.")
			}
		}
		for k, m := range map[string][2]int64{"x": {0, 60}, "y": {0, 60}, "w": {2, 40}, "h": {2, 40}} {
			n, ok := number(c.F(k), m[0], m[1])
			if !ok {
				return nil, note("The place and size of a room are whole squares of half a metre.")
			}
			r[k] = n
		}
		return r, nil
	}
	a.Member("POST /app/homes/{id}/rooms", "editor", func(c *ctx) error {
		h, err := s.home(c)
		if err != nil {
			return err
		}
		if err := s.mayMove(c, h); err != nil {
			return err
		}
		if c.F("x") == "" { // next to the last room of that floor
			_ = c.R.ParseForm()
			at := a.DB.Int("SELECT MAX(x+w) FROM rooms WHERE home_id=? AND floor=? AND y=0", h.I("id"), clean(30, c.F("floor")))
			c.R.Form.Set("x", strconv.FormatInt(min(at, 60), 10))
			c.R.Form.Set("y", "0")
		}
		r, err := room(c, h)
		if err != nil {
			return err
		}
		r["home_id"] = h.I("id")
		if err := s.tx(func(db store) error {
			if db.Int("SELECT COUNT(*) FROM rooms WHERE home_id=?", h.I("id")) >= 60 {
				return note("A home can have up to 60 rooms.")
			}
			if _, err := db.Insert("rooms", r); err != nil {
				return err
			}
			return s.told(db, c, h, "added the room “"+r.S("name")+"”.")
		}); err != nil {
			return err
		}
		return c.Go(fmt.Sprintf("/app/homes/%d", h.I("id")), "The room was drawn.")
	})
	a.Member("POST /app/homes/{id}/rooms/{room}", "editor", func(c *ctx) error {
		h, err := s.home(c)
		if err != nil {
			return err
		}
		if err := s.mayMove(c, h); err != nil {
			return err
		}
		old, err := a.DB.One("SELECT * FROM rooms WHERE id=? AND home_id=?", c.ID("room"), h.I("id"))
		if err != nil {
			return err
		}
		if old == nil {
			return platform.ErrNotFound
		}
		if c.F("do") == "delete" {
			if err := s.tx(func(db store) error {
				if db.Int("SELECT COUNT(*) FROM devices WHERE room_id=?", old.I("id")) > 0 {
					return note("There are still devices in this room. Move or remove them first.")
				}
				if err := db.Run("DELETE FROM rooms WHERE id=?", old.I("id")); err != nil {
					return err
				}
				return s.told(db, c, h, "removed the room “"+old.S("name")+"”.")
			}); err != nil {
				return err
			}
			return c.Go(fmt.Sprintf("/app/homes/%d", h.I("id")), "The room was removed.")
		}
		_ = c.R.ParseForm()
		for _, k := range []string{"name", "aka", "floor", "x", "y", "w", "h"} { // the drawing sends only what was moved
			if !c.R.Form.Has(k) {
				c.R.Form.Set(k, old.S(k))
			}
		}
		r, err := room(c, h)
		if err != nil {
			return err
		}
		if err := s.tx(func(db store) error {
			if err := db.Run("UPDATE rooms SET name=?,aka=?,floor=?,x=?,y=?,w=?,h=? WHERE id=?", r["name"], r["aka"], r["floor"], r["x"], r["y"], r["w"], r["h"], old.I("id")); err != nil {
				return err
			}
			if r.S("name") == old.S("name") && r.S("aka") == old.S("aka") && r.S("floor") == old.S("floor") {
				return nil
			}
			return s.told(db, c, h, "changed the names of the room “"+r.S("name")+"”.")
		}); err != nil {
			return err
		}
		return c.Go(fmt.Sprintf("/app/homes/%d", h.I("id")), "Saved.")
	})
	a.Member("POST /app/homes/{id}/devices", "editor", func(c *ctx) error {
		h, err := s.home(c)
		if err != nil {
			return err
		}
		if err := s.mayMove(c, h); err != nil {
			return err
		}
		d, err := s.device(c, h, nil)
		if err != nil {
			return err
		}
		d["home_id"], d["seen_at"] = h.I("id"), int64(0)
		switch d.S("kind") {
		case "heating":
			d["is_on"], d["level"] = 1, max(d.I("lo"), min(200, d.I("hi")))
		case "sensor":
			d["is_on"], d["level"] = 1, 195
		case "lock":
			d["is_on"] = 1
		case "light":
			d["level"] = 60 * d.I("dims")
		}
		var id int64
		if err := s.tx(func(db store) error {
			if db.Int("SELECT COUNT(*) FROM devices WHERE home_id=?", h.I("id")) >= 400 {
				return note("A home can have up to 400 devices.")
			}
			if id, err = db.Insert("devices", d); err != nil {
				return err
			}
			return s.told(db, c, h, "added the device “"+d.S("name")+"”.")
		}); err != nil {
			return err
		}
		s.sent(h.I("id"))
		return c.Go(fmt.Sprintf("/app/homes/%d/devices/%d", h.I("id"), id), "The device was added. Its commissioning list is ready.")
	})
	find := func(c *ctx) (h, d Row, err error) {
		if h, err = s.home(c); err != nil {
			return
		}
		_, ds, err := s.technical(a.DB, h.I("id"))
		if err != nil {
			return nil, nil, err
		}
		for _, d = range ds {
			if d.I("id") == c.ID("device") {
				return h, d, nil
			}
		}
		return nil, nil, platform.ErrNotFound
	}
	a.Member("GET /app/homes/{id}/devices/{device}", "viewer", func(c *ctx) error {
		h, d, err := find(c)
		if err != nil {
			return err
		}
		look, _ := worker(c, h)
		if !look {
			d["says"], d["waiting"] = "", nil
		}
		rs, _ := a.DB.All("SELECT * FROM rooms WHERE home_id=? ORDER BY floor,name", h.I("id"))
		ts, _ := a.DB.All("SELECT id,name,kind FROM types WHERE workspace_id=? ORDER BY name LIMIT 500", c.WSID())
		ps, err := s.proofs(a.DB, h.I("id"), []Row{d})
		if err != nil {
			return err
		}
		fs, err := a.DB.All("SELECT * FROM faults WHERE home_id=? AND device_id=? ORDER BY id DESC LIMIT 20", h.I("id"), d.I("id"))
		if err != nil {
			return err
		}
		return s.sheet(c, h, "device", Row{"Title": d.S("name"), "D": d, "Rooms": rs, "Types": ts, "Proof": ps[0], "DeviceFaults": fs, "Low": strings.TrimSuffix(speak.Amount("heating", d.I("lo")), " °C"), "High": strings.TrimSuffix(speak.Amount("heating", d.I("hi")), " °C"), "ConnText": d.S("conn")})
	})
	a.Member("POST /app/homes/{id}/devices/{device}", "editor", func(c *ctx) error {
		h, d, err := find(c)
		if err != nil {
			return err
		}
		back := fmt.Sprintf("/app/homes/%d", h.I("id"))
		if c.F("do") == "delete" {
			if err := s.mayMove(c, h); err != nil {
				return err
			}
			if err := s.tx(func(db store) error {
				for _, q := range []string{"DELETE FROM scene_items WHERE device_id=?", "DELETE FROM proofs WHERE device_id=?", "DELETE FROM states WHERE device_id=?", "DELETE FROM commands WHERE device_id=?", "DELETE FROM action_items WHERE device_id=?", "UPDATE faults SET device_id=0 WHERE device_id=?", "DELETE FROM devices WHERE id=?"} {
					if err := db.Run(q, d.I("id")); err != nil {
						return err
					}
				}
				return s.told(db, c, h, "removed the device “"+d.S("name")+"”.")
			}); err != nil {
				return err
			}
			s.sent(h.I("id"))
			return c.Go(back, "The device was removed.")
		}
		if c.F("do") == "place" { // dragged on the drawing
			if err := s.mayMove(c, h); err != nil {
				return err
			}
			x, ok := number(c.F("px"), 0, 400)
			y, ok2 := number(c.F("py"), 0, 400)
			if !ok || !ok2 {
				return note("That place is outside the drawing.")
			}
			if _, err := a.DB.Run("UPDATE devices SET px=?,py=? WHERE id=?", x, y, d.I("id")); err != nil {
				return err
			}
			return c.Go(back, "")
		}
		n, err := s.device(c, h, d)
		if err != nil {
			return err
		}
		moved := false
		for _, k := range []string{"name", "aka", "room_id", "dims", "apart", "lo", "hi", "conn"} {
			moved = moved || n.S(k) != d.S(k)
		}
		if moved {
			if h.S("stage") == "living" && (n.I("lo") != d.I("lo") || n.I("hi") != d.I("hi")) {
				return s.askLimits(c, h, d, n)
			}
			if err := s.mayMove(c, h); err != nil {
				return err
			}
		}
		if err := s.tx(func(db store) error {
			if err := db.Run("UPDATE devices SET name=?,aka=?,room_id=?,type_id=?,dims=?,apart=?,lo=?,hi=?,serial=?,wiring=?,place=?,installed=?,warranty=?,conn=?,rev=rev+1 WHERE id=?",
				n["name"], n["aka"], n["room_id"], n["type_id"], n["dims"], n["apart"], n["lo"], n["hi"], n["serial"], n["wiring"], n["place"], n["installed"], n["warranty"], n["conn"], d.I("id")); err != nil {
				return err
			}
			if n.S("conn") != d.S("conn") { // what was proven over the old connection has to be proven again
				if err := db.Run("DELETE FROM proofs WHERE device_id=? AND step='answer'", d.I("id")); err != nil {
					return err
				}
			}
			what := "updated the technical notes of “" + n.S("name") + "”."
			if moved {
				what = "changed the settings of “" + n.S("name") + "”."
			}
			return s.told(db, c, h, what)
		}); err != nil {
			return err
		}
		s.sent(h.I("id"))
		return c.Go(fmt.Sprintf("%s/devices/%d", back, d.I("id")), "Saved.")
	})
}

// device reads the form of a device. old is nil for a new one.
func (s *service) device(c *ctx, h, old Row) (Row, error) {
	d := Row{"name": clean(60, c.F("name")), "aka": strings.Join(list(clean(160, c.F("aka"))), ", "), "kind": c.F("kind"), "serial": clean(80, c.F("serial")), "wiring": block(1000, c.F("wiring")), "place": clean(120, c.F("place")),
		"dims": bit(c.F("dims") != ""), "apart": bit(c.F("apart") != ""), "installed": c.F("installed"), "warranty": c.F("warranty"), "room_id": int64(0), "type_id": int64(0), "lo": int64(0), "hi": int64(0), "conn": ""}
	if old != nil {
		d["kind"] = old.S("kind")
	}
	if !slices.Contains(kinds, d.S("kind")) {
		return nil, note("Choose what kind of device it is.")
	}
	if d.S("kind") != "light" {
		d["dims"] = int64(0)
	}
	if d.S("name") == "" {
		return nil, note("Give the device a name.")
	}
	for _, n := range append([]string{d.S("name")}, list(d.S("aka"))...) {
		if !speak.Speakable(n) {
			return nil, note("“" + n + "” means something else in a sentence, or has no letters. Please choose another name.")
		}
	}
	for _, k := range []string{"installed", "warranty"} {
		if _, err := time.Parse("2006-01-02", d.S(k)); d.S(k) != "" && err != nil {
			return nil, note("Write dates as year-month-day.")
		}
	}
	if id, _ := strconv.ParseInt(c.F("room_id"), 10, 64); id > 0 {
		if s.a.DB.Int("SELECT COUNT(*) FROM rooms WHERE id=? AND home_id=?", id, h.I("id")) == 0 {
			return nil, platform.ErrNotFound
		}
		d["room_id"] = id
	}
	if id, _ := strconv.ParseInt(c.F("type_id"), 10, 64); id > 0 {
		if s.a.DB.Int("SELECT COUNT(*) FROM types WHERE id=? AND workspace_id=? AND kind=?", id, h.I("workspace_id"), d.S("kind")) == 0 {
			return nil, note("This device type does not fit the kind of the device.")
		}
		d["type_id"] = id
	}
	if d.S("kind") == "heating" {
		lo, hi := int64(150), int64(230)
		if old != nil {
			lo, hi = old.I("lo"), old.I("hi")
		}
		var e1, e2 error
		if c.F("lo") != "" {
			lo, e1 = tenths(c.F("lo"))
		}
		if c.F("hi") != "" {
			hi, e2 = tenths(c.F("hi"))
		}
		if e1 != nil || e2 != nil || lo < 50 || hi > 300 || lo >= hi {
			return nil, note("Heating limits must be between 5 and 30 °C, the lower one first.")
		}
		d["lo"], d["hi"] = lo, hi
	}
	if v := c.F("conn"); v != "" {
		cn, err := bridge.Check(v, d.S("kind"))
		if err != nil {
			return nil, note(err.Error())
		}
		d["conn"] = cn
	}
	return d, nil
}

// askLimits asks the people who live in a home before the limits of their heating change.
func (s *service) askLimits(c *ctx, h, d, n Row) error {
	if err := s.tx(func(db store) error {
		if err := db.Run("UPDATE requests SET status='replaced' WHERE home_id=? AND kind='limits' AND status='open' AND json_extract(data,'$.device')=?", h.I("id"), d.I("id")); err != nil {
			return err
		}
		text := "Change the limits of “" + d.S("name") + "” from " + speak.Amount("heating", d.I("lo")) + " to " + speak.Amount("heating", d.I("hi")) + " into " + speak.Amount("heating", n.I("lo")) + " to " + speak.Amount("heating", n.I("hi")) + "."
		if _, err := db.Insert("requests", Row{"home_id": h.I("id"), "kind": "limits", "text": text, "data": toJSON(Row{"device": d.I("id"), "lo": n.I("lo"), "hi": n.I("hi")}), "user_id": c.UID(), "created_at": platform.Now()}); err != nil {
			return err
		}
		return s.told(db, c, h, "asked for other heating limits for “"+d.S("name")+"”.")
	}); err != nil {
		return err
	}
	s.tell(h, "Your installer asks for other heating limits")
	return c.Go(fmt.Sprintf("/app/homes/%d/devices/%d", h.I("id"), d.I("id")), "People live here, so they decide about heating limits. They have been asked. Nothing else was changed.")
}

// tell notifies the heads of a home.
func (s *service) tell(h Row, title string) {
	rs, _ := s.a.DB.All("SELECT user_id FROM residents WHERE home_id=? AND role='head'", h.I("id"))
	for _, r := range rs {
		s.a.Notify(r.I("user_id"), title, fmt.Sprintf("/app/living/%d", h.I("id")))
	}
}
