package app

import (
	"fmt"
	"strings"
	"time"

	"github.com/imranbru99/josh-ai-alternative-source-code/internal/platform"
	"github.com/imranbru99/josh-ai-alternative-source-code/internal/speak"
)

type dev struct {
	room, name, aka, kind, typ, place string
	on                                bool
	level, px, py                     int64
}

type plan struct {
	name, address, zone, stage string
	rooms                      []Row
	devs                       []dev
}

func rm(floor, name, aka string, x, y, w, h int64) Row {
	return Row{"floor": floor, "name": name, "aka": aka, "x": x, "y": y, "w": w, "h": h}
}

var quarry = plan{"House on Quarry Lane", "14 Quarry Lane, Elmsworth", "Europe/London", "living",
	[]Row{rm("Ground floor", "Living room", "lounge", 0, 0, 13, 10), rm("Ground floor", "Kitchen", "", 13, 0, 9, 7), rm("Ground floor", "Hall", "hallway", 13, 7, 9, 5), rm("Ground floor", "Study", "office", 0, 10, 8, 7), rm("Ground floor", "Utility room", "", 8, 10, 5, 7), rm("Ground floor", "Garage", "", 13, 12, 9, 5),
		rm("Upstairs", "Main bedroom", "bedroom", 0, 0, 12, 9), rm("Upstairs", "Bathroom", "", 12, 0, 7, 5), rm("Upstairs", "Guest room", "", 12, 5, 10, 7), rm("Upstairs", "Landing", "", 0, 9, 12, 3)},
	[]dev{
		{"Living room", "Ceiling light", "", "light", "Dimmer module, 250 W", "Behind the double switch by the door", true, 45, 65, 45}, {"Living room", "Reading lamp", "", "light", "Dimmer module, 250 W", "Socket ring, left of the sofa", true, 70, 22, 72}, {"Living room", "Garden blind", "", "blind", "Blind motor, 10 Nm", "Box above the window", false, 40, 60, 14}, {"Living room", "Floor heating", "", "heating", "Floor heating valve", "Manifold in the utility room, loop 1", true, 205, 108, 80}, {"Living room", "Living room thermometer", "", "sensor", "Room thermometer", "1.5 m above the floor", true, 203, 118, 30},
		{"Kitchen", "Kitchen ceiling light", "", "light", "Dimmer module, 250 W", "Behind the switch by the hall", true, 80, 45, 28}, {"Kitchen", "Counter strip", "worktop light", "light", "LED strip driver, 24 V", "Above the wall units", true, 60, 70, 14}, {"Kitchen", "Coffee maker", "", "socket", "Switched socket, 16 A", "Left of the sink", false, 0, 20, 50},
		{"Hall", "Hall light", "", "light", "Relay module, 10 A", "Behind the switch by the stairs", true, 0, 45, 28}, {"Hall", "Front door", "", "lock", "Motor lock", "Front door, inside", true, 0, 80, 32}, {"Hall", "House alarm", "", "alarm", "Alarm panel", "Hall cupboard", false, 0, 16, 34},
		{"Study", "Desk lamp", "", "light", "Dimmer module, 250 W", "Socket ring, by the window", false, 60, 26, 30}, {"Study", "Study radiator", "", "heating", "Radiator valve", "Under the window", true, 190, 12, 55},
		{"Utility room", "Freezer", "", "socket", "Switched socket, 16 A", "Behind the freezer", true, 0, 25, 40},
		{"Garage", "Garage door", "", "garage", "Garage door drive", "Ceiling, middle", false, 0, 70, 32}, {"Garage", "Garage light", "", "light", "Relay module, 10 A", "Ceiling", false, 0, 25, 30},
		{"Main bedroom", "Bedroom ceiling light", "", "light", "Dimmer module, 250 W", "Behind the switch by the door", false, 40, 60, 40}, {"Main bedroom", "Bedside lamps", "", "light", "Dimmer module, 250 W", "Socket rings on both sides", false, 25, 20, 40}, {"Main bedroom", "Bedroom blind", "", "blind", "Blind motor, 10 Nm", "Box above the window", false, 100, 60, 14}, {"Main bedroom", "Bedroom radiator", "", "heating", "Radiator valve", "Under the window", true, 175, 100, 20},
		{"Bathroom", "Mirror light", "", "light", "LED strip driver, 24 V", "Behind the mirror", false, 80, 35, 18}, {"Bathroom", "Towel rail", "", "heating", "Radiator valve", "Right of the door", true, 220, 58, 34},
		{"Guest room", "Guest lamp", "", "light", "Dimmer module, 250 W", "By the bed", false, 50, 28, 40}, {"Guest room", "Guest radiator", "", "heating", "Radiator valve", "Under the window", true, 185, 80, 20}, {"Landing", "Landing light", "", "light", "Relay module, 10 A", "Behind the switch upstairs", false, 0, 60, 18},
	}}

var tannery = plan{"Apartment 5, Tannery Court", "Tannery Court 5, Elmsworth", "Europe/London", "commission",
	[]Row{rm("Fourth floor", "Living room", "", 0, 0, 14, 9), rm("Fourth floor", "Kitchen", "", 14, 0, 7, 6), rm("Fourth floor", "Bedroom", "", 0, 9, 9, 8), rm("Fourth floor", "Hall", "", 9, 9, 5, 8), rm("Fourth floor", "Bathroom", "", 14, 6, 7, 6)},
	[]dev{
		{"Living room", "Track lights", "", "light", "Dimmer module, 250 W", "Behind the switch by the hall", true, 70, 60, 40}, {"Living room", "River blinds", "", "blind", "Blind motor, 10 Nm", "Box above the window", false, 100, 60, 14}, {"Living room", "Living room heating", "", "heating", "Floor heating valve", "Manifold in the hall", true, 200, 110, 70},
		{"Kitchen", "Kitchen lights", "", "light", "Dimmer module, 250 W", "Behind the switch", true, 90, 35, 30}, {"Hall", "Hall lamp", "", "light", "Relay module, 10 A", "Ceiling", true, 0, 25, 30}, {"Hall", "Apartment door", "", "lock", "Motor lock", "Inside", true, 0, 25, 68}, {"Bedroom", "Bedroom lights", "", "light", "Dimmer module, 250 W", "Behind the switch", false, 40, 45, 40}, {"Bathroom", "Bathroom thermometer", "", "sensor", "Room thermometer", "Beside the door", true, 214, 35, 30},
	}}

var barn = plan{"Barn at Low Meadow", "Low Meadow Farm, Haddon", "Europe/London", "plan",
	[]Row{rm("Barn", "Great room", "", 0, 0, 20, 10), rm("Barn", "Kitchen", "", 20, 0, 8, 10), rm("Barn", "Workshop", "", 0, 10, 14, 8)},
	[]dev{{"Great room", "Beam lights", "", "light", "Dimmer module, 250 W", "On the third beam", false, 60, 100, 45}, {"Kitchen", "Island lights", "", "light", "Dimmer module, 250 W", "Above the island", false, 60, 40, 45}, {"Workshop", "Workshop lights", "", "light", "Relay module, 10 A", "Ceiling", false, 0, 70, 40}}}

var osei = plan{"Villa Osei", "3 Orchard Rise, Elmsworth", "Europe/London", "handed",
	[]Row{rm("Ground floor", "Salon", "", 0, 0, 14, 10), rm("Ground floor", "Kitchen", "", 14, 0, 8, 10)},
	[]dev{{"Salon", "Salon lights", "", "light", "Dimmer module, 250 W", "Behind the double switch", false, 60, 70, 45}, {"Salon", "Terrace door", "", "lock", "Motor lock", "Terrace side", true, 0, 40, 90}, {"Kitchen", "Kitchen lights", "", "light", "Dimmer module, 250 W", "Behind the switch", false, 80, 40, 45}}}

var mill = plan{"Mill Cottage", "Mill Road 2, Haddon", "Europe/London", "living",
	[]Row{rm("Ground floor", "Parlour", "", 0, 0, 12, 9), rm("Ground floor", "Kitchen", "", 12, 0, 8, 9), rm("Attic", "Bedroom", "", 0, 0, 14, 8)},
	[]dev{{"Parlour", "Parlour lamps", "", "light", "Dimmer module, 250 W", "Behind the switch", true, 55, 60, 40}, {"Parlour", "Parlour heating", "", "heating", "Radiator valve", "Under the window", true, 200, 20, 70}, {"Kitchen", "Kitchen light", "", "light", "Relay module, 10 A", "Ceiling", true, 0, 40, 40}, {"Kitchen", "Back door", "", "lock", "Motor lock", "Garden side", true, 0, 66, 70}, {"Bedroom", "Bed lamp", "", "light", "Dimmer module, 250 W", "By the bed", false, 30, 40, 40}}}

var typeList = []Row{
	{"name": "Dimmer module, 250 W", "kind": "light", "care": "Works with dimmable lamps up to 250 watts for one switch. If a lamp hums or flickers, change it for one from the list your installer left in the drawer.", "check_months": 0, "notes": "Needs a neutral wire. Minimum load 3 W."},
	{"name": "LED strip driver, 24 V", "kind": "light", "care": "Do not cover the driver. It needs air to stay cool.", "check_months": 0, "notes": "Keep the low-voltage side under 5 m."},
	{"name": "Relay module, 10 A", "kind": "light", "care": "", "check_months": 0, "notes": "On and off only."},
	{"name": "Switched socket, 16 A", "kind": "socket", "care": "Not for heaters or anything that must not start by itself.", "check_months": 24, "notes": ""},
	{"name": "Blind motor, 10 Nm", "kind": "blind", "care": "Keep the rails free of leaves. Do not run the blind when there is ice on it.", "check_months": 24, "notes": "Learn the end positions again after every repair."},
	{"name": "Floor heating valve", "kind": "heating", "care": "Floor heating is slow. Give a change two or three hours before you change it again.", "check_months": 12, "notes": "Exercise the valves before the season."},
	{"name": "Radiator valve", "kind": "heating", "care": "Keep curtains away from the valve, or it measures the wrong temperature. New batteries once a year.", "check_months": 12, "notes": "2 × AA"},
	{"name": "Motor lock", "kind": "lock", "care": "The door always opens by hand from the inside, and with the key. Never paint over the lock.", "check_months": 12, "notes": "Check the escape function on every visit."},
	{"name": "Garage door drive", "kind": "garage", "care": "Look at the door while it moves. Test once a month whether it turns back when you hold it.", "check_months": 12, "notes": "Measure the closing force on every visit and write it down."},
	{"name": "Alarm panel", "kind": "alarm", "care": "Tell your neighbours who comes when the siren sounds. The battery lasts about four years.", "check_months": 12, "notes": ""},
	{"name": "Room thermometer", "kind": "sensor", "care": "", "check_months": 0, "notes": "Away from sun and draught."},
}

func (s *service) put(db store, ws, uid int64, p plan) (int64, map[string]int64, error) {
	now := platform.Now()
	h := Row{"workspace_id": ws, "name": p.name, "address": p.address, "zone": p.zone, "stage": p.stage, "created_by": uid, "created_at": now - 200*86400}
	if p.stage == "living" {
		h["handed_at"], h["lived_at"] = now-120*86400, now-119*86400
	}
	if p.stage == "handed" {
		h["handed_at"] = now - 86400
	}
	id, err := db.Insert("homes", h)
	if err != nil {
		return 0, nil, err
	}
	rooms, devs := map[string]int64{}, map[string]int64{}
	for _, r := range p.rooms {
		x := Row{"home_id": id}
		for k, v := range r {
			x[k] = v
		}
		if rooms[r.S("name")], err = db.Insert("rooms", x); err != nil {
			return 0, nil, err
		}
	}
	for i, d := range p.devs {
		x := Row{"home_id": id, "room_id": rooms[d.room], "type_id": db.Int("SELECT id FROM types WHERE workspace_id=? AND name=?", ws, d.typ), "name": d.name, "aka": d.aka, "kind": d.kind, "place": d.place, "is_on": bit(d.on), "level": d.level, "px": d.px, "py": d.py, "seen_at": now - 60,
			"dims": bit(d.kind == "light" && !strings.HasPrefix(d.typ, "Relay")), "apart": bit(d.name == "Freezer"), "serial": fmt.Sprintf("LX-%04d-%03d", 4100+id*37, 11+i*7), "wiring": fmt.Sprintf("Circuit %d, breaker B%d in the distribution board.", 2+i%7, 10+6*(i%2))}
		if p.stage != "plan" {
			x["installed"] = time.Now().AddDate(0, 0, -140).Format("2006-01-02")
			x["warranty"] = time.Now().AddDate(2, 0, -140+i).Format("2006-01-02")
		}
		if d.kind == "heating" {
			x["lo"], x["hi"] = 150, 230
			if d.name == "Towel rail" {
				x["hi"] = 260
			}
		}
		if devs[d.name], err = db.Insert("devices", x); err != nil {
			return 0, nil, err
		}
	}
	return id, devs, nil
}

var measured = map[string]int64{"answer": 3100, "load": 480, "low": 80, "earth": 3, "travel": 240, "stop": 1, "rise": 14, "inside": 1, "key": 1, "force": 1850, "siren": 960, "delay": 400, "compare": 2}

func (s *service) prove(db store, home, uid int64, skip ...string) error {
	ds, err := db.All("SELECT * FROM devices WHERE home_id=? ORDER BY id", home)
	if err != nil {
		return err
	}
	for i, d := range ds {
		if strings.Contains("|"+strings.Join(skip, "|")+"|", "|"+d.S("name")+"|") {
			continue
		}
		for _, st := range steps(d) {
			v := measured[st.Key]
			if !st.Yes {
				v += int64(i*7%5) * max(v/20, 1)
			}
			if _, err := db.Insert("proofs", Row{"home_id": home, "device_id": d.I("id"), "step": st.Key, "value": v, "result": "passed", "user_id": uid, "at": platform.Now() - 125*86400 + int64(i)*600}); err != nil {
				return err
			}
		}
	}
	return nil
}

type want struct {
	name  string
	on    bool
	level int64
	fixed bool
	lo    int64
	hi    int64
}

func (s *service) scene(db store, home int64, devs map[string]int64, name, text string, ws ...want) error {
	id, err := db.Insert("scenes", Row{"home_id": home, "name": name, "note": text, "by_company": 1})
	if err != nil {
		return err
	}
	for _, w := range ws {
		if _, err := db.Insert("scene_items", Row{"scene_id": id, "device_id": devs[w.name], "is_on": bit(w.on), "level": w.level, "fixed": bit(w.fixed), "lo": w.lo, "hi": w.hi}); err != nil {
			return err
		}
	}
	return nil
}

// starter gives a new company its first device types and an example home to look at.
func (s *service) starter(ws, owner int64) error {
	return s.tx(func(db store) error {
		if err := addTypes(db, ws, owner, typeList[:8]); err != nil {
			return err
		}
		_, _, err := s.put(db, ws, owner, plan{"Example apartment", "Delete it when you do not need it", "UTC", "plan", tannery.rooms, tannery.devs})
		return err
	})
}

func addTypes(db store, ws, owner int64, ts []Row) error {
	for _, t := range ts {
		x := Row{"workspace_id": ws, "created_by": owner, "created_at": platform.Now()}
		for k, v := range t {
			x[k] = v
		}
		if _, err := db.Insert("types", x); err != nil {
			return err
		}
	}
	return nil
}

// Seed fills the demo company. All names and addresses are invented.
func Seed(a *platform.App, ws, owner int64) error {
	s := &service{a: a}
	users := map[string]int64{}
	for _, u := range [][2]string{{"rosa", "Rosa Whitlock"}, {"tom", "Tom Whitlock"}, {"nina", "Nina Farrow"}, {"abena", "Abena Osei"}, {"george", "George Penn"}} {
		id, err := a.CreateUser(u[1], u[0]+"@demo.test", "demo-pass-2026", "user")
		if err != nil {
			return err
		}
		users[u[0]] = id
	}
	editor := a.DB.Int("SELECT id FROM users WHERE email='editor@demo.test'")
	now := platform.Now()
	return s.tx(func(db store) error {
		if err := db.Run("UPDATE workspaces SET name='Fernhill Home Systems' WHERE id=?", ws); err != nil {
			return err
		}
		if err := db.Run("INSERT INTO company(workspace_id,phone,email,hours,words) VALUES(?,?,?,?,?)", ws, "01632 960 114", "care@fernhill.example", "Monday to Friday, 8 to 17. For a door that does not close, at any hour.", "Thank you for letting us build in your home. This book tells you what is where, and what to do when something is not as it should be. If you are not sure, call us. We prefer ten calls to one bad evening."); err != nil {
			return err
		}
		if err := addTypes(db, ws, owner, typeList); err != nil {
			return err
		}
		for _, p := range []Row{{"name": "Dimmer module, 250 W", "number": "DM-250", "stock": 14, "low": 5, "shelf": "A2"}, {"name": "Relay module, 10 A", "number": "RM-10", "stock": 9, "low": 4, "shelf": "A2"}, {"name": "Battery AA, pack of 10", "number": "BA-10", "stock": 2, "low": 3, "shelf": "C1"}, {"name": "Blind motor, 10 Nm", "number": "BM-10", "stock": 1, "low": 1, "shelf": "D4"}, {"name": "Lock cylinder, 30/40", "number": "LC-3040", "stock": 6, "low": 2, "shelf": "B1"}, {"name": "LED strip driver, 24 V", "number": "LD-24", "stock": 7, "low": 3, "shelf": "A3"}} {
			p["workspace_id"], p["created_by"], p["created_at"] = ws, owner, now
			if _, err := db.Insert("parts", p); err != nil {
				return err
			}
		}
		// the house where people have lived for some months
		q, d, err := s.put(db, ws, owner, quarry)
		if err != nil {
			return err
		}
		if err := s.prove(db, q, editor, "Garage door"); err != nil {
			return err
		}
		for _, p := range []Row{{"step": "answer", "value": 4200, "result": "passed"}, {"step": "force", "value": 2100, "result": "passed"}, {"step": "stop", "value": 0, "result": "excepted", "reason": "The light beam was on order at the handover. The door only moves while somebody holds the button on the wall."}} {
			p["home_id"], p["device_id"], p["user_id"], p["at"] = q, d["Garage door"], owner, now-125*86400
			if _, err := db.Insert("proofs", p); err != nil {
				return err
			}
		}
		for _, r := range []Row{{"user_id": users["rosa"], "role": "head"}, {"user_id": users["tom"], "role": "resident"}, {"user_id": users["nina"], "role": "guest", "from_at": now - 2*86400, "until_at": now + 5*86400}} {
			r["home_id"], r["created_at"] = q, now-119*86400
			if r.S("role") == "guest" {
				r["created_at"] = now - 2*86400
				r["rooms"] = toJSON([]int64{db.Int("SELECT id FROM rooms WHERE home_id=? AND name='Guest room'", q), db.Int("SELECT id FROM rooms WHERE home_id=? AND name='Kitchen'", q)})
			}
			if _, err := db.Insert("residents", r); err != nil {
				return err
			}
		}
		for _, x := range []struct {
			name, text string
			ws         []want
		}{
			{"Evening", "Soft light downstairs, the garden stays outside.", []want{{"Ceiling light", true, 35, false, 10, 70}, {"Reading lamp", true, 60, false, 0, 0}, {"Garden blind", false, 0, false, 0, 0}, {"Kitchen ceiling light", true, 40, false, 0, 0}, {"Counter strip", true, 50, false, 0, 0}, {"Hall light", true, 0, false, 0, 0}, {"Floor heating", true, 210, false, 190, 220}}},
			{"Leaving", "Everything off, heating down, front door locked, alarm on.", []want{{"Ceiling light", false, 0, false, 0, 0}, {"Reading lamp", false, 0, false, 0, 0}, {"Kitchen ceiling light", false, 0, false, 0, 0}, {"Counter strip", false, 0, false, 0, 0}, {"Coffee maker", false, 0, true, 0, 0}, {"Hall light", false, 0, false, 0, 0}, {"Desk lamp", false, 0, false, 0, 0}, {"Floor heating", true, 170, false, 160, 190}, {"Front door", true, 0, true, 0, 0}, {"House alarm", true, 0, true, 0, 0}}},
			{"Good night", "Only the landing stays lit.", []want{{"Ceiling light", false, 0, false, 0, 0}, {"Reading lamp", false, 0, false, 0, 0}, {"Kitchen ceiling light", false, 0, false, 0, 0}, {"Counter strip", false, 0, false, 0, 0}, {"Hall light", false, 0, false, 0, 0}, {"Landing light", true, 0, false, 0, 0}, {"Bedside lamps", true, 20, false, 0, 0}, {"Bedroom blind", false, 0, false, 0, 0}}},
		} {
			if err := s.scene(db, q, d, x.name, x.text, x.ws...); err != nil {
				return err
			}
		}
		if err := s.past(db, q, d, users); err != nil {
			return err
		}
		f1, err := db.Insert("faults", Row{"home_id": q, "device_id": d["Bedroom blind"], "title": "Blind stops halfway in the morning", "status": "planned", "side": "home", "user_id": users["rosa"], "created_at": now - 3*86400})
		if err != nil {
			return err
		}
		f2, err := db.Insert("faults", Row{"home_id": q, "device_id": d["Study radiator"], "title": "Study stays cold", "status": "closed", "side": "home", "user_id": users["tom"], "created_at": now - 41*86400, "closed_at": now - 38*86400})
		if err != nil {
			return err
		}
		for _, n := range []Row{{"fault_id": f1, "side": "home", "user_id": users["rosa"], "body": "It goes up half a metre and then stops. The second try works.", "at": now - 3*86400}, {"fault_id": f1, "side": "company", "user_id": editor, "body": "Sounds like the upper end position. We bring a motor with us, in case it is more than that.", "at": now - 2*86400},
			{"fault_id": f2, "side": "home", "user_id": users["tom"], "body": "Set to 20, but it never gets warm.", "at": now - 41*86400}, {"fault_id": f2, "side": "company", "user_id": editor, "body": "The batteries in the valve were empty. Changed them.", "at": now - 38*86400}} {
			if _, err := db.Insert("fault_notes", n); err != nil {
				return err
			}
		}
		day := func(n int) string { return time.Now().AddDate(0, 0, n).Format("2006-01-02") }
		if _, err := db.Insert("visits", Row{"home_id": q, "day": day(4), "title": "Bedroom blind, and the light beam for the garage", "user_id": editor, "created_at": now - 2*86400}); err != nil {
			return err
		}
		v, err := db.Insert("visits", Row{"home_id": q, "day": day(-38), "title": "Study radiator", "status": "done", "report": "Changed the batteries in the valve and checked the other three. All rooms reach their temperature again.", "user_id": editor, "created_at": now - 40*86400, "done_at": now - 38*86400})
		if err != nil {
			return err
		}
		if _, err := db.Insert("visit_parts", Row{"visit_id": v, "part_id": db.Int("SELECT id FROM parts WHERE workspace_id=? AND number='BA-10'", ws), "part": "Battery AA, pack of 10", "qty": 1, "device_id": d["Study radiator"]}); err != nil {
			return err
		}
		if _, err := db.Insert("requests", Row{"home_id": q, "kind": "limits", "text": "Change the limits of “Guest radiator” from 15 °C to 23 °C into 12 °C to 23 °C.", "data": toJSON(Row{"device": d["Guest radiator"], "lo": 120, "hi": 230}), "user_id": editor, "created_at": now - 86400}); err != nil {
			return err
		}
		for i, l := range [][3]string{{"home", "Rosa Whitlock", "accepted the handover. From now on the company sees nothing of what happens here unless you open the door."}, {"home", "Tom Whitlock", "opened the door for 4 h, to look."}, {"company", "Elena Editor", "looked at the home."}, {"company", "Elena Editor", "finished the visit “Study radiator”."}, {"home", "Rosa Whitlock", "invited “Nina” as guest."}, {"company", "Elena Editor", "answered the fault “Blind stops halfway in the morning”."}} {
			if _, err := db.Insert("home_log", Row{"home_id": q, "side": l[0], "who": l[1], "text": l[2], "at": now - []int64{119, 40, 40, 38, 3, 2}[i]*86400 + int64(i)*300}); err != nil {
				return err
			}
		}
		// one where the residents have opened the door
		m, md, err := s.put(db, ws, owner, mill)
		if err != nil {
			return err
		}
		if err := s.prove(db, m, editor); err != nil {
			return err
		}
		if err := s.scene(db, m, md, "Evening", "", want{"Parlour lamps", true, 40, false, 0, 0}, want{"Kitchen light", false, 0, false, 0, 0}); err != nil {
			return err
		}
		if _, err := db.Insert("residents", Row{"home_id": m, "user_id": users["george"], "role": "head", "created_at": now - 119*86400}); err != nil {
			return err
		}
		if err := db.Run("UPDATE homes SET door_until=?,door_mode='switch',door_note='The parlour never gets warmer than 18. Please have a look.' WHERE id=?", now+20*3600, m); err != nil {
			return err
		}
		if err := s.log(db, m, "home", "George Penn", "opened the door for 24 h, to look and change."); err != nil {
			return err
		}
		if _, err := db.Insert("faults", Row{"home_id": m, "device_id": md["Parlour heating"], "title": "Parlour stays at 18 degrees", "side": "home", "user_id": users["george"], "created_at": now - 7200}); err != nil {
			return err
		}
		// one between the last test and the residents, one on the workbench, one on paper
		o, _, err := s.put(db, ws, owner, osei)
		if err != nil {
			return err
		}
		if err := s.prove(db, o, editor); err != nil {
			return err
		}
		if _, err := db.Insert("residents", Row{"home_id": o, "user_id": users["abena"], "role": "head", "created_at": now - 3600}); err != nil {
			return err
		}
		t, td, err := s.put(db, ws, owner, tannery)
		if err != nil {
			return err
		}
		if err := s.prove(db, t, editor, "River blinds", "Apartment door", "Bathroom thermometer"); err != nil {
			return err
		}
		if _, err := db.Insert("proofs", Row{"home_id": t, "device_id": td["River blinds"], "step": "travel", "value": 2100, "result": "failed", "user_id": editor, "at": now - 7200}); err != nil {
			return err
		}
		if err := s.scene(db, t, td, "Evening", "First draft.", want{"Track lights", true, 40, false, 10, 80}, want{"River blinds", false, 0, false, 0, 0}, want{"Hall lamp", true, 0, false, 0, 0}); err != nil {
			return err
		}
		if _, _, err := s.put(db, ws, owner, barn); err != nil {
			return err
		}
		return posts(db)
	})
}

// past writes the last days of the demo house, with yesterday evening as it should be remembered.
func (s *service) past(db store, home int64, d map[string]int64, users map[string]int64) error {
	z, _ := time.LoadLocation("Europe/London")
	n := time.Now().In(z)
	at := func(days, h, m int) int64 { return time.Date(n.Year(), n.Month(), n.Day()-days, h, m, 0, 0, z).Unix() }
	begin := map[string]speak.State{}
	for _, x := range quarry.devs {
		begin[x.name] = speak.State{On: x.on, Level: x.level}
		on := x.on && x.kind != "light"
		if _, err := db.Insert("states", Row{"home_id": home, "device_id": d[x.name], "is_on": bit(on), "level": x.level, "at": at(5, 7, 0)}); err != nil {
			return err
		}
		begin[x.name] = speak.State{On: on, Level: x.level}
	}
	type step struct {
		days, h, m       int
		who, source, txt string
		ws               []want
	}
	final := []want{}
	for _, x := range quarry.devs { // the present: as the plan of the demo says
		if x.kind != "sensor" {
			final = append(final, want{name: x.name, on: x.on, level: x.level})
		}
	}
	for _, st := range []step{
		{2, 7, 10, "tom", "page", "", []want{{name: "Coffee maker", on: true}, {name: "Kitchen ceiling light", on: true, level: 90}}},
		{2, 8, 20, "rosa", "scene", "Leaving", []want{{name: "Coffee maker"}, {name: "Kitchen ceiling light", level: 90}, {name: "Floor heating", on: true, level: 170}, {name: "House alarm", on: true}}},
		{2, 17, 40, "tom", "page", "", []want{{name: "House alarm"}, {name: "Hall light", on: true}}},
		{1, 7, 15, "tom", "sentence", "coffee maker on and the counter strip to 80 percent", []want{{name: "Coffee maker", on: true}, {name: "Counter strip", on: true, level: 80}}},
		{1, 9, 5, "rosa", "sentence", "everything off except the hall", []want{{name: "Coffee maker"}, {name: "Counter strip", level: 80}}},
		{1, 18, 30, "rosa", "scene", "Evening", []want{{name: "Ceiling light", on: true, level: 35}, {name: "Reading lamp", on: true, level: 60}, {name: "Garden blind", level: 0}, {name: "Kitchen ceiling light", on: true, level: 40}, {name: "Counter strip", on: true, level: 50}, {name: "Floor heating", on: true, level: 210}}},
		{1, 19, 45, "tom", "sentence", "a bit darker in the living room", []want{{name: "Ceiling light", on: true, level: 20}, {name: "Reading lamp", on: true, level: 45}}},
		{0, 0, 0, "rosa", "page", "", final},
	} {
		t := at(st.days, st.h, st.m)
		if st.days == 0 {
			t = platform.Now() - 600
		}
		changed := []want{}
		for _, w := range st.ws {
			if begin[w.name] != (speak.State{On: w.on, Level: w.level}) {
				changed = append(changed, w)
			}
		}
		if len(changed) == 0 {
			continue
		}
		name := map[string]string{"rosa": "Rosa Whitlock", "tom": "Tom Whitlock"}[st.who]
		id := int64(0)
		var err error
		if st.days > 0 {
			if id, err = db.Insert("actions", Row{"home_id": home, "user_id": users[st.who], "who": name, "source": st.source, "text": st.txt, "at": t}); err != nil {
				return err
			}
		}
		for _, w := range changed {
			b := begin[w.name]
			begin[w.name] = speak.State{On: w.on, Level: w.level}
			if id > 0 {
				if _, err := db.Insert("action_items", Row{"action_id": id, "device_id": d[w.name], "b_on": bit(b.On), "b_level": b.Level, "a_on": bit(w.on), "a_level": w.level}); err != nil {
					return err
				}
				if _, err := db.Insert("commands", Row{"home_id": home, "device_id": d[w.name], "action_id": id, "is_on": bit(w.on), "level": w.level, "status": "done", "created_ms": t * 1000, "expires_at": t + life, "done_ms": t*1000 + 310}); err != nil {
					return err
				}
			}
			if _, err := db.Insert("states", Row{"home_id": home, "device_id": d[w.name], "is_on": bit(w.on), "level": w.level, "at": t, "action_id": id}); err != nil {
				return err
			}
		}
	}
	return nil
}

func posts(db store) error {
	for _, p := range []Row{
		{"slug": "what-belongs-in-a-handover-book", "title": "What belongs in a handover book", "summary": "Write it for a Sunday in two years, when the hall stays dark.", "body": `On the day of the handover everybody is happy and nobody reads. The book is for a Sunday in two years, when the hall stays dark and the person who planned it has moved to another firm.

So write it for that Sunday. Say where the distribution board is before you say what is in it. Give every device the name that the family uses, not the name on the invoice. If they call it the reading lamp, it is the reading lamp on the plan, on the breaker and in the sentences they speak.

Write down what you measured, with the day and the name of the person who measured it. A closing force of 185 newtons means little to the family, but it means a lot to the next technician, who can see at once whether the door has become stiffer.

Be open about what is not finished. A light beam that arrives next week belongs in the book, with one line about how to live with it until then. People forgive a missing part. They do not forgive finding out by themselves.

Then print it. A phone is a good place for many things, but not for the page that explains what to do when nothing works.`},
		{"slug": "after-the-handover-you-are-a-guest", "title": "After the handover you are a guest", "summary": "Why the company sees nothing of what happens in a home, until somebody opens the door.", "body": `During the works the house is a building site. You switch lights to test them, open blinds to look at the rails and leave the heating on overnight. That is your job.

One evening the family moves in, and the same button means something else. Now it is their light. When it goes off at eleven you know when they sleep, and when the alarm is on for two weeks you know that they are away. Nobody asked you to know that.

That is why Lintel closes the door at that moment. The company keeps the plan, the notes, the faults and the visits, because it needs them for its work. What is on, what was said and what happened yesterday stays with the people who live there.

If something breaks, they can open the door for an hour, four hours or a day. They choose whether you may only look or also change something. Afterwards they can read what you did. Locks and alarms stay closed to you even then.

It takes a little longer than having a key to everything. Our experience with keys to everything is that somebody finally loses one.`},
	} {
		if db.Int("SELECT COUNT(*) FROM posts WHERE slug=?", p.S("slug")) > 0 {
			continue
		}
		p["published"], p["created_at"] = 1, platform.Now()-5*86400
		if _, err := db.Insert("posts", p); err != nil {
			return err
		}
	}
	return nil
}
