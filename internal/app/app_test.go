package app

import (
	"context"
	"errors"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/imranbru99/josh-ai-alternative-source-code/internal/platform"
	"github.com/imranbru99/josh-ai-alternative-source-code/internal/speak"
	"github.com/imranbru99/josh-ai-alternative-source-code/web"
)

// demo starts the demo company in an empty folder. Its loops do not run, so that nothing moves by itself.
func demo(t *testing.T) *service {
	t.Helper()
	t.Setenv("DATA_DIR", t.TempDir())
	cfg, err := platform.LoadConfig()
	if err != nil {
		t.Fatal(err)
	}
	cfg.Demo = true
	a, err := platform.New(cfg, Brand, web.FS)
	if err != nil {
		t.Fatal(err)
	}
	ctx, stop := context.WithCancel(context.Background())
	stop()
	if err := Setup(ctx, a); err != nil {
		t.Fatal(err)
	}
	if err := a.SeedDemo(Seed); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = a.DB.Close() })
	return &service{a: a, bg: ctx, sim: make(chan struct{}, 1), wait: map[int64]chan struct{}{}}
}

func (s *service) who(t *testing.T, name string, home int64) *person {
	t.Helper()
	p, err := s.resident(s.a.DB, s.a.DB.Int("SELECT id FROM users WHERE email=?", name+"@demo.test"), home)
	if err != nil {
		t.Fatal(name, err)
	}
	return p
}

func (s *service) dev(t *testing.T, name string) Row {
	t.Helper()
	ds, err := things(s.a.DB, 1)
	if err != nil {
		t.Fatal(err)
	}
	for _, d := range ds {
		if d.S("name") == name {
			return d
		}
	}
	t.Fatal("no device " + name)
	return nil
}

func (s *service) try(p *person, yes bool, ws ...speak.Want) (id int64, err error) {
	err = s.tx(func(db store) (err error) { id, err = s.apply(db, p, "page", "", ws, yes); return })
	return
}

func TestWhoGetsIn(t *testing.T) {
	s := demo(t)
	id := func(n string) int64 { return s.a.DB.Int("SELECT id FROM users WHERE email=?", n+"@demo.test") }
	for _, c := range []struct {
		name string
		home int64
		in   bool
	}{{"rosa", 1, true}, {"tom", 1, true}, {"nina", 1, true}, {"rosa", 2, false}, {"george", 1, false}, {"george", 2, true}, {"abena", 3, true}, {"owner", 1, false}, {"editor", 1, false}, {"admin", 1, false}} {
		if _, err := s.resident(s.a.DB, id(c.name), c.home); (err == nil) != c.in {
			t.Errorf("%s in home %d: %v", c.name, c.home, err)
		}
	}
	_, _ = s.a.DB.Run("UPDATE residents SET until_at=? WHERE user_id=?", platform.Now(), id("nina"))
	if _, err := s.resident(s.a.DB, id("nina"), 1); !errors.Is(err, platform.ErrNotFound) {
		t.Error("a guest is still in after the last day", err)
	}
	_, _ = s.a.DB.Run("UPDATE residents SET until_at=?,from_at=? WHERE user_id=?", platform.Now()+900, platform.Now()+600, id("nina"))
	if _, err := s.resident(s.a.DB, id("nina"), 1); !errors.Is(err, platform.ErrNotFound) {
		t.Error("a guest is in before the first day", err)
	}
	_, _ = s.a.DB.Run("UPDATE users SET status='suspended' WHERE id=?", id("tom"))
	if _, err := s.resident(s.a.DB, id("tom"), 1); err == nil {
		t.Error("a suspended user is in")
	}
}

func TestLimitsForEveryWay(t *testing.T) {
	s := demo(t)
	rosa, nina := s.who(t, "rosa", 1), s.who(t, "nina", 1)
	key := *rosa
	key.key = true
	staff := &person{home: rosa.home, uid: 3, role: "staff"}
	lock, heat, lamp, kitchen, sensor := s.dev(t, "Front door").I("id"), s.dev(t, "Floor heating").I("id"), s.dev(t, "Ceiling light").I("id"), s.dev(t, "Counter strip").I("id"), s.dev(t, "Living room thermometer").I("id")
	var two secondYes
	for _, c := range []struct {
		name string
		p    *person
		yes  bool
		w    speak.Want
		ok   bool
	}{
		{"too hot", rosa, true, speak.Want{Device: heat, State: speak.State{Level: 231}}, false},
		{"too cold", rosa, true, speak.Want{Device: heat, State: speak.State{Level: 149}}, false},
		{"warm", rosa, false, speak.Want{Device: heat, State: speak.State{Level: 230}}, true},
		{"too bright", rosa, false, speak.Want{Device: lamp, State: speak.State{On: true, Level: 101}}, false},
		{"a sensor", rosa, true, speak.Want{Device: sensor, State: speak.State{On: true}}, false},
		{"guest elsewhere", nina, false, speak.Want{Device: lamp, State: speak.State{}}, false},
		{"guest in the kitchen", nina, false, speak.Want{Device: kitchen, State: speak.State{}}, true},
		{"guest and lock", nina, true, speak.Want{Device: lock, State: speak.State{}}, false},
		{"key and lock", &key, true, speak.Want{Device: lock, State: speak.State{}}, false},
		{"company and lock", staff, true, speak.Want{Device: lock, State: speak.State{}}, false},
		{"lock without the second yes", rosa, false, speak.Want{Device: lock, State: speak.State{}}, false},
		{"lock", rosa, true, speak.Want{Device: lock, State: speak.State{}}, true},
		{"device of another home", rosa, true, speak.Want{Device: 40, State: speak.State{}}, false},
	} {
		before := s.a.DB.Int("SELECT COUNT(*) FROM commands")
		_, err := s.try(c.p, c.yes, c.w)
		if (err == nil) != c.ok {
			t.Errorf("%s: %v", c.name, err)
		}
		if err != nil && s.a.DB.Int("SELECT COUNT(*) FROM commands") != before {
			t.Errorf("%s: refused, but a command was made", c.name)
		}
		if c.name == "lock without the second yes" && !errors.As(err, &two) {
			t.Error("no second question", err)
		}
	}
	// one refused wish refuses all
	n := s.a.DB.Int("SELECT COUNT(*) FROM commands")
	if _, err := s.try(rosa, true, speak.Want{Device: lamp}, speak.Want{Device: heat, State: speak.State{Level: 999}}); err == nil || s.a.DB.Int("SELECT COUNT(*) FROM commands") != n {
		t.Error("half of a list was carried out")
	}
	if _, err := s.try(rosa, true, speak.Want{Device: lamp}, speak.Want{Device: lamp, State: speak.State{On: true}}); err == nil {
		t.Error("the same device twice")
	}
	// a scene from before follows newer limits
	_, _ = s.a.DB.Run("UPDATE devices SET hi=200 WHERE id=?", heat)
	ws, _ := sceneWants(s.a.DB, 1)
	for _, w := range ws {
		if w.Device == heat && w.State.Level != 200 {
			t.Error("the scene heats to", w.State.Level)
		}
	}
}

func TestTwoPressesCountOnce(t *testing.T) {
	s := demo(t)
	rosa := s.who(t, "rosa", 1)
	lamp := s.dev(t, "Ceiling light").I("id")
	var tok string
	if err := s.tx(func(db store) (err error) {
		tok, err = s.offer(db, rosa, 1, "sentence", "x", []speak.Want{{Device: lamp}})
		return
	}); err != nil {
		t.Fatal(err)
	}
	if n := s.a.DB.Int("SELECT COUNT(*) FROM proposals WHERE hash=?", tok); n != 0 {
		t.Error("the token itself is stored")
	}
	var wg sync.WaitGroup
	var mu sync.Mutex
	won := 0
	for range 12 {
		wg.Go(func() {
			err := s.tx(func(db store) error { _, err := take(db, rosa, 1, tok); return err })
			mu.Lock()
			defer mu.Unlock()
			if err == nil {
				won++
			}
		})
	}
	wg.Wait()
	if won != 1 {
		t.Error("taken", won, "times")
	}
	// nobody else can say yes, and the first yes is not the second
	_ = s.tx(func(db store) (err error) {
		tok, err = s.offer(db, rosa, 1, "page", "", []speak.Want{{Device: lamp}})
		return
	})
	if err := s.tx(func(db store) error { _, err := take(db, s.who(t, "tom", 1), 1, tok); return err }); err == nil {
		t.Error("Tom answered a question to Rosa")
	}
	if err := s.tx(func(db store) error { _, err := take(db, rosa, 2, tok); return err }); err == nil {
		t.Error("the first question counted as the second")
	}
}

func TestUndoLeavesOthersAlone(t *testing.T) {
	s := demo(t)
	rosa, tom := s.who(t, "rosa", 1), s.who(t, "tom", 1)
	a, b := s.dev(t, "Ceiling light"), s.dev(t, "Reading lamp")
	act, err := s.try(rosa, false, speak.Want{Device: a.I("id")}, speak.Want{Device: b.I("id")})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.try(tom, false, speak.Want{Device: b.I("id"), State: speak.State{On: true, Level: 5}}); err != nil {
		t.Fatal(err)
	}
	if last(s.a.DB, rosa) != act {
		t.Error("another action is the last one")
	}
	ws, kept, err := undoWants(s.a.DB, rosa, act)
	if err != nil || len(ws) != 1 || ws[0].Device != a.I("id") || ws[0].State != state(a) || len(kept) != 1 || kept[0] != "Reading lamp" {
		t.Errorf("%+v %v %v", ws, kept, err)
	}
	if ws, _, _ := undoWants(s.a.DB, s.who(t, "george", 2), act); len(ws) != 0 {
		t.Error("undo reaches another home")
	}
}

func TestReports(t *testing.T) {
	s := demo(t)
	id := s.dev(t, "Ceiling light").I("id")
	say := func(on bool, level, n int64) {
		if err := s.tx(func(db store) error {
			_, err := s.report(db, 1, id, speak.State{On: on, Level: level}, false, platform.Now(), n, 0)
			return err
		}); err != nil {
			t.Fatal(err)
		}
	}
	say(true, 10, 5)
	say(true, 90, 4) // older
	say(true, 90, 5) // again
	if d := s.dev(t, "Ceiling light"); d.I("level") != 10 {
		t.Error("an old report won", d["level"])
	}
	say(false, 0, 6)
	if d := s.dev(t, "Ceiling light"); d.I("level") != 10 || d.B("is_on") {
		t.Error("the brightness was forgotten", d["level"])
	}
	say(true, 9e9, 7)
	if d := s.dev(t, "Ceiling light"); d.I("level") != 100 {
		t.Error("a level outside the range", d["level"])
	}
	// a bridge of one home cannot speak for another
	_ = s.tx(func(db store) error {
		_, err := s.report(db, 2, id, speak.State{On: true, Level: 1}, false, platform.Now(), 99, 0)
		return err
	})
	if d := s.dev(t, "Ceiling light"); d.I("level") != 100 {
		t.Error("changed from another home")
	}
	n := s.a.DB.Int("SELECT COUNT(*) FROM states WHERE device_id=?", id)
	_, _ = s.a.DB.Run("UPDATE homes SET keep_days=0")
	say(true, 3, 8)
	if s.a.DB.Int("SELECT COUNT(*) FROM states WHERE device_id=?", id) != n {
		t.Error("history is written although nobody wants it")
	}
	s.forget()
	if s.a.DB.Int("SELECT COUNT(*) FROM states WHERE home_id=1") != 0 {
		t.Error("the history is still there")
	}
}

func TestExpiredCommandIsNeverSent(t *testing.T) {
	s := demo(t)
	_, _ = s.a.DB.Run("UPDATE homes SET link='bridge' WHERE id=1")
	id := s.dev(t, "Ceiling light").I("id")
	_, _ = s.a.DB.Run("UPDATE devices SET conn='{\"via\":\"mqtt\",\"set\":\"a\"}' WHERE id=?", id)
	rosa := s.who(t, "rosa", 1)
	send := func() {
		t.Helper()
		if _, err := s.try(rosa, false, speak.Want{Device: id}); err != nil {
			t.Fatal(err)
		}
	}
	send()
	_, _ = s.a.DB.Run("UPDATE commands SET expires_at=? WHERE device_id=?", platform.Now(), id)
	if c, err := s.fetch(1); err != nil || len(c) != 0 {
		t.Error("an old command was handed out", c, err)
	}
	s.expire()
	if n := s.a.DB.Int("SELECT COUNT(*) FROM commands WHERE device_id=? AND status='late'", id); n != 1 {
		t.Error("not marked as late", n)
	}
	if !s.dev(t, "Ceiling light").B("is_on") {
		t.Error("the page shows a wish as if it were true")
	}
	send()
	send() // replaces the first one
	c, err := s.fetch(1)
	if err != nil || len(c) != 1 || c[0].Life < 1 || c[0].Life > life {
		t.Fatal(c, err)
	}
	if c, _ := s.fetch(1); len(c) != 0 {
		t.Error("handed out twice")
	}
	var cmd Row
	_ = s.tx(func(db store) (err error) { cmd, err = s.done(db, 2, c[0].ID, true, ""); return })
	if cmd != nil {
		t.Error("another home confirmed it")
	}
	_ = s.tx(func(db store) (err error) { cmd, err = s.done(db, 1, c[0].ID, true, ""); return })
	if cmd == nil {
		t.Error("not confirmed")
	}
	_ = s.tx(func(db store) (err error) { cmd, err = s.done(db, 1, c[0].ID, false, "late answer"); return })
	if cmd != nil {
		t.Error("a second answer changed the result")
	}
}

func TestGuestDaysFollowTheClockOfTheHome(t *testing.T) {
	h := Row{"zone": "Europe/Berlin"}
	z := zone(h)
	// both nights on which the clock changes, next year or the one after
	for _, m := range []time.Month{time.March, time.October} {
		d := time.Date(time.Now().Year(), m+1, 0, 12, 0, 0, 0, z)
		for d.Weekday() != time.Sunday {
			d = d.AddDate(0, 0, -1)
		}
		if d.Before(time.Now().AddDate(0, 0, 1)) {
			d = time.Date(d.Year()+1, m+1, 0, 12, 0, 0, 0, z)
			for d.Weekday() != time.Sunday {
				d = d.AddDate(0, 0, -1)
			}
		}
		if d.After(time.Now().AddDate(1, 0, -2)) {
			continue
		}
		f, u, err := stay(h, d.Format("2006-01-02"), d.Format("2006-01-02"))
		want := map[time.Month]int64{time.March: 23, time.October: 25}[m]
		if err != nil || (u-f)/3600 != want || time.Unix(u, 0).In(z).Format("15:04") != "00:00" {
			t.Errorf("%s: %d hours, %v", d, (u-f)/3600, err)
		}
	}
	if _, _, err := stay(h, "2020-01-01", "2020-01-02"); err == nil {
		t.Error("a stay in the past")
	}
	if _, _, err := stay(h, "x", ""); err == nil {
		t.Error("no days")
	}
}

func TestModelAnswers(t *testing.T) {
	by := map[int64]speak.Device{1: {ID: 1, Kind: "light", Dims: true, State: speak.State{On: true, Level: 50}}, 2: {ID: 2, Kind: "heating", State: speak.State{On: true, Level: 200}}, 3: {ID: 3, Kind: "socket"}}
	for _, c := range []struct {
		in   string
		want []speak.Want
	}{
		{`{"wants":[{"device":1,"level":20}]}`, []speak.Want{{Device: 1, State: speak.State{On: true, Level: 20}}}},
		{"```json\n{\"wants\":[{\"device\":2,\"level\":21.5}]}\n```", []speak.Want{{Device: 2, State: speak.State{On: true, Level: 215}}}},
		{`{"wants":[{"device":3,"on":true}]}`, []speak.Want{{Device: 3, State: speak.State{On: true}}}},
		{`{"wants":[{"device":9,"on":true}]}`, nil},                         // not in the list
		{`{"wants":[{"device":3,"on":true},{"device":3,"on":false}]}`, nil}, // twice
		{`{"wants":[{"device":1,"level":1e300}]}`, nil},
		{`{"wants":[{"device":2,"on":false}]}`, nil},
		{`{"wants":"all"}`, nil}, {`}{`, nil}, {``, nil}, {`{"question":"Which one?"}`, nil},
	} {
		r := understand(c.in, by)
		if toJSON(r.Wants) != toJSON(c.want) || c.want == nil && r.Question == "" {
			t.Errorf("%s: %+v", c.in, r)
		}
	}
	if r := understand(`{"question":"Which one?"}`, by); !strings.Contains(r.Question, "The language model asks: Which one?") {
		t.Error(r.Question)
	}
}
