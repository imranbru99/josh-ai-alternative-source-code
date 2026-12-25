// Package app contains the product modules.
package app

import "github.com/imranbru99/josh-ai-alternative-source-code/internal/platform"

// Brand is the product description used on every page.
var Brand = platform.Brand{
	Name: "Lintel", Tagline: "The home, looked after for life",
	Description: "Lintel is self-hosted software for companies that plan and look after connected homes, and for the people who live in them. Draw the plan, prove every device, hand over a printed book. After that the home belongs to its residents: they speak or tap, and the company sees nothing until they open the door.",
	Repo:        "https://github.com/imranbru99/josh-ai-alternative-source-code",
	Features: []platform.Feature{
		{Icon: "layers", Title: "A drawn plan", Text: "Floors and rooms on squared paper, every device in its place, with wiring notes, serial number and warranty."},
		{Icon: "check", Title: "Proof for every device", Text: "A commissioning list with measured values. The program times the answer of each device itself. Exceptions need a reason, and the residents read it."},
		{Icon: "book", Title: "A handover book", Text: "Rooms, devices, measured values, care and scenes on paper, for the drawer in the hall."},
		{Icon: "chat", Title: "Plain sentences", Text: "“A bit darker in the kitchen”, “everything off except the hall”, “same as yesterday evening”. Fixed rules read them with the names of that home, and show every change before it happens."},
		{Icon: "play", Title: "Scenes within bounds", Text: "The company sets what must stay, the residents change the rest. A new scene starts with the home as it is now."},
		{Icon: "shield", Title: "A second yes", Text: "Locks, garage doors, alarms and heating limits always ask twice. Guests, programs, unclear sentences and language models never reach them."},
		{Icon: "home", Title: "A door that residents open", Text: "Remote help for one, four or 24 hours, to look or to change. Everything the company does is written down for the people who live there."},
		{Icon: "users", Title: "Guests with an end", Text: "Only the rooms you choose, only until the day you choose, on the clock of the home."},
		{Icon: "gear", Title: "Care for years", Text: "Visits, faults with their history, spare parts on the shelf, warranties that are about to end."},
		{Icon: "bolt", Title: "A bridge in the home", Text: "A small program that only connects outwards. It speaks MQTT and plain HTTP with devices and never repeats an old order after a break."},
	},
	FAQ: []platform.QA{
		{Q: "Which devices work with it?", A: "The bridge speaks MQTT and plain HTTP, so it can reach devices and gateways that offer one of them. It was tested with the practice devices that come with the program, not with products of any maker. Try each model on your bench before you build it in."},
		{Q: "Can I try it without any device?", A: "Yes. Every new home is simulated until you connect a bridge. You can also start “bridge practice”, which plays two lights, a thermostat and a relay."},
		{Q: "What can the company see after the handover?", A: "The plan, the technical notes, faults and visits. Not what is on, not the history, not the sentences. The residents can open the door for a limited time, and read afterwards what was done."},
		{Q: "Do I need a language model?", A: "No. Fixed rules understand the sentences. If a company connects a model and the residents allow it, they can ask it when the rules do not understand. Its answer is only a proposal, passes the same checks and never includes locks, garage doors or alarms."},
		{Q: "What happens with my voice?", A: "The page uses the speech recognition of your browser, if it has one. Some browsers send the sound to their maker for that. This server only receives the text, and nothing happens before you press the microphone."},
		{Q: "Does it work when the internet is down?", A: "Switches on the wall keep working, because Lintel does not sit between them and the lamp. The pages need the server. Orders that could not be delivered within 30 seconds are dropped, not carried out later."},
		{Q: "Can I build rules like “if it rains, close the blinds”?", A: "No. Lintel has scenes that a person starts, and no automatic rules or timers."},
		{Q: "Is it connected to Josh.ai?", A: "No. Lintel is independent software. It is not made or endorsed by the makers of Josh.ai."},
	},
	Plans: []platform.Plan{
		{Key: "free", Name: "Workbench", Blurb: "For trying it out or for your own house.", Limits: map[string]int64{"homes": 3, "asks": 100, "seats": 3}, Perks: []string{"3 homes", "3 colleagues", "100 questions to a model a month", "Residents and guests are free"}},
		{Key: "practice", Name: "Company", Blurb: "For a firm with its own vans.", Price: 4900, Limits: map[string]int64{"homes": 40, "asks": 3000, "seats": 12}, Perks: []string{"40 homes", "12 colleagues", "3,000 questions to a model a month", "Residents and guests are free"}},
		{Key: "region", Name: "Region", Blurb: "For several branches.", Price: 14900, Limits: map[string]int64{"homes": -1, "asks": -1, "seats": -1}, Perks: []string{"Unlimited homes", "Unlimited colleagues", "Unlimited questions to a model", "Residents and guests are free"}},
	},
	Nav: []platform.NavItem{
		{Href: "/app/homes", Label: "Homes", Icon: "layers", Min: "viewer"}, {Href: "/app/care", Label: "Care", Icon: "check", Min: "viewer"}, {Href: "/app/parts", Label: "Spare parts", Icon: "folder", Min: "viewer"}, {Href: "/app/types", Label: "Device types", Icon: "plug", Min: "viewer"}, {Href: "/app/company", Label: "Company card", Icon: "book", Min: "manager"},
	},
	Metrics:   map[string]string{"asks": "questions to a model"},
	About:     []string{"A lintel is the beam above a door. Nobody looks at it, and it carries the wall for a hundred years.", "Homes with many devices often work on the day of the handover and slowly fall apart after it. The plan is lost, nobody knows which module sits behind which wall, and the installer still has a key to everything. We wanted one place for the whole life of a home, and a clear line: before the handover it is a building site, after it, it is somebody's home."},
	DocsIntro: "Read your homes and faults with a key of the company. Residents make their own keys for their home.",
}
