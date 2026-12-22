# semantic-world/go: the semantic world as a blackboard

The home's shared world model. Three kinds of writer fold evidence into one world:

- the sensors: Home Assistant's states, the radar, the thermometers;
- Metis: its conclusions;
- the conversation: a person's word.

Metis reads the world through its standard quantised ports. The LLM reads the same beliefs as keyed lines. The
generic core (`semworld`) knows no household. The home (`home`) is the first adapter, and road and grid adapters
can sit on the same API later.

```
 HA websocket ──Ingest──►┐                       ┌──► Board.Lines(member)  do-lines: +presence(vacant, r2) 1
 host commands ─Command─►│                       │    Board.Wake(member)   spec 15 rule 1 + rule 3
 a person ──────Report──►│  World (blackboard)   ├──► Board.Weight(port)   metis_rt_bind_weight
 Metis ─────────Conclude►│  entries → vars       │
 time ──────────Settle──►┘  belief + src + c     └──► Project(world)       env / reasoning lines (FSTTM door)
                                                      Home.State()         metis-home's HomeState families
```

## 1. The world (`semworld/world.go`)

An **entry** is a typed thing: `place | thing | agent | device | quantity | inferred`. It has a name, the place it
belongs to (`in`), attributes such as its entity ids, and **variables**. A variable is one belief, in one of four
forms:

| form | holds | written by |
|---|---|---|
| `cat` | a categorical distribution over a declared domain (`on/off`, `normal/night/boost`) | `ObserveCat` (Bayes with the sensor's reliability, after a switch transition `mix`), `SetCat`, `Report`, `Relax` (staleness) |
| `odds` | the log-odds of a binary (presence, reachability, existence), clamped ±4 as in bayes.py | `ObserveOdds` |
| `gauss` | a continuous estimate, mean ± variance (a 1-D Kalman filter with an outlier gate; the variance grows with time unheard) | `ObserveGauss`, `Gauss.Predict` |
| `fact` | a fact a Metis member asserts | `Conclude` |

Every variable carries the following fields:

- **provenance**: `src {kind: sensor|command|person|metis|prior, who, ref}`;
- `at`, the time of its last evidence;
- a change counter `c`;
- `unsure`: no evidence can reach it now, because a device is unavailable or the feed is down.

The location belief of things over places (`Doc`: `Seen`, `Missed`, `Predict`, `Walk`) is the shared bayes core.
It is held to the Python by parity (section 6) and kept for the room, grid and road adapters.

**The writers' rules:**

- **Sensors**
  - A device state is the reading folded in with reliability `R`. The prior first mixes toward the uniform with
    weight `mix`, because a light someone may switch has had time to change, so one reading is believed (94% after
    a long "off").
  - `unavailable` drives `reach` to −4 and marks the device's variables unsure. An unsure categorical forgets toward
    50/50 with a half-life (default 30 min).
- **Commands**
  - The host's own command writes its prediction at once (p 0.9, source `command`). A contrary reading inside the
    grace period (15 s) is held, not folded in.
  - After the grace a contrary or missing reading is evidence of a spec-20 *probabilistic* surprise, and the
    reading wins.
  - A command its provider did not take (it refused, or did not answer: the host's device call failed) is taken
    back by a `refused` event: the variable is believed as it was before the command (the pending command keeps that
    belief, in its snapshot and its hash), and the command ends `refused`, waiting no more. Without it the
    prediction stood, and the next same command was "already so" (Pascal, 2026-12-12: a Tuya light the cloud
    refused).
- **Persons**
  - A person's word is weak evidence (reliability 0.7, `src person`, with the utterance id as `ref`).
  - The assistant's own restatement is refused: it is not evidence.
  - A word against a sure, fresh sensor reading is not folded in. It is evidence of an *evidential* surprise.
- **Metis**
  - A Metis conclusion is kept on the member's own entry (`metis.<member>`). It is never fused into a sensed
    variable, because a conclusion drawn from the world is not new evidence about it (no double counting).
  - The LLM reads conclusions as REASONING lines. A member reads another's conclusions through a port an adapter
    offers over them; that is not built yet, see section 7.

**Surprises.** The world records evidence of surprises, never responses to them:

- a command not read back;
- a word against a sensor;
- an outlier refused.

These are spec 20's *probabilistic* and *evidential* kinds. Spec 19's statistic is a different thing: an
accumulated log Bayes factor at a choice point. It stays the runtime's job (`metis_rt_likelihood`). A single
low-probability reading is deliberately *not* called a spec-19 surprise.

## 2. The Metis face (`semworld/ports.go`)

An adapter **offers ports**: a name, its ground keys, and `P(args) → (p, known)`. A package's `domain.yaml` names
them in spec 16's own keys, so nothing new enters the manifest language:

```yaml
# domains/comfort/domain.yaml (flow lines: a composition member's reader takes no block YAML)
clock: {beats: 1, period: 60}
beliefs: {occupied: {port: present}, chill: {port: cold}}
levels: {presence: {from: {belief: present}, at: [0.3, 0.7], names: [vacant, unsure, occupied]},
         chill: {from: {belief: cold}, at: [0.5, 0.9], names: [not_cold, maybe_cold, cold]},
         outside: {from: {belief: out_cold}, at: [0.5], names: [mild_out, cold_out]}}
```

The program then reads the levels only: `$presence(vacant, R)`, `$chill(cold, R)`. The home's ports are listed
below.

| port | keys | p |
|---|---|---|
| `present(R)` | rooms with a radar | P(someone there) |
| `someone_home()` | if any radar | 1 − Π(1 − p_r) |
| `on(D)` | lights, units, TVs in HA | P(power = on) |
| `reachable(D)` | the same | P(it answers) |
| `preset(U, M)`, `one: M` | units × modes | P(mode) |
| `cold(R)`, `warm(R)` | rooms with a thermometer | P(T ≤ room_cold_c), P(T ≥ room_warm_c), from the Kalman estimate |
| `humid(R)` | the same | P(RH ≥ humid_pct) |
| `out_cold(U)` | units | P(outside ≤ outside_cold_c), only from readings taken after the unit ran `warmup` s |
| `day()` | | P(sun up) |

**The Board** serves the ports to members:

- `Join(manifest)` refuses a port the world does not offer and lists those it does.
- `Settle()` is the boundary step. It quantises every level by spec 16 §4: `names[#{t ∈ at : t ≤ p}]`, with no
  hysteresis, which belongs in the rules (spec 15 §8.5 rule 4). A port whose quantised reading changed advances
  spec 15's `c_p`, and the change is **tagged** with its source: the member for a Metis write, else `world`.
- `Wake(member, now)` is rule 1: a member beats when a port in its wake set changed since `seen_d(p)` through a
  change **not tagged with itself** (rule 3, no beat on one's own echo), or when its `clock.period` has elapsed.
- `Lines(member)` returns the do-lines that hold **exactly one level atom per known key**, retracting the previous
  atom (`-presence(occupied, r2) 1`, `+presence(vacant, r2) 1`). A key the world does not know holds no atom, so a
  rule must not read silence as a level. The lines are read once per tick: this is the one-tick instrument, with
  beliefs constant over the tick.
- `Weight(port)` is the function for `metis_rt_bind_weight`, in `rt.WeightFunc`'s shape. An unknown key prices
  1, the flat reading.
- `Check()` is spec 16 §2's sum rule (`belief-sum`) for `one:` and `lone:` ports.

**Binding on the cgo runtime.** `metis-agent/go/internal/rt` is `internal`, so this module cannot import it, and it
needs no import: the Board speaks plain Go types, and metis-agent adapts them in three lines:

```go
for _, p := range ports { prog.BindWeight(p, func(a []string, c rt.Counts) float64 { return board.Weight(p)(a, c) }) }
lines := board.Lines(pkg)          // into rt.Do(lines...) before the tick, or into the Host.Tick sync lines
if !board.Wake(pkg, now) { skip }  // when the composition runs members by rule 1
```

`semworld.Counts` has `rt.Counts`'s method set, so an `rt.Counts` passes as it is. No new exported API is needed
in metis-agent. If a public wrapper is wanted later, the set to re-export is `Load`, `Program.BindWeight`, `Do`,
`Tick`, `Host` and `Counts`.

## 3. The LLM face (`semworld/project.go`)

`Project(world, now, phrase)` is a pure function of the world. It gives one line per phrased variable, keyed by
`id.var` (the env stream replaces per key), saying:

- the value;
- a confidence word: sure ≥ 0.95, likely ≥ 0.8, probably ≥ 0.6, otherwise "unsure" with the spread
  (`unsure: on 55% / off 45%`);
- the source: sensor, commanded but not yet confirmed, said by a person, inferred by a member;
- a coarse age;
- "no fresh reading possible" when the variable is unsure.

A member's conclusions project as REASONING lines (`comfort holds advise_heater(r2) (rule cold_heater)`). A device
not in HA says so once (`living room light: not in Home Assistant yet`), and an unsensed room says nothing. This
replaces fsttm-hass's raw entity dump with the same beliefs Metis reads, so the dialog and the rules cannot
disagree about the house.

## 4. The sensor face (`home/home.go`)

| call | when |
|---|---|
| `Ingest(HAState, now)` | for every state of the initial `get_states`, then every `state_changed` `new_state` |
| `FeedDown(now)` | when the websocket drops |
| `Command(id, var, value, now)` | when the host sends a command (metis-home's `Do`, a tool call) |
| `Settle(now)` | once a beat |
| `Lines(now)`, `State()`, `B.*` | the readers |

Each `Ingest` is routed by entity id through a table built from home.map.json:

- **Fans:** a unit runs if either fan is on, and its preset comes from the supply fan.
- **Radar:** "on" is believed at once. "off" lowers presence linearly in log-odds, from sure to 0.3 over
  `vacant_after_s`, and only while the feed is up.
- **Thermometers:** each reading goes into the Kalman filter, which refuses outliers beyond 4 sd.
- **Prana outside temperature:** a reading is folded in only if it was taken after the unit had run `warmup`
  (120 s). Readings taken in the warm-up or while the unit is stopped are dropped, because they read the unit and
  not the weather. That is the 27 °C November reading.

`State()` is metis-home's `HomeState` read from the world: the likeliest values, `ok` = in HA and reachable and the
feed up, and presence `occupied | empty | ""`. The host's families, timers and edges keep working unchanged on top
of it.

## 5. Package layout and running

```
go/semworld/   bayes.go (shared core, parity) core.go (query API, Update, Relax, Gauss) world.go ports.go project.go store.go
go/testdata/   bayes_cases.json + gen_bayes_cases.py, comfort.domain.yaml
go/semworld/testdata/   the event shapes (Home Assistant states, readings, found devices) that Decode reads

The home adapter (home/), building maps (place/) and the replay tool (cmd/semworld-replay) are Nina's: they moved to
github.com/nina-ai-dev/nina-home with their history (nina-split step 8, 2026-12-22). semworld knows no household.
```

To run the tests and a replay:

```
cd libs/semantic-world/go && go test ./...
# a replay of a home's day: nina-home's cmd/semworld-replay
```

## 6. Parity with the Python

Parity covers what is shared: `seen`, `missed`, `predict`, `walk` (wander, biased, fractional dt), the alive decay,
and `exists`.

- `testdata/gen_bayes_cases.py` runs `semantic_world.bayes`.
- `semworld/parity_test.go` replays its cases step by step: returns, beliefs (1e-12), exists, looked, gone.
- The test bites: changing `L_HIT` or the walk's `stay` by 1e-4 fails 15 and 6 checks.
- Regenerate after any change to bayes.py with `python3 go/testdata/gen_bayes_cases.py`.

Not ported yet: `reachable`, `travel`, `interval`, `mass_within` (the road's RSS), `associate`, and the room's
`bind`. The C++ in road is only the RSS situation layer and stays the road's.

## 7. Integration steps (once the Go HA feed and metis-home's Go host land)

1. **The dependency**
   - metis-agent's `go.mod` requires `github.com/metis-lang-dev/metis-worlds/libs/semantic-world/go`. Until it is
     tagged, add a `replace` to the checkout `../../metis-worlds/libs/semantic-world/go`. The NUC has it at
     `~/metis/metis-worlds`.
2. **One world per process, in metis-home**
   - `m, _ := home.LoadMap(host.HomeMapPath(root)); world := home.New(m, home.DefaultParams)`.
3. **The HA feed becomes the sensor face**
   - The Go HA feed (the fsttm-hass port) keeps its websocket loop: `get_states`, then `subscribe_events
     state_changed`.
   - For each state, call `world.Ingest(home.HAState{EntityID, State, Attributes}, now)`. On a disconnect call
     `world.FeedDown(now)`.
   - The feed should live *inside* metis-home, or else metis-home must expose an ingest port. One process then owns
     the world. Recommended: a goroutine in metis-home.
4. **metis-home's backend**
   - Add a `HomeBackend` whose `Read()` maps `world.State()` onto `*HomeState`. The record types are field for
     field the same; copy them.
   - Its `Do(kind, role, op, value)` first calls the existing HA REST call, then
     `world.Command(role, "power"|"preset"|"heater"|"winter", value, now)`.
   - `HomeHA`'s polling of `/api/states` goes away. Keep `HomeSim` for the goldens.
5. **The beat**
   - At each beat call `world.Settle(now)` before `Readings(beat)`.
   - Then for every package, `lines := world.B.Lines(pkg)`, folded into the sync lines the host already returns
     from `Tick`.
   - Bind the weight ports once after `Load` (section 2).
6. **The manifests**
   - In metis-worlds/home, declare `beliefs:` and `levels:` in each package's `domain.yaml` (comfort's example is in
     `testdata/comfort.domain.yaml`).
   - Call `world.B.Join(semworld.ReadManifest(path, pkg))` at start. A port typo fails the start.
   - Then migrate rules from the boolean families (`cold_room(R)`) to the levels (`$chill(cold, R)`) one package at
     a time, on a branch (the user merges), with the goldens updated by the NUC Claude job.
7. **Metis writes back**
   - In metis-home's `OnEvent`, write `world.Conclude(pkg, atom, true|false, ruleName, now)` for the outcome preds
     a package marks as conclusions: the advise_* family now. Their reasoning lines go to 8766 instead of the
     hand-written `reasoning` text.
8. **The LLM projection**
   - metis-home (or the feed) sends `world.Lines(now)` to the stream door at 127.0.0.1:8766 as
     `{"stream","key","text"}`, the same format `-door` prints, only for keys whose text changed with the age
     stripped (as `semworld-replay` does).
   - Then disable fsttm-hass's raw entity dump so there is one source. FSTTM is not edited: the door protocol is
     unchanged.
9. **Persons' words** (later)
   - When the tools port gets a `home_report` intent (or Metis' intent extraction yields "I switched X on"), call
     `world.Report(person, id, var, value, 0, uttID, now)`, never with the assistant as the person.
10. **Surprises**
    - Drain `world.W.Surprises` into the workspace drop that metis-home already writes, as kind
      `probabilistic` / `evidential` with the key and the reason. Claude refines rules from them on its branch.

## 8. The world as a fold over events (`home/events.go`)

Nina's event log (nina-live) keeps the world's inputs, and the world is rebuilt by applying
them again. `Event` is the whole input alphabet:

- `ha_state`
- `feed_down`
- `command` (the host's prediction, written before the device call)
- `refused` (the device call failed: the command taken back, the variable as before it)
- `report`
- `conclude`
- `settle`

Each event carries its world time `At`: the world never reads a clock.

- **`Home.Apply(ev) (Out, error)`** folds one event in. Its `Out` holds the outputs, which a replay
  recomputes and never reads back:
  - the surprises it raised;
  - and, for a `settle`, every joined member's beat (`Wake`), its do-lines (`Lines`) and the
    projected lines.

  Reading the board changes it: `Lines` retracts the previous atoms, and `Wake` records what a
  member has seen. So a beat's reads belong to the settle. **A host takes its members' lines
  from `Out` and never calls `Board.Lines` or `Board.Wake` itself.**
- **`Home.Hash()`** is a checkpoint: a digest of the world, the board (`Board.State()`) and the
  adapter's own state (the pending commands, the radars, the outside readings). It is a sorted
  text walk over values, never over pointers, so NaN hashes too.
- **Determinism:**
  - The past-grace loop over pending commands now walks sorted keys. In map order, two
    commands expiring in one beat raised their surprises in a random order.
  - The remaining map loops write per key and append nothing.
- **Tests (`home/events_test.go`):**
  - `TestReplayIsDeterministic`: the test day, applied 30 times, gives the same checkpoint and
    the same outputs after every event.
  - `TestSurprisesInOrder`: four commands that expire together give the same surprises in the
    same order; it fails on the old map loop.
  - `TestHashFollowsTheWorld`.

Snapshots (a cached world at a seq) come later. Until then a start replays from genesis: a
day's events are small.

## 9. The schedule (`semworld/schedule.go`)

The world keeps what is due when (nina-live's redesign, W5). A member sets an entry for one of its own handles
(`schedule`: owner, slot, subject), and cancels it (`unschedule`). An entry is one of three kinds:

- one-shot at a time;
- periodic at the clock times of a five-field cron spec (local time);
- periodic every so many seconds.

The world fires entries at its settle, on its own clock (W1), whatever the rules are doing: an alarm never waits
for an LLM.

**A due time is a moment, not a level.** Each firing is handed to its owner exactly once, in the settle event's
`Out.Due`, and the owner's host turns it into an edge its rules consume. It is not a port: a periodic entry
that fell due and moved on before its reader beat would be lost as a level.

**After it fires:**

- A one-shot entry goes.
- A periodic entry moves to its next time after now. If the home was down across several of its times, it fires
  once.

**What it is part of:**

- The world's fold: the events, the hash and the snapshot.
- `RestoreTaste`: a world built on another map keeps the schedule and the taste.

The world never reads a clock. A replay recomputes the firings but never delivers them again (an `Out` is never
read back).

## 10. The watches (`semworld/watch.go`)

The schedule's twin (Nina's routines, 2026-12-06). The schedule hands its owner a moment in time; a watch hands
its owner a moment of change. A member sets a watch for one of its own handles on one variable of the world
(`watch`: owner, slot, the variable's key), and cancels it (`unwatch`). A watch is one of three kinds:

- a change of reading, optionally only from one reading or to one;
- a quantity crossing a level (`above` or `below`), its readings `in` and `out`;
- an occurrence: the variable was written anew, whatever its value (no from, no to, no threshold).

**A watch reads the belief, never a raw value.** A categorical reads as its likeliest value once that is likelier
than not by the margin; a binary reads `yes` or `no` with the margin around one half as its hysteresis; a
quantity's margin is in its own unit. An unsure variable, or an undecided belief, has no reading, and no reading
is not a change: the watch keeps the last reading it had. So a lost sensor fires nothing, one that comes back as
it was fires nothing, and one that comes back changed fires.

**A change is a moment, not a level.** The world looks at its watches at its settle, after the beat's evidence
is in, and hands each firing to its owner exactly once, in the settle event's `Out.Changed`, as it hands a due
time in `Out.Due`. What already held when the watch was set is its starting point and fires nothing.

**Held for a time.** The change starts a count; the watch fires when the reading has stayed that long. A change
back, or a lost reading, drops the count (an unsure hold is no hold).

**Once.** A watch marked once goes when it fires (a run waiting for one change).

**What it is part of:** the world's fold (the events, the hash and the snapshot) and `RestoreTaste`, as the
schedule is. A world with no watch hashes as before. A replay recomputes the firings but never delivers them
again.

Her own state needs no signal of its own: a failed call is a `strain` event, the strain is a variable of the
world, and a watch on it is "when her voice goes offline" (`home/watch_test.go`).

## 11. The discovered home and the subject (`home/found.go`, `home/naming.go`, `home/subject.go`)

**Why.** Her rules are compiled once, for every home: no machine she runs on has a compiler, and a home is known
only when it is discovered. So her rules can name no device, no room and no floor, and a pool of slots (`l1`..`l16`)
bound at discovery is not a home either: it cannot hold a larger home, and every rule over it is ground once per
slot. The home is the world's instead, and the rules see it one subject at a time, in closed words. (The whole
argument, the rules and the closed loop: nina-narratives `methodology/HOME-MODEL.md`.)

**The home as it is found** (`discovered`). A provider (a plugin: Home Assistant's, Tuya's, the ventilation's)
tells the home it found, each time it looked: its floors, its rooms (each with its presence sensor, its thermometer
and its hygrometer, those it has), its devices and their settings. A device comes with what it is (`kind`: Home Assistant's entity domain, refined by
its device class), what it can do (`can`: power, level, mode, motion, halt, playback), how its provider's state is
read (`read`: per variable, state → value), its levels with their own bounds and its modes with their own options.
The world keeps each as an entry and declares the variables of what it can do: `reach`; `power` on | off; `motion`
open | shut; `playback` playing | paused | idle; each level and each mode by its provider's own name; a setting's
`value`. A level holds the value last read or commanded (an open categorical: no fixed domain). A level that takes
few values (`takes`: a fan's speeds as percentages) is ordered and predicted at the one nearest the value asked. Nothing is
numbered and nothing is dropped for want of a slot.

**Identity and handle.** A thing's identity is its provider's (source, uid). Its handle is derived from where it is
and what it is called (`naming.go`: `upper_bedroom_lamp`; the floor only in a home of more than one), unique across
every provider, a clash a finding (`_2`). A discovery is reconciled against what the same source said before: a new
uid is a new entry; a known one keeps its entry, and so its beliefs, its pending commands and its watches, whatever
was renamed or moved, and takes its new handle; a uid no longer listed is gone. `Out.Found` says the names now and
what was added, removed and renamed.

**The subject** (`focus`). Whoever brings a matter to the rules says what it is about: a selection in Home
Assistant's target shape (one device or setting, a room, a floor, the home; narrowed to a kind; with exceptions),
named by handle or by the words a thing is called by, and, for an act that sets something, what and to which value.
One subject at a time: it is the home's attention.

**The frame.** What the world believes about the subject, as ordinary belief ports whose keys are closed vocabulary
only, the world's own (`Kinds`, `Acts`, `Scopes`, `States`), so a package needs nothing in its manifest but the
`beliefs:` and `levels:` it reads them by:

| port | keys | reads |
|---|---|---|
| `subject_scope` | scope (one of) | what the subject is: none (not in this home), device, setting, room, floor, home |
| `subject_size` | | its devices: 0 none, 0.5 one, 1 many |
| `subject_holds` | kind | its devices of the kind, likewise |
| `subject_can` | act | the share of its devices that can take the act |
| `subject_so` | act | of those, the share already as the act leaves them |
| `subject_reach` | act | of those, the share that answer |
| `subject_fits` | act | of those, the share the subject's value fits (their own bounds, their own options) |
| `subject_is` | state, kind | of its devices of the kind, the share that are on, open, playing, paused |
| `subject_presence` | | someone is where the subject is |
| `subject_climate` | cold, warm, humid | one of the rooms where the subject is is so (the home's thresholds, or a person's goal for the room) |
| `subject_marked` | act | the share of its devices the member marked with the act |

A package quantises them with its own levels (`at: [0.000000001], names: [none, any]`; all of them:
`at: [0.999999999], names: ["no", "yes"]`: a level's threshold lies inside 0..1) and reads them as any level:
`$able(any, turn_on)`. The ports have their keys once a home is discovered or a subject is named, so a world with
neither hashes as it did; they know them while there is a subject. `focus` returns the member's level lines at once; a `settle` keeps
them current.

**The deed** (`act`). What a rule decided is carried out by the world on the subject: of its devices (narrowed to a
kind, or to those the member marked), those that can take the act, that answer, that the value fits and that are
not so already get an order (`Out.Orders`: the entity, its provider, the act, what and the value) and their
prediction, read back after the grace like any command; the others are left, each with why (`Out.Left`: cannot,
unreachable, unfit, already). The host hands each order to its provider and says what was left.

**The mark.** What a package remembers about a thing ("I turned this one off") cannot be an atom of its rules,
which name no thing: it is a fact of the thing, kept in the world as the member's conclusion (`<act>@<entry>`). A
mark is one of the acts: her own deed on the thing, so its vocabulary is the world's and closed. A deed marks what
it gave an order, takes a mark off what is now as it leaves it, and can be narrowed to the marked.

**A room's climate** (`home/climate.go`). A discovered room's thermometer and hygrometer are read as a mapped
room's are: a Gaussian each, wandering between settles, unknown once it has wandered past `Untrack`. `State().Climate`
has the room by its handle; the frame's `subject_climate` reads the same probabilities as the mapped rooms' `cold`,
`warm` and `humid` ports (one function, `climate`, for both).

**Occurrences.** The world sees some things happen by itself and says so with their subject (`Out.Occurred`, at a
settle), once each:

| subject | occurrence | seen by |
|---|---|---|
| a room | `vacated`, `entered` | the world's own watches on its presence (a room with a presence sensor) |
| a room | `got_cold`, `got_warm`, `got_humid` | the world's own threshold watches on its temperature and humidity; the map's threshold pair (`room_cold_c: [19, 20]`) is the band, its middle the level and half its width the hysteresis; one value: ±0.5 °C, ±3 % |
| a device | `lost`, `back` | a reading that says it does not answer, or answers again, after one that said otherwise (not a watch: unavailable makes every belief of the device unsure, its reach too, and a watch reads nothing unsure) |
| a device | `turned_on`, `turned_off`, `opened`, `shut`, `played`, `paused`, `stopped` | someone else's change: a reading that differs from the last one read, with no command of hers waiting on the device (on any of it: a player she told to play turns on). A change she ordered is a receipt; the first reading, one after the device was away and one after her command went unconfirmed are no change (what it was is not known then) |

A device's occurrences are seen as the reading comes and said at the next settle: until then they wait, in the hash
and the snapshot (a further value). The host brings each to the rules as it brings a person's words: focus on its
subject, then the arrival.

**What it is part of:** the fold (three events), the hash (the entries; the subject only while there is one) and
the snapshot (the subject a further value). The derived wiring (handle → entry, entity → entry) is rebuilt from the
entries. `home/found_test.go` holds a day of a discovered home replayed and restored at every cut.

**Not yet:** more than one subject at a time; a person's goal for a discovered room moving its climate watches (the
frame reads the goal; the watches keep the home's thresholds).

## 12. The neutral event and the domain (`semworld/event.go`, `home/domain.go`)

Nina is split into a common core and two products, a home and a car (nina-split, 2026-12-22). The core holds no
domain, so the world's input has to come in a form with no domain in it. `semworld.Event` is that form:
- **Neutral kinds**: `ApplyNeutral` folds the taste, the schedule, the watches, a person's report, aim and tell, a
  service's state and forget, and a member's conclude on the `World`.
- **Domain kinds**: everything else goes to a `Domain` (`Take`, `Hash`). That includes `reading`, a source's value
  with its attributes, which is the neutral form of a sensor's report.
- **The log line keeps its shape**: a domain's own fields stay in `Ext` under their JSON names. `Decode` and `Encode`
  turn a log line into an event and back unchanged.

The home is one domain. `(*Home).Take` lifts the event into the home's own (`Lift`) and applies it, and its `Out`
travels in the neutral `Out.Ext`. A Home Assistant state is a reading, so an `ha_state` line from before is read as
one (`Lifted`) and replays to the same world. The `testdata/shape-*.jsonl` logs pin this, with made-up ids:
- `shape-ha`: a desktop's log;
- `shape-reading`: the same log with its states written as readings;
- `shape-found`: a phone's log, with a discovered home, a subject and a deed.

The home's own `Apply` folds the neutral kinds through `ApplyNeutral` too, and says their faults in its own words.

The subject and the deed are semworld's too (`semworld/subject.go`): Selection, Subject, Framed, Deed, Order, Left
and Occurrence. A cabin has a subject and deeds as a home does. The home names them by type aliases, so its code and
its log are as before. The neutral event carries `sel` and `do`, and the neutral `Out` carries the subject, the
orders, what was left and what occurred. A runtime host can carry a deed's orders without a home type.
