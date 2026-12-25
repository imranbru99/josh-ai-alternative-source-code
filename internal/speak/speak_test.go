package speak

import (
	"fmt"
	"slices"
	"strings"
	"testing"
	"time"
	_ "time/tzdata"
)

func house() House {
	z, _ := time.LoadLocation("Europe/Amsterdam")
	return House{
		Now: time.Date(2026, 5, 12, 21, 0, 0, 0, z),
		Rooms: []Room{{1, []string{"Kitchen"}, "Ground floor"}, {2, []string{"Hall", "hallway"}, "Ground floor"}, {3, []string{"Living room", "lounge"}, "Ground floor"},
			{4, []string{"Bedroom"}, "Upstairs"}, {5, []string{"غرفة"}, "Upstairs"}, {6, []string{"İpek room"}, "Upstairs"}},
		Devices: []Device{
			{ID: 1, Room: 1, Names: []string{"Ceiling light"}, Kind: "light", Dims: true, State: State{true, 80}},
			{ID: 2, Room: 1, Names: []string{"Counter strip"}, Kind: "light", Dims: true, State: State{true, 50}},
			{ID: 3, Room: 2, Names: []string{"Hall lamp"}, Kind: "light", State: State{true, 0}},
			{ID: 4, Room: 3, Names: []string{"Reading lamp"}, Kind: "light", Dims: true, State: State{false, 40}},
			{ID: 5, Room: 3, Names: []string{"Garden blind"}, Kind: "blind", State: State{false, 100}},
			{ID: 6, Room: 3, Names: []string{"Floor heating"}, Kind: "heating", Lo: 160, Hi: 230, State: State{true, 205}},
			{ID: 7, Room: 4, Names: []string{"Bedroom radiator"}, Kind: "heating", Lo: 150, Hi: 210, State: State{true, 180}},
			{ID: 8, Room: 4, Names: []string{"Ceiling light"}, Kind: "light", Dims: true, State: State{false, 60}},
			{ID: 9, Room: 2, Names: []string{"Front door"}, Kind: "lock", State: State{true, 0}},
			{ID: 10, Names: []string{"Garage door"}, Kind: "garage"},
			{ID: 11, Names: []string{"House alarm"}, Kind: "alarm"},
			{ID: 12, Room: 1, Names: []string{"Coffee maker"}, Kind: "socket", State: State{true, 0}},
			{ID: 13, Room: 1, Names: []string{"Fridge"}, Kind: "socket", Apart: true, State: State{true, 0}},
			{ID: 14, Room: 5, Names: []string{"مصباح"}, Kind: "light", Dims: true, State: State{true, 70}},
			{ID: 15, Room: 6, Names: []string{"Kitap ışığı"}, Kind: "light", State: State{true, 0}},
		},
		Scenes: []Scene{{1, []string{"Evening"}}, {2, []string{"Movie night"}}, {3, []string{"Leaving"}}},
		Then: func(t time.Time) (map[int64]State, bool) {
			if t.Day() != 11 {
				return nil, false
			}
			if t.Hour() < 18 {
				return map[int64]State{1: {false, 10}}, true
			}
			return map[int64]State{1: {true, 30}, 4: {true, 25}, 6: {true, 210}, 9: {false, 0}}, true
		},
	}
}

func short(r Result) string {
	switch {
	case r.Undo:
		return "undo"
	case r.Scene > 0:
		return fmt.Sprintf("scene %d", r.Scene)
	case r.Question != "":
		return "?"
	case r.Answer != "":
		return "="
	}
	out := []string{}
	for _, w := range r.Wants {
		on := "-"
		if w.On {
			on = "+"
		}
		out = append(out, fmt.Sprintf("%d%s%d", w.Device, on, w.Level))
	}
	slices.Sort(out)
	return strings.Join(out, " ")
}

func TestSentences(t *testing.T) {
	for in, want := range map[string]string{
		"a bit darker in the kitchen":                         "1+65 2+35",
		"Make it a bit darker in the kitchen, please":         "1+65 2+35",
		"everything off except the hall":                      "1-80 12-0 14-70 15-0 2-50",
		"everything off except the hall and the kitchen":      "14-70 15-0",
		"turn everything off but not the kitchen":             "14-70 15-0 3-0",
		"everything off apart from the coffee maker":          "1-80 14-70 15-0 2-50 3-0",
		"same as yesterday evening":                           "1+30 4+25 6+210",
		"same as yesterday at 19:30 in the kitchen":           "1+30",
		"same as yesterday at 7 in the evening":               "1+30 4+25 6+210",
		"same as yesterday at 7":                              "1-10",
		"like it was last night":                              "1+30 4+25 6+210",
		"same as last night":                                  "1+30 4+25 6+210",
		"same as yesterday":                                   "?",
		"same as this evening at 23":                          "?",
		"kitchen lights to 20%":                               "1+20 2+20",
		"dim the counter strip to thirty five percent":        "2+35",
		"reading lamp on":                                     "4+40",
		"turn on the reading lamp and close the garden blind": "4+40 5-0",
		"close the blinds and turn on the reading lamp":       "4+40 5-0",
		"set the living room to 21.5 degrees":                 "6+215",
		"living room 21,5 °C":                                 "6+215",
		"living room warmer":                                  "6+215",
		"set the living room to 40 degrees":                   "6+230",
		"living room":                                         "?",
		"living room 20":                                      "?",
		"ceiling light off":                                   "?",
		"ceiling light in the kitchen off":                    "1-80",
		"bedroom ceiling light on":                            "8+60",
		"lights off":                                          "?",
		"all lights off":                                      "1-80 14-70 15-0 2-50 3-0",
		"lights off upstairs":                                 "14-70 15-0",
		"turn on the lights on the ground floor":              "4+40",
		"unlock the front door":                               "9-0",
		"open the front door":                                 "?",
		"open the garage door":                                "10+0",
		"arm the alarm":                                       "11+0",
		"open everything":                                     "=",
		"evening":                                             "scene 1",
		"movie night please":                                  "scene 2",
		"evening except the kitchen":                          "?",
		"undo that":                                           "undo",
		"don't turn off the kitchen lights":                   "?",
		"turn off the kitchen lights in ten minutes":          "?",
		"turn off the kitchen lights at 23:00":                "?",
		"lights on at 7 in the kitchen":                       "?",
		"turn the kitchen lights on and off":                  "?",
		"everything of":                                       "=x",
		"turn off the basement":                               "?",
		"kitchen fridge off":                                  "13-0",
		"kitchen off":                                         "1-80 12-0 2-50",
		"مصباح off":                                           "14-70",
		"kitap ışığı off":                                     "15-0",
		"KİTAP IŞIĞI off":                                     "?",
		"make the reading lamp half as bright":                "?",
		"are the kitchen lights on":                           "=",
		"what is on":                                          "=",
		"kitchen and hall lights off":                         "1-80 2-50 3-0",
		"dim":                                                 "?",
		"brighter by 10 in the kitchen":                       "1+90 2+60",
		"make the kitchen 10 percent darker":                  "1+70 2+40",
		"garden blind half closed":                            "5-50",
		"heating down":                                        "?",
		"all heating down":                                    "6+195 7+170",
		"set the kitchen lights to 300 percent":               "?",
		"":                                                    "?",
		"!!!":                                                 "?",
	} {
		h := house()
		r := Read(in, h)
		got := short(r)
		if want == "=x" {
			want = "?"
		}
		if got != want {
			t.Errorf("%q\n  want %s\n  got  %s  (%s%s) %v", in, want, got, r.Question, r.Answer, r.Choices)
		}
	}
}

// Every choice that is offered must itself be understood.
func TestChoices(t *testing.T) {
	for _, in := range []string{"lights off", "ceiling light off", "same as yesterday", "open the front door", "lights on at 7 in the kitchen", "reading lamp on at 7", "blinds 50 percent",
		"heating down", "heating warmer", "kichen lights off", "evening except the kitchen", "make the lights a bit brighter", "heating down by 1.5"} {
		h := house()
		h.Devices = append(h.Devices, Device{ID: 20, Room: 4, Names: []string{"Bedroom blind"}, Kind: "blind"})
		r := Read(in, h)
		if len(r.Choices) == 0 && in != "lights on at 7 in the kitchen" {
			t.Errorf("%q: no choices: %s%s %v", in, r.Question, r.Answer, r.Wants)
		}
		for _, c := range r.Choices {
			if x := Read(c, h); x.Question != "" {
				t.Errorf("%q -> %q is not clear: %s", in, c, x.Question)
			}
		}
	}
}

func TestHere(t *testing.T) {
	h := house()
	h.Here = 1
	if g := short(Read("lights off", h)); g != "1-80 2-50" {
		t.Error(g)
	}
	if g := short(Read("ceiling light off", h)); g != "1-80" {
		t.Error(g)
	}
}

// No sentence about a group may reach a lock, a garage door or an alarm.
func TestGroupsLeaveSensitiveAlone(t *testing.T) {
	h := house()
	for _, in := range []string{"everything off", "everything on", "open everything", "close everything", "all off", "everything up", "whole house off", "open the hall", "hall off", "ground floor off", "open the whole house", "same as yesterday evening", "everything 50 percent"} {
		for _, w := range Read(in, h).Wants {
			if Sensitive(h.device(w.Device).Kind) {
				t.Errorf("%q reaches %s", in, h.device(w.Device).Names[0])
			}
		}
	}
}

func TestSpeakable(t *testing.T) {
	for n, want := range map[string]bool{"Off": false, "Everything": false, "the": false, "Not": false, "Kitchen": true, "Ceiling light": true, "Garage door": true, "7": false, "": false, "🙂": false, "All off": false, "Do not turn off": false} {
		if Speakable(n) != want {
			t.Errorf("%q", n)
		}
	}
}

func TestOddText(t *testing.T) {
	h := house()
	for _, in := range []string{strings.Repeat("İ", 5000), "\x00\xff\xfe", "ⱥ off", strings.Repeat("kitchen ", 59), "-5 degrees living room", "9999999999999999999999 percent kitchen", "NaN percent kitchen lights", "inf degrees living room", "1e5 kitchen", strings.Repeat("9", 400) + " degrees living room"} {
		for _, w := range Read(in, h).Wants {
			if d := h.device(w.Device); d.Hi > 0 && (w.Level < d.Lo || w.Level > d.Hi) {
				t.Errorf("%.40q leaves the limits: %d", in, w.Level)
			}
		}
	}
}

func FuzzRead(f *testing.F) {
	f.Add("everything off except the hall")
	f.Add("set the living room to 21.5 degrees and unlock the front door")
	f.Fuzz(func(t *testing.T, s string) {
		h := house()
		for _, w := range Read(s, h).Wants {
			d := h.device(w.Device)
			if d.Kind == "heating" && (w.Level < d.Lo || w.Level > d.Hi) || d.Kind == "light" && (w.Level < 0 || w.Level > 100) {
				t.Fatalf("%q: %v", s, w)
			}
		}
	})
}
