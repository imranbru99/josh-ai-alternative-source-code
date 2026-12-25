package app

import (
	"context"
	"database/sql"
	"encoding/json"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/imranbru99/josh-ai-alternative-source-code/internal/agent"
	"github.com/imranbru99/josh-ai-alternative-source-code/internal/platform"
)

// Row and ctx shorten the platform names.
type (
	Row = platform.Row
	ctx = platform.Ctx
)

const schema = `
CREATE TABLE IF NOT EXISTS homes(id INTEGER PRIMARY KEY AUTOINCREMENT, workspace_id INTEGER NOT NULL, name TEXT NOT NULL, address TEXT NOT NULL DEFAULT '', zone TEXT NOT NULL DEFAULT 'UTC',
 stage TEXT NOT NULL DEFAULT 'plan', link TEXT NOT NULL DEFAULT 'sim', door_until INTEGER NOT NULL DEFAULT 0, door_mode TEXT NOT NULL DEFAULT '', door_note TEXT NOT NULL DEFAULT '', keep_days INTEGER NOT NULL DEFAULT 7,
 use_model INTEGER NOT NULL DEFAULT 0, created_by INTEGER NOT NULL DEFAULT 0, created_at INTEGER NOT NULL, handed_at INTEGER NOT NULL DEFAULT 0, lived_at INTEGER NOT NULL DEFAULT 0);
CREATE INDEX IF NOT EXISTS ix_homes ON homes(workspace_id,id);
CREATE TABLE IF NOT EXISTS rooms(id INTEGER PRIMARY KEY AUTOINCREMENT, home_id INTEGER NOT NULL, floor TEXT NOT NULL DEFAULT '', name TEXT NOT NULL, aka TEXT NOT NULL DEFAULT '', x INTEGER NOT NULL DEFAULT 0, y INTEGER NOT NULL DEFAULT 0, w INTEGER NOT NULL DEFAULT 8, h INTEGER NOT NULL DEFAULT 6);
CREATE INDEX IF NOT EXISTS ix_rooms ON rooms(home_id);
CREATE TABLE IF NOT EXISTS devices(id INTEGER PRIMARY KEY AUTOINCREMENT, home_id INTEGER NOT NULL, room_id INTEGER NOT NULL DEFAULT 0, type_id INTEGER NOT NULL DEFAULT 0, name TEXT NOT NULL, aka TEXT NOT NULL DEFAULT '', kind TEXT NOT NULL,
 dims INTEGER NOT NULL DEFAULT 0, apart INTEGER NOT NULL DEFAULT 0, lo INTEGER NOT NULL DEFAULT 0, hi INTEGER NOT NULL DEFAULT 0, serial TEXT NOT NULL DEFAULT '', wiring TEXT NOT NULL DEFAULT '', place TEXT NOT NULL DEFAULT '', installed TEXT NOT NULL DEFAULT '', warranty TEXT NOT NULL DEFAULT '',
 conn TEXT NOT NULL DEFAULT '', px INTEGER NOT NULL DEFAULT 0, py INTEGER NOT NULL DEFAULT 0, is_on INTEGER NOT NULL DEFAULT 0, level INTEGER NOT NULL DEFAULT 0, gone INTEGER NOT NULL DEFAULT 0, seen_at INTEGER NOT NULL DEFAULT 0, seen_n INTEGER NOT NULL DEFAULT 0, rev INTEGER NOT NULL DEFAULT 1);
CREATE INDEX IF NOT EXISTS ix_devices ON devices(home_id);
CREATE TABLE IF NOT EXISTS scenes(id INTEGER PRIMARY KEY AUTOINCREMENT, home_id INTEGER NOT NULL, name TEXT NOT NULL, note TEXT NOT NULL DEFAULT '', by_company INTEGER NOT NULL DEFAULT 0);
CREATE INDEX IF NOT EXISTS ix_scenes ON scenes(home_id);
CREATE TABLE IF NOT EXISTS scene_items(scene_id INTEGER NOT NULL, device_id INTEGER NOT NULL, is_on INTEGER NOT NULL DEFAULT 0, level INTEGER NOT NULL DEFAULT 0, fixed INTEGER NOT NULL DEFAULT 0, lo INTEGER NOT NULL DEFAULT 0, hi INTEGER NOT NULL DEFAULT 0, PRIMARY KEY(scene_id,device_id));
CREATE TABLE IF NOT EXISTS proofs(id INTEGER PRIMARY KEY AUTOINCREMENT, home_id INTEGER NOT NULL, device_id INTEGER NOT NULL, step TEXT NOT NULL, value INTEGER NOT NULL DEFAULT 0, result TEXT NOT NULL, reason TEXT NOT NULL DEFAULT '', user_id INTEGER NOT NULL, at INTEGER NOT NULL);
CREATE INDEX IF NOT EXISTS ix_proofs ON proofs(home_id,device_id,step,id);
CREATE TABLE IF NOT EXISTS faults(id INTEGER PRIMARY KEY AUTOINCREMENT, home_id INTEGER NOT NULL, device_id INTEGER NOT NULL DEFAULT 0, title TEXT NOT NULL, status TEXT NOT NULL DEFAULT 'open', side TEXT NOT NULL, user_id INTEGER NOT NULL, created_at INTEGER NOT NULL, closed_at INTEGER NOT NULL DEFAULT 0);
CREATE INDEX IF NOT EXISTS ix_faults ON faults(home_id,status);
CREATE TABLE IF NOT EXISTS fault_notes(id INTEGER PRIMARY KEY AUTOINCREMENT, fault_id INTEGER NOT NULL, side TEXT NOT NULL, user_id INTEGER NOT NULL, body TEXT NOT NULL, at INTEGER NOT NULL);
CREATE INDEX IF NOT EXISTS ix_fnotes ON fault_notes(fault_id);
CREATE TABLE IF NOT EXISTS visits(id INTEGER PRIMARY KEY AUTOINCREMENT, home_id INTEGER NOT NULL, day TEXT NOT NULL, title TEXT NOT NULL, status TEXT NOT NULL DEFAULT 'planned', report TEXT NOT NULL DEFAULT '', user_id INTEGER NOT NULL, created_at INTEGER NOT NULL, done_at INTEGER NOT NULL DEFAULT 0);
CREATE INDEX IF NOT EXISTS ix_visits ON visits(home_id,day);
CREATE TABLE IF NOT EXISTS visit_parts(id INTEGER PRIMARY KEY AUTOINCREMENT, visit_id INTEGER NOT NULL, part_id INTEGER NOT NULL, part TEXT NOT NULL, qty INTEGER NOT NULL, device_id INTEGER NOT NULL DEFAULT 0);
CREATE TABLE IF NOT EXISTS residents(id INTEGER PRIMARY KEY AUTOINCREMENT, home_id INTEGER NOT NULL, user_id INTEGER NOT NULL, role TEXT NOT NULL, rooms TEXT NOT NULL DEFAULT '', from_at INTEGER NOT NULL DEFAULT 0, until_at INTEGER NOT NULL DEFAULT 0, created_at INTEGER NOT NULL, UNIQUE(home_id,user_id));
CREATE INDEX IF NOT EXISTS ix_residents ON residents(user_id);
CREATE TABLE IF NOT EXISTS joins(id INTEGER PRIMARY KEY AUTOINCREMENT, home_id INTEGER NOT NULL, hash TEXT NOT NULL UNIQUE, label TEXT NOT NULL DEFAULT '', role TEXT NOT NULL, rooms TEXT NOT NULL DEFAULT '', from_at INTEGER NOT NULL DEFAULT 0, until_at INTEGER NOT NULL DEFAULT 0, expires_at INTEGER NOT NULL, used_at INTEGER NOT NULL DEFAULT 0, user_id INTEGER NOT NULL);
CREATE TABLE IF NOT EXISTS actions(id INTEGER PRIMARY KEY AUTOINCREMENT, home_id INTEGER NOT NULL, user_id INTEGER NOT NULL DEFAULT 0, who TEXT NOT NULL, source TEXT NOT NULL, text TEXT NOT NULL DEFAULT '', at INTEGER NOT NULL, undone INTEGER NOT NULL DEFAULT 0);
CREATE INDEX IF NOT EXISTS ix_actions ON actions(home_id,id);
CREATE TABLE IF NOT EXISTS action_items(action_id INTEGER NOT NULL, device_id INTEGER NOT NULL, b_on INTEGER NOT NULL, b_level INTEGER NOT NULL, a_on INTEGER NOT NULL, a_level INTEGER NOT NULL, PRIMARY KEY(action_id,device_id));
CREATE INDEX IF NOT EXISTS ix_aitems ON action_items(device_id,action_id);
CREATE TABLE IF NOT EXISTS states(id INTEGER PRIMARY KEY AUTOINCREMENT, home_id INTEGER NOT NULL, device_id INTEGER NOT NULL, is_on INTEGER NOT NULL, level INTEGER NOT NULL, at INTEGER NOT NULL, action_id INTEGER NOT NULL DEFAULT 0);
CREATE INDEX IF NOT EXISTS ix_states ON states(device_id,at);
CREATE INDEX IF NOT EXISTS ix_states_home ON states(home_id,at);
CREATE TABLE IF NOT EXISTS proposals(hash TEXT PRIMARY KEY, home_id INTEGER NOT NULL, user_id INTEGER NOT NULL, step INTEGER NOT NULL, source TEXT NOT NULL, text TEXT NOT NULL, wants TEXT NOT NULL, revs TEXT NOT NULL, expires_at INTEGER NOT NULL);
CREATE TABLE IF NOT EXISTS commands(id INTEGER PRIMARY KEY AUTOINCREMENT, home_id INTEGER NOT NULL, device_id INTEGER NOT NULL, action_id INTEGER NOT NULL, is_on INTEGER NOT NULL, level INTEGER NOT NULL, status TEXT NOT NULL DEFAULT 'queued', note TEXT NOT NULL DEFAULT '', created_ms INTEGER NOT NULL, expires_at INTEGER NOT NULL, done_ms INTEGER NOT NULL DEFAULT 0);
CREATE INDEX IF NOT EXISTS ix_commands ON commands(status,home_id);
CREATE INDEX IF NOT EXISTS ix_commands_dev ON commands(device_id,id);
CREATE TABLE IF NOT EXISTS bridges(id INTEGER PRIMARY KEY AUTOINCREMENT, home_id INTEGER NOT NULL, name TEXT NOT NULL, secret TEXT NOT NULL, words TEXT NOT NULL, status TEXT NOT NULL DEFAULT 'waiting', count INTEGER NOT NULL DEFAULT 0, seen_at INTEGER NOT NULL DEFAULT 0, version TEXT NOT NULL DEFAULT '', created_at INTEGER NOT NULL);
CREATE TABLE IF NOT EXISTS pairings(id INTEGER PRIMARY KEY AUTOINCREMENT, home_id INTEGER NOT NULL, hash TEXT NOT NULL UNIQUE, expires_at INTEGER NOT NULL, bridge_id INTEGER NOT NULL DEFAULT 0, used_at INTEGER NOT NULL DEFAULT 0);
CREATE TABLE IF NOT EXISTS home_keys(id INTEGER PRIMARY KEY AUTOINCREMENT, home_id INTEGER NOT NULL, user_id INTEGER NOT NULL, name TEXT NOT NULL, hash TEXT NOT NULL UNIQUE, can_switch INTEGER NOT NULL DEFAULT 0, created_at INTEGER NOT NULL, last_used INTEGER NOT NULL DEFAULT 0);
CREATE TABLE IF NOT EXISTS home_log(id INTEGER PRIMARY KEY AUTOINCREMENT, home_id INTEGER NOT NULL, side TEXT NOT NULL, who TEXT NOT NULL, text TEXT NOT NULL, at INTEGER NOT NULL);
CREATE INDEX IF NOT EXISTS ix_home_log ON home_log(home_id,id);
CREATE TABLE IF NOT EXISTS requests(id INTEGER PRIMARY KEY AUTOINCREMENT, home_id INTEGER NOT NULL, kind TEXT NOT NULL, text TEXT NOT NULL, data TEXT NOT NULL DEFAULT '', status TEXT NOT NULL DEFAULT 'open', user_id INTEGER NOT NULL, created_at INTEGER NOT NULL, answered_at INTEGER NOT NULL DEFAULT 0);
CREATE TABLE IF NOT EXISTS company(workspace_id INTEGER PRIMARY KEY, phone TEXT NOT NULL DEFAULT '', email TEXT NOT NULL DEFAULT '', hours TEXT NOT NULL DEFAULT '', words TEXT NOT NULL DEFAULT '');
`

type service struct {
	a    *platform.App
	bg   context.Context
	sim  chan struct{}
	mu   sync.Mutex
	wait map[int64]chan struct{} // closed when a home has new commands
}

// Setup creates the tables, modules, pages and background work of the product.
func Setup(bg context.Context, a *platform.App) error {
	s := &service{a: a, bg: bg, sim: make(chan struct{}, 1), wait: map[int64]chan struct{}{}}
	if _, err := a.DB.Exec(schema); err != nil {
		return err
	}
	for _, r := range []*platform.Resource{
		{Key: "types", Title: "Device types", Singular: "device type", Icon: "layers", Order: "name", Desc: "The devices you build in. What you write about care goes into the handover book of every home that has one.",
			Check: func(_ *ctx, r Row) error {
				if n := r.I("check_months"); n < 0 || n > 120 {
					return platform.UserError("The time between checks must be from 0 to 120 months.")
				}
				return nil
			},
			Fields: []platform.Field{
				{Name: "name", Label: "Name", Type: "text", Required: true, List: true, Help: "For example: Dimmer module, 250 W"},
				{Name: "kind", Label: "Kind", Type: "select", Options: kinds, Default: "light", List: true},
				{Name: "care", Label: "Care, for the people who live there", Type: "textarea", Help: "Plain words. Printed in the handover book."},
				{Name: "check_months", Label: "Check every how many months", Type: "number", List: true, Help: "0 means no regular check."},
				{Name: "notes", Label: "Notes for your team", Type: "textarea", Help: "Not shown to residents."},
			}},
		{Key: "parts", Title: "Spare parts", Singular: "part", Icon: "folder", Order: "name", Desc: "What is on the shelf. Parts used on a visit are taken off the stock.",
			Check: func(_ *ctx, r Row) error {
				if r.I("stock") < 0 || r.I("low") < 0 {
					return platform.UserError("Stock cannot be below zero.")
				}
				return nil
			},
			Fields: []platform.Field{
				{Name: "name", Label: "Part", Type: "text", Required: true, List: true},
				{Name: "number", Label: "Order number", Type: "text", List: true},
				{Name: "stock", Label: "In stock", Type: "number", List: true},
				{Name: "low", Label: "Order again at", Type: "number", List: true},
				{Name: "shelf", Label: "Shelf", Type: "text", List: true},
			}},
	} {
		if err := a.AddResource(r); err != nil {
			return err
		}
	}
	s.homeRoutes()
	s.planRoutes()
	s.proofRoutes()
	s.sceneRoutes()
	s.careRoutes()
	s.livingRoutes()
	s.peopleRoutes()
	s.bridgeRoutes()
	s.apiRoutes()
	a.Dashboard = s.desk
	a.Starter = s.starter
	go s.simulate(bg)
	a.Every(bg, 10*time.Second, func(context.Context) { s.expire() })
	a.Every(bg, 10*time.Minute, func(context.Context) { s.forget() })
	return nil
}

// reader is a database or a transaction.
type reader interface {
	All(q string, args ...any) ([]Row, error)
	One(q string, args ...any) (Row, error)
	Int(q string, args ...any) int64
}

// store offers the same helpers inside a transaction.
type store struct{ tx *sql.Tx }

func (s store) All(q string, args ...any) ([]Row, error) {
	rows, err := s.tx.Query(q, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	cols, err := rows.Columns()
	if err != nil {
		return nil, err
	}
	out := []Row{}
	for rows.Next() {
		vals, ptrs := make([]any, len(cols)), make([]any, len(cols))
		for i := range vals {
			ptrs[i] = &vals[i]
		}
		if err := rows.Scan(ptrs...); err != nil {
			return nil, err
		}
		r := Row{}
		for i, c := range cols {
			if b, ok := vals[i].([]byte); ok {
				r[c] = string(b)
			} else {
				r[c] = vals[i]
			}
		}
		out = append(out, r)
	}
	return out, rows.Err()
}

func (s store) One(q string, args ...any) (Row, error) {
	rs, err := s.All(q, args...)
	if err != nil || len(rs) == 0 {
		return nil, err
	}
	return rs[0], nil
}

func (s store) Int(q string, args ...any) int64 {
	var n sql.NullInt64
	if s.tx.QueryRow(q, args...).Scan(&n) != nil {
		return 0
	}
	return n.Int64
}

func (s store) Run(q string, args ...any) error { _, err := s.tx.Exec(q, args...); return err }

func (s store) Changed(q string, args ...any) (int64, error) {
	r, err := s.tx.Exec(q, args...)
	if err != nil {
		return 0, err
	}
	return r.RowsAffected()
}

func (s store) Insert(table string, r Row) (int64, error) {
	cols, marks, args := []string{}, []string{}, []any{}
	for k, v := range r {
		cols, marks, args = append(cols, k), append(marks, "?"), append(args, v)
	}
	res, err := s.tx.Exec("INSERT INTO "+table+"("+strings.Join(cols, ",")+") VALUES("+strings.Join(marks, ",")+")", args...)
	if err != nil {
		return 0, err
	}
	return res.LastInsertId()
}

// tx runs fn in a transaction. fn must only use the store it is given: asking the pool for a second connection could wait forever.
func (s *service) tx(fn func(store) error) error {
	t, err := s.a.DB.Begin()
	if err != nil {
		return err
	}
	defer func() { _ = t.Rollback() }()
	if err := fn(store{t}); err != nil {
		return err
	}
	return t.Commit()
}

func note(format string) error { return platform.UserError(format) }

func toJSON(v any) string { b, _ := json.Marshal(v); return string(b) }

func jsonInto(s string, v any) error { return json.Unmarshal([]byte(s), v) }

func ids(s string) []int64 {
	out := []int64{}
	_ = json.Unmarshal([]byte(s), &out)
	return out
}

// clean makes a one-line text of at most n characters.
func clean(n int, s string) string {
	s = strings.Map(func(r rune) rune {
		if r < 32 || r == 127 || r >= 0x202a && r <= 0x202e || r >= 0x2066 && r <= 0x2069 { // no control characters, no signs that turn text around
			return ' '
		}
		return r
	}, strings.ToValidUTF8(s, ""))
	return platform.Trunc(n, strings.Join(strings.Fields(s), " "))
}

// block keeps line breaks.
func block(n int, s string) string {
	s = strings.ReplaceAll(strings.ToValidUTF8(s, ""), "\r", "")
	return platform.Trunc(n, strings.TrimSpace(strings.Map(func(r rune) rune {
		if r < 32 && r != '\n' && r != '\t' {
			return -1
		}
		return r
	}, s)))
}

func list(s string) []string {
	out := []string{}
	for _, x := range strings.Split(s, ",") {
		if x = strings.TrimSpace(x); x != "" && !slices.Contains(out, x) {
			out = append(out, x)
		}
	}
	return out
}

func zone(h Row) *time.Location {
	if z, err := time.LoadLocation(h.S("zone")); err == nil {
		return z
	}
	return time.UTC
}

func (s *service) model(ws int64) agent.Model {
	t := 0.
	w, _ := s.a.DB.One("SELECT * FROM workspaces WHERE id=?", ws)
	if w.S("llm_base") != "" && w.S("llm_model") != "" {
		return agent.Model{Base: w.S("llm_base"), Name: w.S("llm_model"), Key: s.a.Open(w.S("llm_key")), AllowPrivate: s.a.Cfg.AllowPrivateNet, Temperature: &t, MaxTokens: 700}
	}
	return agent.Model{Base: s.a.Cfg.LLMBase, Name: s.a.Cfg.LLMModel, Key: s.a.Cfg.LLMKey, AllowPrivate: true, Temperature: &t, MaxTokens: 700}
}

// changed wakes the pages of the people who live in a home. It carries no content.
func (s *service) changed(home int64) { s.a.Hub.Publish(topic(home), "changed", Row{}) }

func topic(home int64) string { return "living:" + Row{"n": home}.S("n") }

// log writes a line that the residents of a home can read.
func (s *service) log(db store, home int64, side, who, text string) error {
	_, err := db.Insert("home_log", Row{"home_id": home, "side": side, "who": who, "text": text, "at": platform.Now()})
	return err
}
