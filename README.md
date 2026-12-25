<p align="center"><img src="web/static/icon.svg" width="72" alt="Lintel logo"></p>
<h1 align="center">Lintel: Josh.ai alternative in Go</h1>
<p align="center">Self-hosted software for companies that plan and look after smart homes, and for the people who live in them.<br>Full source code: public site, user panel, team roles, billing, support desk and admin.</p>

![A sentence and the exact list of lamps it would switch off, above the drawn plan of the home](docs/screenshots/offer.jpg)

## What it does

Josh.ai is voice and app control for homes that professional installers build. Lintel covers the same work from the first drawing to the visit ten years later. The company keeps the technical side of many homes. From the day of the handover, what happens inside a home belongs to its residents.

- **Plan**: draw floors and rooms on squared paper, drag devices to their place, and note breaker, wiring, serial number and warranty
- **Commission**: a list of measured values for every device. The program times the answers itself. What stays open needs a reason from a manager
- **Hand over**: one link for the first resident and a printable book with plan, devices, measured values and care. The test history is deleted
- **Live in**: buttons, scenes and plain sentences such as “a bit darker in the kitchen”, “everything off except the hall” or “same as yesterday evening”. You see every device that would change before anything happens, and you can take a change back
- **Scenes within bounds**: the company fixes what must stay or sets a range. Residents change the rest
- **Guests**: chosen rooms, from a first to a last day on the clock of the home
- **Look after**: visits, faults with their history, spare parts with stock, checks and warranties that are due
- **Bridge**: a small program in the home that speaks MQTT and plain HTTP and only connects outwards
- **Simulated homes**: the server plays the devices, so everything can be tried without hardware

| Commissioning with measured values | Handover book |
| --- | --- |
| ![Steps of a lamp with result, value, name and day](docs/screenshots/proofs.jpg) | ![Printable book with the plan of the house](docs/screenshots/book.jpg) |

| Drawing the plan | The second question for a lock |
| --- | --- |
| ![Rooms with handles on squared paper](docs/screenshots/plan.jpg) | ![Are you sure? Front door, locked to unlocked](docs/screenshots/sure.jpg) |

| The door for the installer | The company in a home with an open door |
| --- | --- |
| ![Open the door for 1, 4 or 24 hours, and what the company did](docs/screenshots/door.jpg) | ![Mill Cottage with its lamps, and a note from the residents](docs/screenshots/look.jpg) |

| A scene and its bounds | History, for the family only |
| --- | --- |
| ![Devices of the scene Evening with their ranges](docs/screenshots/scene.jpg) | ![Who changed what, and switches on the wall](docs/screenshots/history.jpg) |

| Work of the company | Home page |
| --- | --- |
| ![Homes in four stages, open faults, next visits and parts to order](docs/screenshots/desk.jpg) | ![Home page](docs/screenshots/home.jpg) |

| Billing | Team | Administration |
| --- | --- | --- |
| ![Plans, usage and invoices](docs/screenshots/billing.jpg) | ![Members and roles](docs/screenshots/team.jpg) | ![Platform overview](docs/screenshots/admin.jpg) |

<img src="docs/screenshots/mobile.jpg" width="280" alt="A sentence and its preview on a phone">

## Who sees what after the handover

| | Company | Residents | Guest |
| --- | --- | --- | --- |
| Plan, wiring, serial numbers | Yes | In the book | No |
| What is on right now | Only with an open door | Yes | In the chosen rooms |
| History and sentences | No | Yes, as long as they keep it | No |
| Locks, garage doors, alarm | No, not even with an open door | With a second yes | No |
| Heating limits | Can ask for a change | The head of the home decides, with a second yes | No |

The server checks these rules in one place for pages, sentences, scenes, keys and language models. The head of the home opens the door for 1, 4 or 24 hours, and everything the company does is written down there. Whoever runs the server can still read its database.

## Try the demo

After the quick start below, sign in as one of the residents with the password `demo-pass-2026`:

| Account | Part |
| --- | --- |
| `rosa@demo.test` | Head of the House on Quarry Lane |
| `tom@demo.test` | Lives there too |
| `nina@demo.test` | Guest with two rooms |
| `abena@demo.test` | Has a new home to accept |
| `george@demo.test` | Has opened the door for the installer |

`owner@demo.test` shows the same homes from the side of the company.

## The bridge

Practise with the devices that come with it. In the project folder, start the practice home:

```bash
go build -o bin/bridge ./cmd/bridge
bin/bridge practice
```

It has a small MQTT broker on port 1883 with `practice/lamp1` and `practice/lamp2`. In the demo, open **Homes**, then “Apartment 5, Tannery Court”, and put this under **Connection** on the page of the track lights:

```json
{"via":"mqtt","set":"practice/lamp1/set","state":"practice/lamp1","key":"state",
 "set_level":"practice/lamp1/brightness","level_key":"brightness","scale":255}
```

Make a code on the **Bridge** page, then connect and start:

```bash
bin/bridge pair -server http://127.0.0.1:8080 -code YOUR-CODE -mqtt mqtt://127.0.0.1:1883
bin/bridge run
```

Compare the words on both screens and confirm. Now **The home now** moves the practice lamp, and `curl http://127.0.0.1:8090/all` shows it.

- A code works once, for ten minutes. If two programs use it, both are refused
- Every request is signed and numbered, so a copy of an old one is worthless
- An order lives for 30 seconds. After a break it is dropped, never repeated
- Passwords of devices stay in `bridge.json` in the home
- Devices are only reached at private addresses

**Tested devices:** only the practice devices in this repository, over MQTT and HTTP. No product of any maker was tested, and none is promised to work. Many devices that offer MQTT or simple HTTP commands can be described with the fields on the `/docs` page.

## Example: a sentence from a program

A resident makes a key under **Settings** of the home. This only asks what would change:

```bash
curl http://127.0.0.1:8080/api/v1/home/say \
  -H "Authorization: Bearer $HOME_KEY" \
  -H "Content-Type: application/json" \
  -d '{"text":"a bit darker in the kitchen","do":false}'
```

With `"do":true` a clear sentence is carried out. Locks, garage doors and alarms never move this way. More examples are on the `/docs` page.

## Business features in every workspace

| Area | What is included |
| --- | --- |
| Public site | Home, features, pricing, about, FAQ, blog, contact, status, API docs, terms, privacy, sitemap |
| Accounts | Sign-up, sign-in, password reset, device list, rate limits |
| Teams | Several workspaces per user, email invitations, seat limits |
| Billing | Plans with enforced limits, invoices, manual payment approval, Stripe Checkout with signed webhooks |
| Support | Ticket threads between customers and staff |
| API | REST API, scoped keys (read-only or read and write), 120 requests a minute per key |
| Data | Search, filters and CSV export in every module |
| Administration | Users, workspaces, invoices, support desk, messages, blog, email log, audit log, settings |
| Live updates | Notifications over server-sent events |

## Roles

| Role | Access |
| --- | --- |
| Owner | Everything in the workspace, including plan and payments |
| Manager | Team, API keys, model connection, activity log, all modules |
| Editor | Create and change records, start work |
| Viewer | Read and export |
| Support (platform) | Users and workspaces (read), tickets, contact messages |
| Administrator (platform) | The whole installation |

## Quick start

You need Go 1.27 or newer, or Docker.

```bash
git clone https://github.com/imranbru99/josh-ai-alternative-source-code.git
cd josh-ai-alternative-source-code
go run . -demo
```

Open http://127.0.0.1:8080 and sign in with `owner@demo.test` and `demo-pass-2026`. The same password works for `admin@`, `support@`, `manager@`, `editor@` and `viewer@demo.test`. The `-demo` flag is for local testing only.

### Production

```bash
cp .env.example .env
# set BASE_URL, ADMIN_EMAIL and ADMIN_PASSWORD in .env
docker compose up -d --build
```

Put a reverse proxy with HTTPS in front of port 8080 and set `TRUST_PROXY=true` in `.env`, so that limits count each visitor and not the proxy. The proxy has to add the visitor's address to `X-Forwarded-For`, and port 8080 should be reachable only through it. Back up the `data` volume: it holds the database and the encryption key.

## Connecting a language model

A model is optional. Fixed rules read the sentences, and everything else works without one. If the company connects a model **and** the head of the home allows it, residents can ask it when the rules do not understand a sentence. It gets the sentence, the room and the names of rooms and devices, without their states. Locks, garage doors, alarms and sensors are not in its list. Its answer has the same form as the one of the rules, passes the same checks, and still needs a yes.

Set it for the whole server with `LLM_BASE_URL`, `LLM_API_KEY` and `LLM_MODEL`, or per workspace under **Settings**. Keys are stored encrypted with AES-GCM.

To let workspaces use a model on a private address, set `ALLOW_PRIVATE_NETWORK=true`. It is off by default so that users cannot reach your internal network.

## Technology

- Go with the standard library HTTP server, router and templates
- SQLite in WAL mode through a pure Go driver, so there is no CGO and no separate database
- Server-rendered pages with a small amount of plain JavaScript, no front-end build step
- One binary with every template and asset embedded
- PBKDF2 password hashing, cross-origin request protection, content security policy, private-address blocking for outgoing requests

```
main.go              start-up and shutdown
internal/platform    accounts, roles, billing, support, administration, module engine
internal/agent       model client and network safety
internal/app         product modules
internal/speak       the rules that read sentences
internal/bridge      what the bridge and the server say to each other
internal/mqtt        small MQTT client and practice broker
cmd/bridge           the program for the home
web                  templates, styles, scripts
```

Run the checks with `go vet ./... && go test ./...`.

## Known limits

- One server process per database. SQLite suits small and medium teams, not multi-server clusters.
- Paid plans last one month and are renewed by a new payment. There is no automatic card renewal.
- The Docker files are provided as a starting point and were not run in the release checks.
- Stripe and email need your own accounts and keys. Test them with your credentials before launch.
- The terms and privacy pages are templates and need legal review.

## License

[MIT](LICENSE)

## Good to know

- There are no automatic rules and no timers. Something happens when a person or a program with a key asks for it
- Sentences are understood in English. Names of rooms and devices can be in any language
- The microphone button uses the speech recognition of the browser. Depending on the browser, the sound goes to its maker. Lintel receives only the text
- Without internet between home and server the pages cannot switch anything. Wall switches and keys must always work on their own
- This is not a certified alarm, fire or access system. The measured values help an electrician and do not replace the tests that the law asks for
- Lintel is an independent project. It is not connected to Josh.ai, and the name is used only for comparison. All names and homes in the demo are invented

## Contact

Built and maintained by **Imran Ahmed**. For custom development, installation, integrations or a tailored version of this project:

- Contact: https://imrandev.bd/contact
- Website: https://imrandev.bd
- GitHub: https://github.com/imranbru99
