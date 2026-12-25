package app

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/imranbru99/josh-ai-alternative-source-code/internal/platform"
	"github.com/imranbru99/josh-ai-alternative-source-code/internal/speak"
)

var kinds = []string{"light", "socket", "blind", "heating", "lock", "garage", "alarm", "sensor"}

// life is how long a command may wait for the home, in seconds. Later it is dropped, never sent.
const life = 30

// person is somebody who wants to see or change a home, together with what is allowed.
type person struct {
	home  Row
	uid   int64
	name  string
	role  string // head, resident, guest or staff
	rooms []int64
	from  int64
	until int64
	key   bool // comes from a program with a key
}

func (p *person) id() int64   { return p.home.I("id") }
func (p *person) staff() bool { return p.role == "staff" }

// uses reports whether the person may see and change a device at all.
func (p *person) uses(d Row) bool {
	if d.I("home_id") != p.id() {
		return false
	}
	if p.role == "guest" {
		return !speak.Sensitive(d.S("kind")) && d.I("room_id") > 0 && slices.Contains(p.rooms, d.I("room_id"))
	}
	return true
}

// resident finds the place of a user in a home. Strangers, former residents and guests outside their days get ErrNotFound.
func (s *service) resident(db reader, uid, home int64) (*person, error) {
	r, err := db.One("SELECT r.role AS part,r.rooms,r.from_at,r.until_at,u.name AS person,h.* FROM residents r JOIN homes h ON h.id=r.home_id JOIN users u ON u.id=r.user_id AND u.status='active' WHERE r.user_id=? AND r.home_id=? AND h.stage IN('handed','living')", uid, home)
	if err != nil {
		return nil, err
	}
	now := platform.Now()
	if r == nil || r.I("from_at") > now || r.I("until_at") > 0 && r.I("until_at") <= now {
		return nil, platform.ErrNotFound
	}
	if r.S("stage") == "handed" && r.S("part") != "head" {
		return nil, platform.ErrNotFound
	}
	return &person{home: r, uid: uid, name: r.S("person"), role: r.S("part"), rooms: ids(r.S("rooms")), from: r.I("from_at"), until: r.I("until_at")}, nil
}

// worker returns the rights of a colleague of the company in a home: looking and switching.
func worker(c *ctx, h Row) (look, act bool) {
	switch h.S("stage") {
	case "plan", "commission":
		return true, c.Can("editor")
	case "living":
		open := h.I("door_until") > platform.Now() && c.Can("editor")
		return open, open && h.S("door_mode") == "switch"
	}
	return false, false
}

// things returns the devices of a home. want_on and want_level are what the device was told last, if that is still on its way.
func things(db reader, home int64) ([]Row, error) {
	ds, err := db.All(`SELECT d.*,r.name AS room,r.floor,c.id AS cmd,c.is_on AS want_on,c.level AS want_level FROM devices d LEFT JOIN rooms r ON r.id=d.room_id
		LEFT JOIN commands c ON c.id=(SELECT MAX(id) FROM commands WHERE device_id=d.id AND status IN('queued','sent') AND expires_at>?) WHERE d.home_id=? ORDER BY r.floor,r.y,r.x,r.id,d.id`, platform.Now(), home)
	for _, d := range ds {
		if d.I("cmd") > 0 {
			d["waiting"], d["is_on"], d["level"] = true, d.I("want_on"), d.I("want_level")
		}
		d["says"] = speak.Say(d.S("kind"), d.B("dims"), state(d))
		d["sensitive"] = speak.Sensitive(d.S("kind"))
	}
	return ds, err
}

func state(d Row) speak.State { return speak.State{On: d.B("is_on"), Level: d.I("level")} }

func bit(b bool) int64 {
	if b {
		return 1
	}
	return 0
}

// secondYes is returned when a wish reaches a lock, a garage door or an alarm and nobody has confirmed it a second time.
type secondYes struct{ names []string }

func (e secondYes) Error() string { return "a second yes is needed" }

// check brings a wish into the form a device can take, or refuses it. It is the only way to a command, for every page, sentence, scene, key and model.
func check(p *person, d Row, w speak.State) (speak.State, error) {
	name := "“" + d.S("name") + "”"
	if !p.uses(d) {
		return w, platform.ErrNotFound
	}
	switch p.home.S("stage") {
	case "living":
	case "plan", "commission":
		if !p.staff() {
			return w, note("Nobody lives in this home yet.")
		}
	default:
		return w, note("This home waits for its residents. Nothing can be switched until they have accepted it.")
	}
	kind := d.S("kind")
	if speak.Sensitive(kind) && (p.role == "guest" || p.key || p.staff() && p.home.S("stage") == "living") {
		return w, note(name + " can only be changed on the page of the home, by the people who live there.")
	}
	lo, hi := d.I("lo"), d.I("hi")
	switch kind {
	case "light":
		if !d.B("dims") {
			return speak.State{On: w.On}, nil
		}
		if !w.On {
			return speak.State{Level: d.I("level")}, nil // keeps its brightness for the next time
		}
		if w.Level == 0 {
			w.Level = max(d.I("level"), 1)
		}
		if w.Level < 1 || w.Level > 100 {
			return w, note(name + " takes a brightness from 1 to 100 percent.")
		}
		return w, nil
	case "blind":
		if w.Level < 0 || w.Level > 100 {
			return w, note(name + " takes a position from 0 to 100 percent.")
		}
		return speak.State{Level: w.Level}, nil
	case "heating":
		if hi <= 0 {
			lo, hi = 150, 230
		}
		if w.Level < lo || w.Level > hi {
			return w, note(name + " can be set from " + speak.Amount(kind, lo) + " to " + speak.Amount(kind, hi) + ".")
		}
		return speak.State{On: true, Level: w.Level}, nil
	case "socket", "lock", "garage", "alarm":
		return speak.State{On: w.On}, nil
	}
	return w, note(name + " only measures. It cannot be switched.")
}

// apply checks a list of wishes and turns them into commands. Either all of them pass or none.
// yes says that the same person has confirmed locks, garage doors and alarms a second time.
func (s *service) apply(db store, p *person, source, text string, wants []speak.Want, yes bool) (int64, error) {
	if len(wants) == 0 {
		return 0, note("Nothing has to change.")
	}
	if len(wants) > 200 {
		return 0, note("That is too much at once.")
	}
	ds, err := things(db, p.id())
	if err != nil {
		return 0, err
	}
	byID, seen := map[int64]Row{}, map[int64]bool{}
	for _, d := range ds {
		byID[d.I("id")] = d
	}
	twice := secondYes{}
	todo := []speak.Want{}
	for _, w := range wants {
		d := byID[w.Device]
		if d == nil || seen[w.Device] {
			return 0, platform.ErrNotFound
		}
		seen[w.Device] = true
		st, err := check(p, d, w.State)
		if err != nil {
			return 0, err
		}
		if speak.Sensitive(d.S("kind")) {
			twice.names = append(twice.names, d.S("name"))
		}
		todo = append(todo, speak.Want{Device: w.Device, State: st})
	}
	if len(twice.names) > 0 && !yes {
		return 0, twice
	}
	now := time.Now()
	id, err := db.Insert("actions", Row{"home_id": p.id(), "user_id": p.uid, "who": p.name, "source": source, "text": platform.Trunc(300, text), "at": now.Unix()})
	if err != nil {
		return 0, err
	}
	for _, w := range todo {
		d := byID[w.Device]
		if _, err := db.Insert("action_items", Row{"action_id": id, "device_id": w.Device, "b_on": d.I("is_on"), "b_level": d.I("level"), "a_on": bit(w.On), "a_level": w.Level}); err != nil {
			return 0, err
		}
		// a newer wish replaces one that has not left yet
		if err := db.Run("UPDATE commands SET status='replaced' WHERE device_id=? AND status='queued'", w.Device); err != nil {
			return 0, err
		}
		if _, err := db.Insert("commands", Row{"home_id": p.id(), "device_id": w.Device, "action_id": id, "is_on": bit(w.On), "level": w.Level, "created_ms": now.UnixMilli(), "expires_at": now.Unix() + life}); err != nil {
			return 0, err
		}
		if err := db.Run("UPDATE devices SET rev=rev+1 WHERE id=?", w.Device); err != nil {
			return 0, err
		}
	}
	return id, nil
}

// sent wakes whoever carries commands to a home.
func (s *service) sent(home int64) {
	s.changed(home)
	select {
	case s.sim <- struct{}{}:
	default:
	}
	s.mu.Lock()
	if ch := s.wait[home]; ch != nil {
		close(ch)
		delete(s.wait, home)
	}
	s.mu.Unlock()
}

func (s *service) news(home int64) <-chan struct{} {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.wait[home] == nil {
		s.wait[home] = make(chan struct{})
	}
	return s.wait[home]
}

// report stores what a device says about itself. n grows with every report of a device, so that an old or repeated one changes nothing.
func (s *service) report(db store, home, device int64, st speak.State, gone bool, at, n, action int64) (bool, error) {
	d, err := db.One("SELECT d.*,h.keep_days FROM devices d JOIN homes h ON h.id=d.home_id WHERE d.id=? AND d.home_id=?", device, home)
	if err != nil || d == nil || n <= d.I("seen_n") {
		return false, err
	}
	switch d.S("kind") { // whatever a bridge says, the numbers stay in the range the pages expect
	case "light", "blind":
		st.Level = max(0, min(st.Level, 100))
	case "heating", "sensor":
		st.Level = max(-600, min(st.Level, 1500))
	default:
		st.Level = 0
	}
	if d.S("kind") == "light" && !st.On && st.Level == 0 {
		st.Level = d.I("level")
	}
	now := platform.Now()
	same := st == state(d)
	if err := db.Run("UPDATE devices SET is_on=?,level=?,gone=?,seen_at=?,seen_n=?,rev=rev+? WHERE id=?", bit(st.On), st.Level, bit(gone), now, n, bit(!same && d.S("kind") != "sensor"), device); err != nil {
		return false, err
	}
	if !same && d.I("keep_days") > 0 {
		last := db.Int("SELECT MAX(at) FROM states WHERE device_id=?", device)
		if _, err := db.Insert("states", Row{"home_id": home, "device_id": device, "is_on": bit(st.On), "level": st.Level, "at": max(last, min(at, now)), "action_id": action}); err != nil {
			return false, err
		}
	}
	return !same || gone != d.B("gone"), nil
}

// done ends a command. A result that arrives after the command has ended changes nothing.
func (s *service) done(db store, home, command int64, ok bool, why string) (Row, error) {
	cmd, err := db.One("SELECT * FROM commands WHERE id=? AND home_id=? AND status='sent'", command, home)
	if err != nil || cmd == nil {
		return nil, err
	}
	st := "done"
	if !ok {
		st = "failed"
	}
	cmd["status"] = st
	return cmd, db.Run("UPDATE commands SET status=?,note=?,done_ms=? WHERE id=?", st, clean(140, why), time.Now().UnixMilli(), command)
}

// simulate plays the part of the bridge for homes that have none.
func (s *service) simulate(bg context.Context) {
	tick := time.NewTicker(time.Second)
	defer tick.Stop()
	slow := time.Now()
	for {
		select {
		case <-bg.Done():
			return
		case <-tick.C:
		case <-s.sim:
			select {
			case <-bg.Done():
				return
			case <-time.After(250 * time.Millisecond): // devices take a moment
			}
		}
		homes := map[int64]bool{}
		_ = s.tx(func(db store) error {
			cs, err := db.All("SELECT c.* FROM commands c JOIN homes h ON h.id=c.home_id AND h.link='sim' WHERE c.status='queued' AND c.expires_at>? ORDER BY c.id LIMIT 200", platform.Now())
			if err != nil {
				return err
			}
			for _, c := range cs {
				if err := db.Run("UPDATE commands SET status='sent' WHERE id=?", c.I("id")); err != nil {
					return err
				}
				if _, err := s.done(db, c.I("home_id"), c.I("id"), true, ""); err != nil {
					return err
				}
				n := db.Int("SELECT seen_n FROM devices WHERE id=?", c.I("device_id"))
				if _, err := s.report(db, c.I("home_id"), c.I("device_id"), speak.State{On: c.B("is_on"), Level: c.I("level")}, false, platform.Now(), n+1, c.I("action_id")); err != nil {
					return err
				}
				homes[c.I("home_id")] = true
			}
			if time.Since(slow) > time.Minute { // rooms slowly follow their heating
				slow = time.Now()
				ds, err := db.All("SELECT d.*,(SELECT level FROM devices x WHERE x.room_id=d.room_id AND x.kind='heating' LIMIT 1) AS goal FROM devices d JOIN homes h ON h.id=d.home_id AND h.link='sim' WHERE d.kind='sensor' AND d.room_id>0")
				if err != nil {
					return err
				}
				for _, d := range ds {
					if g := d.I("goal"); g > 0 && g != d.I("level") {
						step := int64(1)
						if g < d.I("level") {
							step = -1
						}
						if _, err := s.report(db, d.I("home_id"), d.I("id"), speak.State{On: true, Level: d.I("level") + step}, false, platform.Now(), d.I("seen_n")+1, 0); err != nil {
							return err
						}
						homes[d.I("home_id")] = true
					}
				}
			}
			return nil
		})
		for h := range homes {
			s.changed(h)
		}
	}
}

// expire drops commands that nobody has fetched or confirmed in time.
func (s *service) expire() {
	now := platform.Now()
	hs, _ := s.a.DB.All("SELECT DISTINCT home_id FROM commands WHERE status IN('queued','sent') AND expires_at<=?", now)
	_, _ = s.a.DB.Run("UPDATE commands SET note=CASE status WHEN 'queued' THEN 'The home was not connected. The command was dropped.' ELSE 'The home did not confirm this.' END, status='late' WHERE status IN('queued','sent') AND expires_at<=?", now)
	_, _ = s.a.DB.Run("DELETE FROM proposals WHERE expires_at<=?", now)
	for _, h := range hs {
		s.changed(h.I("home_id"))
	}
}

// forget deletes what is older than the residents want to keep.
func (s *service) forget() {
	now := platform.Now()
	hs, _ := s.a.DB.All("SELECT id,keep_days FROM homes")
	for _, h := range hs {
		id, cut := h.I("id"), now-h.I("keep_days")*86400
		if h.I("keep_days") == 0 {
			_, _ = s.a.DB.Run("DELETE FROM states WHERE home_id=?", id)
			cut = now - 3600 // enough to take back the last change
		} else {
			// the newest state before the limit stays, because it was still true at that moment
			_, _ = s.a.DB.Run("DELETE FROM states WHERE home_id=? AND at<? AND id NOT IN(SELECT MAX(id) FROM states WHERE home_id=? AND at<? GROUP BY device_id)", id, cut, id, cut)
		}
		_, _ = s.a.DB.Run("DELETE FROM action_items WHERE action_id IN(SELECT id FROM actions WHERE home_id=? AND at<?)", id, cut)
		_, _ = s.a.DB.Run("DELETE FROM actions WHERE home_id=? AND at<?", id, cut)
		_, _ = s.a.DB.Run("DELETE FROM commands WHERE home_id=? AND created_ms<? AND status NOT IN('queued','sent')", id, cut*1000)
	}
	_, _ = s.a.DB.Run("DELETE FROM joins WHERE expires_at<?", now-86400)
	_, _ = s.a.DB.Run("DELETE FROM pairings WHERE expires_at<?", now-86400)
}

// house gives the sentence reader the part of a home that a person may use.
func (s *service) house(db reader, p *person, here int64) (speak.House, []Row, error) {
	h := speak.House{Here: here, Now: time.Now().In(zone(p.home))}
	ds, err := things(db, p.id())
	if err != nil {
		return h, nil, err
	}
	rs, err := db.All("SELECT * FROM rooms WHERE home_id=? ORDER BY id", p.id())
	if err != nil {
		return h, nil, err
	}
	for _, r := range rs {
		if p.role != "guest" || slices.Contains(p.rooms, r.I("id")) {
			h.Rooms = append(h.Rooms, speak.Room{ID: r.I("id"), Names: append([]string{r.S("name")}, list(r.S("aka"))...), Floor: r.S("floor")})
		}
	}
	mine := []Row{}
	for _, d := range ds {
		if !p.uses(d) {
			continue
		}
		mine = append(mine, d)
		x := speak.Device{ID: d.I("id"), Room: d.I("room_id"), Names: append([]string{d.S("name")}, list(d.S("aka"))...), Kind: d.S("kind"), Dims: d.B("dims"), Apart: d.B("apart"), State: state(d)}
		if x.Kind == "heating" {
			x.Lo, x.Hi = d.I("lo"), d.I("hi")
		}
		h.Devices = append(h.Devices, x)
	}
	ss, err := s.scenesFor(db, p, mine)
	if err != nil {
		return h, nil, err
	}
	for _, x := range ss {
		h.Scenes = append(h.Scenes, speak.Scene{ID: x.I("id"), Names: []string{x.S("name")}})
	}
	keep := p.home.I("keep_days")
	if keep > 0 {
		h.Then = func(t time.Time) (map[int64]speak.State, bool) {
			at := t.Unix()
			if at < platform.Now()-keep*86400 || at < p.from {
				return nil, false
			}
			old, err := db.All("SELECT device_id,is_on,level FROM states WHERE id IN(SELECT MAX(id) FROM states WHERE home_id=? AND at<=? GROUP BY device_id)", p.id(), at)
			if err != nil || len(old) == 0 {
				return nil, false
			}
			m := map[int64]speak.State{}
			for _, o := range old {
				m[o.I("device_id")] = state(o)
			}
			return m, true
		}
	}
	return h, mine, nil
}

// sceneWants returns what a scene would do. Heating follows its limits, also when they were changed after the scene was made.
func sceneWants(db reader, scene int64) ([]speak.Want, error) {
	is, err := db.All("SELECT i.*,d.kind,d.lo AS dlo,d.hi AS dhi FROM scene_items i JOIN devices d ON d.id=i.device_id WHERE i.scene_id=? ORDER BY i.device_id", scene)
	out := []speak.Want{}
	for _, i := range is {
		st := state(i)
		if i.S("kind") == "heating" && i.I("dhi") > 0 {
			st.Level = max(i.I("dlo"), min(st.Level, i.I("dhi")))
		}
		out = append(out, speak.Want{Device: i.I("device_id"), State: st})
	}
	return out, err
}

// undoWants returns the way back for an action. A device that somebody has changed since then stays as it is.
func undoWants(db reader, p *person, action int64) (wants []speak.Want, kept []string, err error) {
	ds, err := things(db, p.id())
	if err != nil {
		return nil, nil, err
	}
	for _, d := range ds {
		i, err := db.One("SELECT i.* FROM action_items i JOIN actions a ON a.id=i.action_id WHERE i.action_id=? AND i.device_id=? AND a.home_id=?", action, d.I("id"), p.id())
		if err != nil {
			return nil, nil, err
		}
		if i == nil || !p.uses(d) {
			continue
		}
		later := db.Int("SELECT COUNT(*) FROM action_items WHERE device_id=? AND action_id>?", d.I("id"), action)
		if later > 0 || state(d) != (speak.State{On: i.B("a_on"), Level: i.I("a_level")}) {
			if state(d) != (speak.State{On: i.B("b_on"), Level: i.I("b_level")}) {
				kept = append(kept, d.S("name"))
			}
			continue
		}
		wants = append(wants, speak.Want{Device: d.I("id"), State: speak.State{On: i.B("b_on"), Level: i.I("b_level")}})
	}
	return wants, kept, nil
}

// last is the newest action of a person that can still be taken back.
func last(db reader, p *person) int64 {
	return db.Int("SELECT MAX(id) FROM actions WHERE home_id=? AND user_id=? AND source<>'undo' AND undone=0 AND at>?", p.id(), p.uid, platform.Now()-3600)
}

// offer keeps a proposal until the person says yes. Only its hash is stored, and it works once.
func (s *service) offer(db store, p *person, step int64, source, text string, wants []speak.Want) (string, error) {
	revs, err := revisions(db, p.id(), wants)
	if err != nil {
		return "", err
	}
	tok := platform.Token(16)
	_, err = db.Insert("proposals", Row{"hash": platform.Hash(tok), "home_id": p.id(), "user_id": p.uid, "step": step, "source": source, "text": platform.Trunc(300, text), "wants": toJSON(wants), "revs": revs, "expires_at": platform.Now() + map[int64]int64{1: 180, 2: 60}[step]})
	return tok, err
}

func revisions(db reader, home int64, wants []speak.Want) (string, error) {
	var b strings.Builder
	for _, w := range wants {
		d, err := db.One("SELECT rev FROM devices WHERE id=? AND home_id=?", w.Device, home)
		if err != nil {
			return "", err
		}
		fmt.Fprintf(&b, "%d:%d ", w.Device, d.I("rev"))
	}
	return b.String(), nil
}

var errStale = errors.New("the home has changed since the question")

// take fetches a proposal and deletes it, so that two presses count once.
func take(db store, p *person, step int64, tok string) (Row, error) {
	r, err := db.One("SELECT * FROM proposals WHERE hash=? AND home_id=? AND user_id=? AND step=? AND expires_at>?", platform.Hash(tok), p.id(), p.uid, step, platform.Now())
	if err != nil {
		return nil, err
	}
	if r == nil {
		return nil, note("This question is no longer open. Please say again what you want.")
	}
	n, err := db.Changed("DELETE FROM proposals WHERE hash=?", r.S("hash"))
	if err != nil {
		return nil, err
	}
	if n != 1 {
		return nil, note("This question is no longer open. Please say again what you want.")
	}
	return r, nil
}
