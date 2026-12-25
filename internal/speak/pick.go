package speak

import (
	"fmt"
	"slices"
	"strings"
)

func (h *House) inRooms(t target) func(int64) bool {
	return func(room int64) bool {
		if len(t.rooms) == 0 && len(t.floors) == 0 {
			return true
		}
		if slices.Contains(t.rooms, room) {
			return true
		}
		for _, r := range h.Rooms {
			if r.ID == room && r.Floor != "" && slices.Contains(t.floors, r.Floor) {
				return true
			}
		}
		return false
	}
}

// usual lists the kinds a wish is about when none is named.
func (c clause) usual() []string {
	switch c.do {
	case "off":
		return []string{"light", "socket"}
	case "on", "brighter", "darker":
		return []string{"light"}
	case "warmer", "cooler":
		return []string{"heating"}
	case "open", "close", "up", "down":
		return []string{"blind"}
	case "lock", "unlock":
		return []string{"lock"}
	case "arm", "disarm":
		return []string{"alarm"}
	case "set":
		if c.unit == "°" {
			return []string{"heating"}
		}
		if c.unit == "%" {
			return []string{"light"}
		}
	case "then":
		return []string{"light", "socket", "blind", "heating"}
	}
	return nil
}

// fits reports whether a device can do what the wish asks for.
func (c clause) fits(d Device) bool {
	switch c.do {
	case "on", "off":
		return d.Kind == "light" || d.Kind == "socket"
	case "brighter", "darker":
		return d.Kind == "light" && d.Dims
	case "warmer", "cooler":
		return d.Kind == "heating"
	case "up", "down":
		return d.Kind == "blind" || d.Kind == "heating" || d.Kind == "light" && d.Dims
	case "open", "close":
		return d.Kind == "blind" || d.Kind == "garage"
	case "lock", "unlock":
		return d.Kind == "lock"
	case "arm", "disarm":
		return d.Kind == "alarm"
	case "set":
		return (d.Kind == "light" && d.Dims || d.Kind == "blind") && c.unit != "°" || d.Kind == "heating" && c.unit != "%"
	case "then":
		return d.Kind != "sensor" && !Sensitive(d.Kind)
	}
	return false
}

// pick finds the devices of a wish.
func (h *House) pick(c clause) ([]Device, *Result) {
	ts := c.targets
	if len(ts) == 0 {
		ts = []target{{}}
	}
	// "the kitchen and hall lights": the kind belongs to both rooms
	shared := []string{}
	for _, t := range ts {
		shared = append(shared, t.kinds...)
	}
	picked := []Device{}
	for _, t := range ts {
		if len(t.kinds) == 0 && len(t.devices) == 0 && len(t.rooms)+len(t.floors) > 0 {
			t.kinds = shared
		}
		ds, q := h.group(c, t)
		if q != nil {
			return nil, q
		}
		for _, d := range ds {
			if !slices.ContainsFunc(picked, func(x Device) bool { return x.ID == d.ID }) {
				picked = append(picked, d)
			}
		}
	}
	for _, t := range c.but {
		in := h.inRooms(t)
		picked = slices.DeleteFunc(picked, func(d Device) bool {
			if len(t.devices) > 0 {
				return slices.Contains(t.devices, d.ID) && in(d.Room)
			}
			return in(d.Room) && (len(t.kinds) == 0 || slices.Contains(t.kinds, d.Kind))
		})
	}
	return picked, nil
}

func (h *House) group(c clause, t target) ([]Device, *Result) {
	fail := func(q string, choices ...string) ([]Device, *Result) { r := ask(q, choices...); return nil, &r }
	in := h.inRooms(t)
	if len(t.devices) > 0 {
		out := []Device{}
		for _, id := range t.devices {
			if d := h.device(id); d != nil && in(d.Room) {
				out = append(out, *d)
			}
		}
		if len(out) == 0 {
			return fail("There is no “" + strings.Join(t.said, " ") + "” in that place.")
		}
		// one name that fits several devices
		if c.do == "open" {
			for _, d := range out {
				if d.Kind == "lock" {
					return fail("“"+d.Names[0]+"” is a lock. Shall it be unlocked?", "unlock "+d.Names[0])
				}
			}
		}
		able := slices.DeleteFunc(slices.Clone(out), func(d Device) bool { return !c.fits(d) })
		if len(able) == 0 {
			return fail("“" + out[0].Names[0] + "” cannot do that.")
		}
		byName := map[string][]Device{}
		for _, d := range able {
			for _, n := range d.Names {
				k := strings.Join(Fold(n), " ")
				byName[k] = append(byName[k], d)
			}
		}
		for _, said := range t.said {
			ds := byName[said]
			if len(ds) < 2 || t.all {
				continue
			}
			if here := slices.DeleteFunc(slices.Clone(ds), func(d Device) bool { return d.Room != h.Here }); len(here) == 1 {
				able = slices.DeleteFunc(able, func(d Device) bool {
					return slices.ContainsFunc(ds, func(x Device) bool { return x.ID == d.ID }) && d.ID != here[0].ID
				})
				continue
			}
			cs := []string{}
			for _, d := range ds {
				cs = append(cs, c.say(said+" in the "+h.room(d.Room)))
			}
			return fail(fmt.Sprintf("There are %d devices with the name “%s”. Which one?", len(ds), said), cs...)
		}
		return able, nil
	}
	ks := t.kinds
	if len(ks) == 0 {
		if ks = c.usual(); ks == nil {
			return fail("I read a number, but not what it is for. Percent or degrees?")
		}
		if (c.do == "up" || c.do == "down") && len(t.rooms)+len(t.floors) == 0 && !t.all {
			return fail("What should go " + c.do + "? The blinds, the lights or the heating?")
		}
	}
	named := slices.ContainsFunc(ks, Sensitive)
	out := []Device{}
	for _, d := range h.Devices {
		if slices.Contains(ks, d.Kind) && in(d.Room) && c.fits(d) && (!d.Apart || d.Kind == "heating") {
			out = append(out, d)
		}
	}
	// a device that needs a second yes is never one of many
	if named || slices.ContainsFunc(out, func(d Device) bool { return Sensitive(d.Kind) }) {
		if len(out) > 1 && c.do != "lock" {
			cs := []string{}
			for _, d := range out {
				cs = append(cs, c.say(h.full(d)))
			}
			return fail("Which one? This works for one at a time.", cs...)
		}
		return out, nil
	}
	if len(t.rooms)+len(t.floors) > 0 || t.all || len(out) < 2 || c.do == "then" {
		return out, nil
	}
	if h.Here > 0 {
		if here := slices.DeleteFunc(slices.Clone(out), func(d Device) bool { return d.Room != h.Here }); len(here) > 0 {
			return here, nil
		}
	}
	kind := plain[ks[0]]
	if ks[0] != "heating" {
		kind += "s"
	}
	cs, seen := []string{}, map[int64]bool{}
	for _, d := range out {
		if !seen[d.Room] {
			seen[d.Room] = true
			if len(cs) < 7 {
				cs = append(cs, c.say(kind+" in the "+h.room(d.Room)))
			}
		}
	}
	if len(seen) == 1 {
		return out, nil
	}
	return fail("Where? There are "+kind+" in "+fmt.Sprint(len(seen))+" rooms.", append(cs, c.say("all "+kind))...)
}

// say writes a wish with a clear place, as an answer to choose from.
func (c clause) say(what string) string {
	n := strings.TrimSuffix(fmt.Sprintf("%.1f", c.num), ".0")
	size := map[int]string{-1: "a bit ", 1: "much "}[c.size]
	switch c.do {
	case "set":
		return "set the " + what + " to " + n + map[string]string{"%": " percent", "°": " degrees"}[c.unit]
	case "on", "off":
		return "turn " + c.do + " the " + what
	case "open", "close", "lock", "unlock", "arm", "disarm":
		return c.do + " the " + what
	}
	if c.hasNum {
		size = ""
		what += " by " + n
	}
	return "make the " + what + " " + size + c.do
}

func between(lo, v, hi int64) int64 { return max(lo, min(v, hi)) }

// next is the state a device shall have.
func (h *House) next(c clause, d Device) (State, string, *Result) {
	st, note := d.State, ""
	fail := func(q string, choices ...string) (State, string, *Result) { r := ask(q, choices...); return st, "", &r }
	lo, hi := d.Lo, d.Hi
	if hi == 0 {
		lo, hi = 1, 100
		if d.Kind == "blind" {
			lo = 0
		}
	}
	limit := func(v int64) int64 {
		x := between(lo, v, hi)
		if x != v {
			note = "“" + d.Names[0] + "” stays between " + Amount(d.Kind, lo) + " and " + Amount(d.Kind, hi) + "."
		}
		return x
	}
	step := map[int]int64{-1: 15, 0: 25, 1: 40}[c.size]
	if d.Kind == "heating" {
		step = map[int]int64{-1: 5, 0: 10, 1: 20}[c.size]
	}
	if c.hasNum && c.by {
		step = int64(c.num)
		if d.Kind == "heating" {
			step = int64(c.num*10 + .5)
		}
	}
	switch c.do {
	case "on":
		st.On = true
		if d.Dims {
			st.Level = between(lo, max(st.Level, 1), hi)
		}
	case "off":
		st.On = false
	case "lock", "arm":
		st.On = true
	case "unlock", "disarm":
		st.On = false
	case "open":
		st.On = d.Kind == "garage" || st.On
		if d.Kind == "blind" {
			st.Level = limit(100)
		}
	case "close":
		if d.Kind == "garage" {
			st.On = false
		} else {
			st.Level = limit(0)
		}
	case "warmer":
		st.Level = limit(st.Level + step)
	case "cooler":
		st.Level = limit(st.Level - step)
	case "up", "down", "brighter", "darker":
		plus := c.do == "up" || c.do == "brighter"
		switch d.Kind {
		case "blind":
			st.Level = 0
			if plus {
				st.Level = 100
			}
			if c.hasNum && c.by {
				st.Level = d.Level + step
				if !plus {
					st.Level = d.Level - step
				}
				st.Level = between(0, st.Level, 100)
			}
			st.Level = limit(st.Level)
		case "heating":
			if !plus {
				step = -step
			}
			st.Level = limit(st.Level + step)
		default:
			if !d.On {
				if plus {
					st.On, st.Level = true, between(lo, step, hi)
				}
				break // darker than off is off
			}
			if !plus {
				step = -step
			}
			st.Level = limit(st.Level + step)
		}
	case "set":
		if d.Kind == "heating" {
			st.Level = limit(int64(c.num*10 + .5))
			if c.num < 0 {
				st.Level = limit(int64(c.num * 10))
			}
			break
		}
		if c.num < 0 || c.num > 100 {
			return fail(fmt.Sprintf("%g percent does not exist. Please say a number from 0 to 100.", c.num))
		}
		if d.Kind == "blind" {
			st.Level = limit(int64(c.num))
			break
		}
		if c.num < 1 {
			st.On = false
			break
		}
		if c.unit == "" && c.num < 13 && c.loose {
			return fail(fmt.Sprintf("Do you mean %g percent? This page has no timers.", c.num), c.sayPercent(h.full(d)))
		}
		st.On, st.Level = true, limit(int64(c.num))
	case "then":
		if h.Then == nil {
			return fail("Nothing is kept about earlier days in this home.")
		}
		old, ok := h.Then(c.at)
		if !ok {
			return fail("Nothing is known about " + c.atSaid + ". The history does not go back that far.")
		}
		if x, known := old[d.ID]; known {
			st = x
			if d.Kind == "heating" || d.Kind == "blind" || d.Dims {
				st.Level = limit(st.Level)
			}
		}
	}
	return st, note, nil
}

// full names a device so that no other one fits.
func (h *House) full(d Device) string {
	if d.Room > 0 && slices.ContainsFunc(h.Devices, func(x Device) bool {
		return x.ID != d.ID && strings.EqualFold(x.Names[0], d.Names[0])
	}) {
		return d.Names[0] + " in the " + h.room(d.Room)
	}
	return d.Names[0]
}

func (c clause) sayPercent(n string) string {
	c.unit = "%"
	return c.say(n)
}

// Amount writes a level for people.
func Amount(kind string, v int64) string {
	if kind == "heating" || kind == "sensor" {
		return strings.TrimSuffix(fmt.Sprintf("%d.%d", v/10, max(v, -v)%10), ".0") + " °C"
	}
	return fmt.Sprintf("%d %%", v)
}

// Say writes a state for people.
func Say(kind string, dims bool, s State) string {
	switch kind {
	case "light":
		if !s.On {
			return "off"
		}
		if dims {
			return Amount(kind, s.Level)
		}
		return "on"
	case "socket":
		return map[bool]string{true: "on", false: "off"}[s.On]
	case "blind":
		return map[int64]string{0: "closed", 100: "open"}[s.Level] + map[bool]string{true: "", false: Amount(kind, s.Level) + " open"}[s.Level == 0 || s.Level == 100]
	case "heating", "sensor":
		return Amount(kind, s.Level)
	case "lock":
		return map[bool]string{true: "locked", false: "unlocked"}[s.On]
	case "garage":
		return map[bool]string{true: "open", false: "closed"}[s.On]
	case "alarm":
		return map[bool]string{true: "armed", false: "not armed"}[s.On]
	}
	return ""
}

// answer replies to a question about the present.
func (h *House) answer(ws []word) Result {
	t, wantOn := target{}, false
	for _, w := range ws {
		switch {
		case w.ref != nil && len(w.ref.rooms) > 0:
			t.rooms = append(t.rooms, w.ref.rooms...)
		case w.ref != nil && w.ref.floor != "":
			t.floors = append(t.floors, w.ref.floor)
		case w.ref != nil:
			t.devices = append(t.devices, w.ref.devices...)
		case kinds[w.text] != "":
			t.kinds = append(t.kinds, kinds[w.text])
		case w.text == "on":
			wantOn = true
		}
	}
	in, out := h.inRooms(t), []string{}
	for _, d := range h.Devices {
		if d.Kind == "sensor" || !in(d.Room) || len(t.devices) > 0 && !slices.Contains(t.devices, d.ID) || len(t.kinds) > 0 && !slices.Contains(t.kinds, d.Kind) {
			continue
		}
		if len(t.devices) == 0 && len(t.kinds) == 0 && (d.Kind != "light" && d.Kind != "socket" || !d.On) {
			continue
		}
		if wantOn && len(t.devices) == 0 && !d.On {
			continue
		}
		out = append(out, d.Names[0]+" ("+h.room(d.Room)+"): "+Say(d.Kind, d.Dims, d.State))
	}
	if len(out) == 0 {
		return Result{Answer: "Nothing there is on."}
	}
	if len(out) > 12 {
		out = append(out[:12], fmt.Sprintf("and %d more", len(out)-12))
	}
	return Result{Answer: strings.Join(out, "; ") + "."}
}
