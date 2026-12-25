// Package speak turns a sentence into a proposal: which device shall have which state.
// It works with fixed rules and the names of one home. It never guesses: when a word
// is unknown or a name fits twice, the result is a question.
package speak

import (
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode"
)

// State is what a device does. The meaning of the numbers depends on the kind:
// lights 1 to 100 percent, blinds 0 (closed) to 100 (open), heating in tenths of a degree.
// On means locked for a lock, open for a garage door and armed for an alarm.
type State struct {
	On    bool
	Level int64
}

// Device is one thing in the home that the person may use.
type Device struct {
	ID, Room int64
	Names    []string // the first is the name on the page, the others are other words for it
	Kind     string
	Dims     bool // a light with a brightness
	Apart    bool // only reacts to its own name, never to "everything"
	Lo, Hi   int64
	State
}

// Room is a place with devices.
type Room struct {
	ID    int64
	Names []string
	Floor string
}

// Scene is a named set of states.
type Scene struct {
	ID    int64
	Names []string
}

// House is everything a sentence can be about.
type House struct {
	Rooms   []Room
	Devices []Device
	Scenes  []Scene
	Here    int64                                               // the room of the person, 0 when unknown
	Now     time.Time                                           // in the time zone of the home
	Then    func(t time.Time) (states map[int64]State, ok bool) // the states at an earlier moment
}

// Want is the wish for one device.
type Want struct {
	Device int64
	State
}

// Result is what a sentence means. At most one of Wants, Scene, Undo, Question and Answer matters.
type Result struct {
	Wants    []Want
	Scene    int64
	Undo     bool
	Question string
	Choices  []string // sentences that would be clear
	Answer   string
	Notes    []string
	Unknown  bool // the question is about words the rules do not know
}

// Sensitive reports whether a kind of device needs a second yes.
func Sensitive(kind string) bool { return kind == "lock" || kind == "garage" || kind == "alarm" }

type word struct {
	text string
	num  float64
	isN  bool
	ref  *ref // a name of this home
}

type ref struct {
	rooms, devices, scenes []int64
	floor                  string
}

// Fold brings a text to the form in which words are compared.
func Fold(s string) []string {
	out, cur := []string{}, strings.Builder{}
	flush := func() {
		if cur.Len() > 0 {
			out = append(out, strings.TrimSuffix(cur.String(), "."))
			cur.Reset()
		}
	}
	rs := []rune(s)
	for i, r := range rs {
		digit := func(k int) bool { return k >= 0 && k < len(rs) && rs[k] >= '0' && rs[k] <= '9' }
		switch {
		case unicode.IsLetter(r) || unicode.IsMark(r) || unicode.IsDigit(r):
			if unicode.IsLetter(r) && digit(i-1) || unicode.IsDigit(r) && i > 0 && unicode.IsLetter(rs[i-1]) && cur.Len() > 0 && numeric(cur.String()) {
				flush() // 20c is a number and a unit
			}
			if r == 'İ' {
				r = 'i'
			}
			cur.WriteRune(unicode.ToLower(r))
		case (r == '.' || r == ',') && digit(i-1) && digit(i+1):
			cur.WriteRune('.')
		case r == ':' && digit(i-1) && digit(i+1):
			cur.WriteRune(':')
		case r == '\'' || r == '’' || r == '`':
		case r == '%':
			flush()
			out = append(out, "percent")
		case r == '°':
			flush()
			out = append(out, "degrees")
		case r == ',' || r == ';' || r == '&' || r == '+':
			flush()
			out = append(out, "and")
		case r == '-' && !digit(i+1), unicode.IsSpace(r):
			flush()
		case r == '-':
			flush()
			if i == 0 || unicode.IsSpace(rs[i-1]) {
				out = append(out, "minus")
			}
		default:
			flush()
		}
	}
	flush()
	return slices.DeleteFunc(out, func(s string) bool { return s == "" })
}

var parts = map[string]int{"morning": 8, "noon": 12, "afternoon": 15, "evening": 20, "night": 22}

func isClock(s string) bool {
	_, err := time.Parse("15:04", s)
	return err == nil && strings.Contains(s, ":")
}

func numeric(s string) bool { _, err := strconv.ParseFloat(s, 64); return err == nil }

func set(s string) map[string]bool {
	m := map[string]bool{}
	for _, w := range strings.Fields(s) {
		m[w] = true
	}
	return m
}

var (
	fillers = set(`please could can would will you we i the a an my our your this that these those is it its hey now just want like to be make set put turn switch have get go in at of for
		from there here little bit some more level brightness position temperature value everyone thanks thank ok okay let lets me us so with into onto need should again hello hi also too by run start activate do mode scene time room rooms floor`)
	kinds = map[string]string{"light": "light", "lights": "light", "lamp": "light", "lamps": "light", "lighting": "light", "bulb": "light", "bulbs": "light",
		"blind": "blind", "blinds": "blind", "shade": "blind", "shades": "blind", "shutter": "blind", "shutters": "blind", "curtain": "blind", "curtains": "blind",
		"heating": "heating", "heat": "heating", "heater": "heating", "heaters": "heating", "radiator": "heating", "radiators": "heating", "thermostat": "heating", "thermostats": "heating",
		"socket": "socket", "sockets": "socket", "plug": "socket", "plugs": "socket", "outlet": "socket", "outlets": "socket",
		"lock": "lock", "locks": "lock", "garage": "garage", "alarm": "alarm"}
	plain = map[string]string{"light": "light", "blind": "blind", "heating": "heating", "socket": "socket", "lock": "lock", "garage": "garage door", "alarm": "alarm"}
	acts  = set(`on off out dark brighter lighter darker dimmer dim warmer hotter cooler colder up down open close closed shut raise lower half full fully maximum max minimum min lock unlock arm disarm locked unlocked armed disarmed`)
	later = set(`tomorrow later when if every until unless whenever daily weekdays minute minutes hour hours second seconds sunset sunrise after before timer`)
	nots  = set(`not dont never no cannot cant stop leave keep`)
	other = set(`everything everywhere all whole house home both except but apart besides excluding without than other and then percent degrees degree celsius c much lot very slightly
		as same yesterday last night this morning noon afternoon evening today undo back was were are what which how minus point am pm`)
	small = map[string]float64{"zero": 0, "one": 1, "two": 2, "three": 3, "four": 4, "five": 5, "six": 6, "seven": 7, "eight": 8, "nine": 9, "ten": 10, "eleven": 11, "twelve": 12, "thirteen": 13, "fourteen": 14, "fifteen": 15, "sixteen": 16, "seventeen": 17, "eighteen": 18, "nineteen": 19}
	tens  = map[string]float64{"twenty": 20, "thirty": 30, "forty": 40, "fifty": 50, "sixty": 60, "seventy": 70, "eighty": 80, "ninety": 90, "hundred": 100}
)

func reserved(w string) bool {
	return fillers[w] || acts[w] || later[w] || nots[w] || other[w] || kinds[w] != "" || numeric(w) || isClock(w) || small[w] > 0 || tens[w] > 0
}

// Speakable reports whether a name can be told apart from the words of commands.
func Speakable(name string) bool {
	ws := Fold(name)
	for _, w := range ws {
		if !reserved(w) || parts[w] > 0 {
			return true
		}
	}
	return len(ws) > 1 && !allActs(ws)
}

func allActs(ws []string) bool {
	for _, w := range ws {
		if !acts[w] && !fillers[w] && !nots[w] && !other[w] && !later[w] {
			return false
		}
	}
	return true
}

func stem(w string) string {
	if len(w) > 3 && strings.HasSuffix(w, "s") && !strings.HasSuffix(w, "ss") {
		return w[:len(w)-1]
	}
	return w
}

type name struct {
	words []string
	ref   *ref
}

func (h *House) names() []name {
	idx := map[string]int{}
	out := []name{}
	add := func(n string, f func(*ref)) {
		ws := Fold(n)
		if len(ws) == 0 || !Speakable(n) {
			return
		}
		k := ""
		for _, w := range ws {
			k += stem(w) + " "
		}
		i, ok := idx[k]
		if !ok {
			i = len(out)
			idx[k] = i
			out = append(out, name{ws, &ref{}})
		}
		f(out[i].ref)
	}
	uniq := func(l *[]int64, id int64) {
		if !slices.Contains(*l, id) {
			*l = append(*l, id)
		}
	}
	for _, r := range h.Rooms {
		for _, n := range r.Names {
			add(n, func(x *ref) { uniq(&x.rooms, r.ID) })
		}
		if r.Floor != "" {
			add(r.Floor, func(x *ref) { x.floor = r.Floor })
		}
	}
	for _, d := range h.Devices {
		for _, n := range d.Names {
			add(n, func(x *ref) { uniq(&x.devices, d.ID) })
		}
	}
	for _, s := range h.Scenes {
		for _, n := range s.Names {
			add(n, func(x *ref) { uniq(&x.scenes, s.ID) })
		}
	}
	slices.SortStableFunc(out, func(a, b name) int { return len(b.words) - len(a.words) })
	return out
}

func (h *House) device(id int64) *Device {
	for i := range h.Devices {
		if h.Devices[i].ID == id {
			return &h.Devices[i]
		}
	}
	return nil
}

func (h *House) room(id int64) string {
	for _, r := range h.Rooms {
		if r.ID == id && len(r.Names) > 0 {
			return r.Names[0]
		}
	}
	return "no room"
}

// words marks the names and numbers of a sentence.
func (h *House) words(in []string) []word {
	out, ns := []word{}, h.names()
	if slices.Contains(in, "yesterday") || slices.Contains(in, "same") || slices.Contains(in, "last") { // "evening" is a time here, not a scene
		ns = slices.DeleteFunc(ns, func(n name) bool {
			n.ref.scenes = nil
			return len(n.ref.rooms)+len(n.ref.devices) == 0 && n.ref.floor == ""
		})
	}
next:
	for i := 0; i < len(in); {
		for _, n := range ns {
			if i+len(n.words) > len(in) {
				continue
			}
			same := true
			for k, w := range n.words {
				if stem(in[i+k]) != stem(w) {
					same = false
					break
				}
			}
			if same {
				out = append(out, word{text: strings.Join(in[i:i+len(n.words)], " "), ref: n.ref})
				i += len(n.words)
				continue next
			}
		}
		w := word{text: in[i]}
		if f, err := strconv.ParseFloat(in[i], 64); err == nil {
			w.num, w.isN = f, true
		} else if v, ok := tens[in[i]]; ok {
			w.num, w.isN = v, true
			if i+1 < len(in) && v < 100 && small[in[i+1]] >= 1 && small[in[i+1]] < 10 {
				i++
				w.num += small[in[i]]
			}
		} else if v, ok := small[in[i]]; ok {
			w.num, w.isN = v, true
		}
		if w.isN && i+2 < len(in) && in[i+1] == "point" && small[in[i+2]] < 10 {
			if v, ok := small[in[i+2]]; ok {
				w.num += v / 10
				i += 2
			}
		}
		out = append(out, w)
		i++
	}
	return out
}

// target is a group of devices as it was named, for example "the lights in the kitchen".
type target struct {
	rooms   []int64
	floors  []string
	devices []int64
	kinds   []string
	many    bool // plural or "all"
	all     bool
	said    []string
}

func (t *target) empty() bool {
	return len(t.rooms) == 0 && len(t.floors) == 0 && len(t.devices) == 0 && len(t.kinds) == 0 && !t.all
}

type clause struct {
	do      string // on off set up down open close lock unlock arm disarm then
	size    int    // -1 a bit, 0 usual, 1 much
	num     float64
	hasNum  bool
	unit    string
	by      bool
	loose   bool // "on at 7": a time or a brightness
	targets []target
	but     []target
	at      time.Time
	atSaid  string
}

func ask(q string, choices ...string) Result { return Result{Question: q, Choices: choices} }

// Read finds the meaning of a sentence.
func Read(text string, h House) Result {
	in := Fold(text)
	if len(in) == 0 {
		return ask("What should change?")
	}
	if len(in) > 60 {
		return ask("That is too long for one sentence. Please say it in parts.")
	}
	switch strings.Join(in, " ") {
	case "undo", "undo that", "undo it", "undo this", "put it back", "put that back", "change it back", "back", "go back", "please undo", "please undo that", "undo that please":
		return Result{Undo: true}
	}
	ws := h.words(in)
	for i, w := range ws {
		if w.ref != nil || w.isN || reserved(w.text) {
			continue
		}
		r := ask("I do not know the word “" + w.text + "”. Nothing was changed.")
		if n := h.nearest(w.text); n != "" {
			ps := []string{}
			for k, x := range ws {
				if k == i {
					ps = append(ps, n)
				} else {
					ps = append(ps, x.text)
				}
			}
			r.Question, r.Choices = "I do not know the word “"+w.text+"”. Did you mean “"+n+"”?", []string{strings.Join(ps, " ")}
		}
		r.Unknown = true
		return r
	}
	if r, ok := h.scene(ws); ok {
		return r
	}
	if q := in[0]; q == "is" || q == "are" || q == "what" || q == "which" || q == "how" {
		return h.answer(ws)
	}
	for i, w := range ws {
		if w.ref != nil {
			continue
		}
		if nots[w.text] && !(i > 0 && ws[i-1].text == "but") {
			return ask("I read “" + w.text + "” in this sentence, and I do not want to do the opposite of what you mean. Please say only what should change.")
		}
		if (isClock(w.text) || w.text == "am" || w.text == "pm") && !slices.ContainsFunc(ws, func(x word) bool { return x.text == "yesterday" || x.text == "last" || x.text == "same" }) || later[w.text] {
			return ask("I read “" + w.text + "”. This page changes things at once. It has no timers and no rules for later.")
		}
	}
	cs, r := h.clauses(ws)
	if r != nil {
		return *r
	}
	res, got := Result{}, map[int64]State{}
	for _, c := range cs {
		ds, q := h.pick(c)
		if q != nil {
			return *q
		}
		for _, d := range ds {
			st, note, q := h.next(c, d)
			if q != nil {
				return *q
			}
			if note != "" && !slices.Contains(res.Notes, note) {
				res.Notes = append(res.Notes, note)
			}
			if old, twice := got[d.ID]; twice && old != st {
				return ask("“" + d.Names[0] + "” is in this sentence twice, with two different wishes. Which one do you mean?")
			}
			if _, twice := got[d.ID]; !twice {
				got[d.ID] = st
				if st != d.State {
					res.Wants = append(res.Wants, Want{d.ID, st})
				}
			}
		}
	}
	if len(res.Wants) == 0 {
		res.Answer = "Nothing has to change. It is like that already."
		if len(got) == 0 {
			res.Answer = "There is nothing in this home that fits."
		}
	}
	return res
}

func (h *House) nearest(w string) string {
	best, bd := "", 3
	rw := []rune(w)
	if len(rw) < 4 {
		return ""
	}
	try := func(n string) {
		if d := distance(rw, []rune(n)); d < bd && d < len(rw)/2 {
			best, bd = n, d
		}
	}
	for _, n := range h.names() {
		for _, x := range n.words {
			if len([]rune(x)) > 3 && !fillers[x] {
				try(x)
			}
		}
	}
	for k := range kinds {
		try(k)
	}
	if bd > 1 { // keep the choice the same on every call
		for _, k := range []string{"lights", "blinds", "heating", "brighter", "darker", "everything"} {
			try(k)
		}
	}
	return best
}

func distance(a, b []rune) int {
	p := make([]int, len(b)+1)
	for j := range p {
		p[j] = j
	}
	for i := range a {
		prev := p[0]
		p[0] = i + 1
		for j := range b {
			c := prev
			if a[i] != b[j] {
				c++
			}
			prev = p[j+1]
			p[j+1] = min(c, p[j]+1, p[j+1]+1)
		}
	}
	return p[len(b)]
}

// scene accepts a scene only when the sentence is about nothing else.
func (h *House) scene(ws []word) (Result, bool) {
	var id int64
	for _, w := range ws {
		if w.ref == nil {
			continue
		}
		if len(w.ref.scenes) > 0 && len(w.ref.devices) == 0 && len(w.ref.rooms) == 0 && w.ref.floor == "" {
			if id > 0 || len(w.ref.scenes) > 1 {
				return ask("Two scenes fit. Please start one of them with its button."), true
			}
			id = w.ref.scenes[0]
		}
	}
	if id == 0 {
		return Result{}, false
	}
	for _, w := range ws {
		if w.ref != nil && len(w.ref.scenes) > 0 || w.ref == nil && (fillers[w.text] || w.text == "on") {
			continue
		}
		for _, s := range h.Scenes {
			if s.ID == id {
				return ask("“"+s.Names[0]+"” is a scene. Please start it on its own.", s.Names[0]), true
			}
		}
	}
	return Result{Scene: id}, true
}

// clauses splits a sentence into wishes.
func (h *House) clauses(ws []word) ([]clause, *Result) {
	segs := [][]word{{}}
	for _, w := range ws {
		if w.ref == nil && (w.text == "and" || w.text == "then") {
			segs = append(segs, []word{})
			continue
		}
		segs[len(segs)-1] = append(segs[len(segs)-1], w)
	}
	out, wait, but := []clause{}, []target{}, false
	for _, seg := range segs {
		// the part behind "except" belongs to the exceptions
		cut := len(seg)
		for i, w := range seg {
			if w.ref == nil && (w.text == "except" || w.text == "but" || w.text == "besides" || w.text == "excluding" || w.text == "without" || w.text == "apart" || w.text == "other" && i+1 < len(seg) && seg[i+1].text == "than") {
				cut = i
				break
			}
		}
		main, rest := seg[:cut], seg[cut:]
		c, t, q := h.clause(main)
		if q != nil {
			return nil, q
		}
		if c.do != "" {
			if !t.empty() {
				c.targets = append(c.targets, t)
			}
			c.targets = append(wait, c.targets...)
			wait, but = nil, false
			out = append(out, c)
		} else if !t.empty() {
			switch {
			case but && len(out) > 0:
				out[len(out)-1].but = append(out[len(out)-1].but, t)
			case len(out) > 0:
				out[len(out)-1].targets = append(out[len(out)-1].targets, t)
			default:
				wait = append(wait, t)
			}
		}
		if len(rest) > 0 {
			if len(out) == 0 {
				r := ask("Say what should happen first, then the exception: “everything off except the hall”.")
				return nil, &r
			}
			_, t, q := h.clause(rest[1:])
			if q != nil {
				return nil, q
			}
			but = true
			if !t.empty() {
				out[len(out)-1].but = append(out[len(out)-1].but, t)
			}
		}
	}
	if len(out) == 0 {
		r := ask("I understand the place, but not what should happen there. For example: on, off, darker, 21 degrees, open.")
		return nil, &r
	}
	for i := range out {
		if len(out[i].targets) == 0 && i > 0 && len(out[i-1].targets) > 0 { // "the lamp on and brighter"
			out[i].targets = out[i-1].targets
		}
	}
	return out, nil
}

func (h *House) clause(ws []word) (clause, target, *Result) {
	c, t := clause{}, target{}
	put := func(do string) *Result {
		if c.do != "" && c.do != do {
			r := ask("I read two wishes at once: “" + c.do + "” and “" + do + "”. Please join them with “and”, or say one of them.")
			return &r
		}
		c.do = do
		return nil
	}
	has := func(s string) bool {
		return slices.ContainsFunc(ws, func(w word) bool { return w.ref == nil && w.text == s })
	}
	if has("yesterday") || has("same") || has("last") || has("this") && (has("morning") || has("afternoon")) && has("as") {
		return h.then(ws)
	}
	for i, w := range ws {
		var q *Result
		switch {
		case w.ref != nil:
			t.said = append(t.said, w.text)
			if len(w.ref.rooms) > 0 {
				t.rooms = append(t.rooms, w.ref.rooms...)
			} else if w.ref.floor != "" {
				t.floors = append(t.floors, w.ref.floor)
			} else {
				t.devices = append(t.devices, w.ref.devices...)
			}
		case w.isN:
			if c.hasNum {
				r := ask("There are two numbers in one wish. Please say them separately, joined with “and”.")
				return c, t, &r
			}
			c.num, c.hasNum = w.num, true
			c.by = i > 0 && ws[i-1].text == "by"
			c.loose = i > 0 && ws[i-1].text == "at"
			if i > 0 && ws[i-1].text == "minus" {
				c.num = -c.num
			}
		case w.text == "percent":
			c.unit = "%"
		case w.text == "degrees" || w.text == "degree" || w.text == "celsius" || w.text == "c":
			c.unit = "°"
		case w.text == "bit" || w.text == "little" || w.text == "slightly":
			c.size = -1
		case w.text == "much" || w.text == "lot" || w.text == "very":
			c.size = 1
		case w.text == "on":
			// "on the ground floor" is a place, not a wish
			if i+1 < len(ws) && ws[i+1].text == "the" && i+2 < len(ws) && ws[i+2].ref != nil && ws[i+2].ref.floor != "" && (i > 0 && (c.do != "" || hasAct(ws[i+1:]))) {
				continue
			}
			q = put("on")
		case w.text == "off" || w.text == "out" || w.text == "dark":
			q = put("off")
		case w.text == "brighter" || w.text == "lighter":
			q = put("brighter")
		case w.text == "darker" || w.text == "dimmer" || w.text == "dim":
			q = put("darker")
		case w.text == "warmer" || w.text == "hotter":
			q = put("warmer")
		case w.text == "cooler" || w.text == "colder":
			q = put("cooler")
		case w.text == "open" || w.text == "raise":
			q = put("open")
		case w.text == "close" || w.text == "shut" || w.text == "closed" || w.text == "lower":
			q = put("close")
		case w.text == "up":
			if c.do != "open" {
				q = put("up")
			}
		case w.text == "down":
			if c.do != "close" {
				q = put("down")
			}
		case w.text == "half":
			c.num, c.hasNum, c.unit = 50, true, "%"
		case w.text == "full" || w.text == "fully" || w.text == "max" || w.text == "maximum":
			c.num, c.hasNum, c.unit = 100, true, "%"
		case w.text == "min" || w.text == "minimum":
			c.num, c.hasNum, c.unit = 1, true, "%"
		case w.text == "lock" || w.text == "locked":
			if i+1 < len(ws) || w.text == "locked" || i == 0 {
				q = put("lock")
			}
		case w.text == "unlock" || w.text == "unlocked":
			q = put("unlock")
		case w.text == "arm" || w.text == "armed":
			q = put("arm")
		case w.text == "disarm" || w.text == "disarmed":
			q = put("disarm")
		case w.text == "everything" || w.text == "everywhere" || w.text == "all" || w.text == "whole" || w.text == "house" || w.text == "home" || w.text == "both":
			t.all, t.many = true, true
			t.said = append(t.said, w.text)
		case kinds[w.text] != "":
			if k := kinds[w.text]; !slices.Contains(t.kinds, k) {
				t.kinds = append(t.kinds, k)
			}
			t.many = t.many || strings.HasSuffix(w.text, "s")
			t.said = append(t.said, w.text)
		}
		if q != nil {
			return c, t, q
		}
	}
	if c.hasNum && (c.do == "" || c.do == "on" || c.do == "open" || c.do == "close" || c.do == "up" && !c.by || c.do == "down" && !c.by || (c.do == "darker" || c.do == "brighter" || c.do == "warmer" || c.do == "cooler") && !c.by && has("to")) {
		if c.do == "close" && c.unit == "%" { // half closed
			c.num = 100 - c.num
		}
		c.do = "set"
	} else if c.hasNum && c.do != "off" {
		c.by = true
	}
	return c, t, nil
}

func hasAct(ws []word) bool {
	return slices.ContainsFunc(ws, func(w word) bool { return w.ref == nil && (acts[w.text] || w.isN) })
}

// then reads "same as yesterday evening". A time of day may be added.
func (h *House) then(ws []word) (clause, target, *Result) {
	c, t := clause{do: "then"}, target{all: true, many: true}
	day, said := h.Now, "today"
	clock, n, pm, am, part := -1, -1, false, false, ""
	for i, w := range ws {
		switch {
		case w.ref != nil:
			t.all = false
			t.rooms, t.devices = append(t.rooms, w.ref.rooms...), append(t.devices, w.ref.devices...)
			if w.ref.floor != "" {
				t.floors = append(t.floors, w.ref.floor)
			}
		case kinds[w.text] != "":
			t.kinds = append(t.kinds, kinds[w.text])
		case w.text == "yesterday":
			day, said = h.Now.AddDate(0, 0, -1), "yesterday"
		case w.text == "last" && i+1 < len(ws) && (ws[i+1].text == "night" || ws[i+1].text == "evening"):
			day, said = h.Now.AddDate(0, 0, -1), "yesterday"
		case parts[w.text] > 0:
			part = w.text
		case w.isN && w.num == float64(int(w.num)) && w.num >= 0 && w.num < 24:
			n = int(w.num)
		case w.text == "pm":
			pm = true
		case w.text == "am":
			am = true
		case isClock(w.text):
			x, _ := time.Parse("15:04", w.text)
			clock = x.Hour()*60 + x.Minute()
		}
	}
	if n >= 0 {
		clock = n * 60
	}
	if clock < 0 && part != "" {
		clock = parts[part] * 60
	} else if clock >= 0 && clock < 12*60 && !am && (pm || part == "afternoon" || part == "evening" || part == "night") {
		clock += 12 * 60
	}
	if clock < 0 {
		r := ask("At what time? For example: “same as yesterday at 19:30”, or morning, afternoon, evening or night.", "same as yesterday evening", "same as yesterday morning")
		return c, t, &r
	}
	c.at = time.Date(day.Year(), day.Month(), day.Day(), clock/60, clock%60, 0, 0, h.Now.Location())
	if !c.at.Before(h.Now) {
		r := ask("That moment is still to come. I can only go back to an earlier one.")
		return c, t, &r
	}
	c.atSaid = said + " at " + c.at.Format("15:04")
	return c, t, nil
}
