# semantic-world/go: the semantic world as a blackboard

A shared world model as a blackboard. Three kinds of writer fold evidence into one world:

- the sensors, through a domain's adapter (its readings);
- Metis: its conclusions;
- the conversation: a person's word.

Metis reads the world through its standard quantised ports. The LLM reads the same beliefs as keyed lines. This
module (`semworld`) is the generic core and knows no domain. A domain brings its adapter: Nina's home is one, in
github.com/nina-ai-dev/nina-home (`home/`, with its own `home/DESIGN.md`), and a road or a cabin can sit on the same
API.

```
 readings ──────Take────►┐                       ┌──► Board.Lines(member)  do-lines: +presence(vacant, r2) 1
 host commands ─Command─►│                       │    Board.Wake(member)   spec 15 rule 1 + rule 3
 a person ──────Report──►│  World (blackboard)   ├──► Board.Weight(port)   metis_rt_bind_weight
 Metis ─────────Conclude►│  entries → vars       │
 time ──────────Settle──►┘  belief + src + c     └──► Project(world)       env / reasoning lines (FSTTM door)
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
It is held to the Python by parity (section 5) and kept for the room, grid and road adapters.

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
    offers over them; that is not built yet (the integration steps: nina-home `home/DESIGN.md` §6).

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

The program then reads the levels only: `$presence(vacant, R)`, `$chill(cold, R)`. The ports are the adapter's
(the home's: nina-home `home/DESIGN.md` §1).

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

A member's conclusions project as REASONING lines (`comfort holds advise_heater(r2) (rule cold_heater)`). What an
adapter does not know says so once in its words, and an unsensed place says nothing. The dialog reads the same beliefs
Metis reads, so the dialog and the rules cannot disagree about the world.

## 4. Package layout and running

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

## 5. Parity with the Python

Parity covers what is shared: `seen`, `missed`, `predict`, `walk` (wander, biased, fractional dt), the alive decay,
and `exists`.

- `testdata/gen_bayes_cases.py` runs `semantic_world.bayes`.
- `semworld/parity_test.go` replays its cases step by step: returns, beliefs (1e-12), exists, looked, gone.
- The test bites: changing `L_HIT` or the walk's `stay` by 1e-4 fails 15 and 6 checks.
- Regenerate after any change to bayes.py with `python3 go/testdata/gen_bayes_cases.py`.

Not ported yet: `reachable`, `travel`, `interval`, `mass_within` (the road's RSS), `associate`, and the room's
`bind`. The C++ in road is only the RSS situation layer and stays the road's.

## 6. The schedule (`semworld/schedule.go`)

The world keeps what is due when (a home's alarms and timers first). A member sets an entry for one of its own handles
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
- A periodic entry moves to its next time after now. If the world was down across several of its times, it fires
  once.

**What it is part of:**

- The world's fold: the events, the hash and the snapshot.
- `RestoreTaste`: a world built on another map keeps the schedule and the taste.

The world never reads a clock. A replay recomputes the firings but never delivers them again (an `Out` is never
read back).

## 7. The watches (`semworld/watch.go`)

The schedule's twin (a home's routines first, 2026-12-06). The schedule hands its owner a moment in time; a watch hands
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

An embedding's own state needs no signal of its own: a failed call is a `strain` event, the strain is a variable of
the world, and a watch on it is "when the voice goes offline" (nina-home `home/watch_test.go`).

## 8. The neutral event and the domain (`semworld/event.go`)

A product's core may hold no domain (Nina's: a home and a car on one core, nina-split 2026-12-22), so the world's
input comes in a form with no domain in it. `semworld.Event` is that form:
- **Neutral kinds**: `ApplyNeutral` folds the taste, the schedule, the watches, a person's report, aim and tell, a
  service's state and forget, and a member's conclude on the `World`.
- **Domain kinds**: everything else goes to a `Domain` (`Take`, `Hash`). That includes `reading`, a source's value
  with its attributes, which is the neutral form of a sensor's report.
- **The log line keeps its shape**: a domain's own fields stay in `Ext` under their JSON names. `Decode` and `Encode`
  turn a log line into an event and back unchanged.

A domain lifts the event into its own and applies it (`Take`), and its `Out` travels in the neutral `Out.Ext`; an
old log line of the domain's own kind replays to the same world. `semworld/testdata/shape-*.jsonl` pin the shapes
`Decode` reads, with made-up ids: a home's states, the same as readings, and a discovered home with a subject and a
deed. (The home as one domain: nina-home `home/DESIGN.md` §5.)

The subject and the deed are semworld's too (`semworld/subject.go`): Selection, Subject, Framed, Deed, Order, Left
and Occurrence. A cabin has a subject and deeds as a home does; a domain names them by type aliases. The neutral
event carries `sel` and `do`, and the neutral `Out` carries the subject, the
orders, what was left and what occurred. A runtime host can carry a deed's orders without a home type.
