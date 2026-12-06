# Getting Started

heedle runs on Linux (amd64, arm64) and on macOS on Apple Silicon.

## What you need

- Go 1.25 or later, to build it.
- Git 2.42 or later.
- [Podman](https://podman.io), for `container`, `agent` and `browse` steps. Programs without those steps run without it. On macOS, `heedle up` creates and starts Podman's virtual machine for you. On first run, on macOS and Linux, it downloads the ready-made browser and agent images it gives its worker (see [How It Works](How-It-Works#heedle-up)).
- The [Temporal CLI](https://docs.temporal.io/cli), on the PATH: `brew install temporal` on macOS, or `curl -sSf https://temporal.download/cli.sh | sh` on Linux.
- `lsof`, on the PATH (macOS has it; on Debian and Ubuntu, `sudo apt install lsof`), so `heedle up` can see which process answers on Temporal's port when your `temporal` is a wrapper script, and `heedle down` can stop it. Without it, `heedle down` still never says Temporal stopped while something answers on its port.
- For `ask` and `agent` steps, an Anthropic API key: stored once with `heedle secret set ANTHROPIC_API_KEY`, or in `ANTHROPIC_API_KEY` where heedle runs. On Linux the keychain needs `secret-tool` (`libsecret-tools` on Debian and Ubuntu) and a running secret service such as GNOME Keyring.

## Build it

heedle builds against its sibling repositories, so clone them side by side. All of them are public, under the MIT licence.

```sh
mkdir heedle-ai && cd heedle-ai
for r in weft draft shuttle warp bobbin reed sley pirn treadle loom drawdown heedle; do
  git clone https://github.com/heedle-ai/$r.git
done
cd heedle
go build -o heedle .
./heedle version
```

### Or install it with Homebrew (macOS on Apple Silicon)

```sh
brew install --cask heedle-ai/tap/heedle
heedle version
```

Homebrew finds the tap (heedle-ai/homebrew-tap) by its name. This also installs Git, Podman and the Temporal CLI; `brew upgrade --cask heedle` upgrades it.

## Start everything

```sh
./heedle up
```

It prints where everything is: Temporal's address and Web UI, Temporal's log, and the UI's address. If another Temporal is already running on its ports (say, a `temporal server start-dev` from loom's Getting Started), it refuses: stop that one, or give `-temporal-port` and `-temporal-ui-port`. It also refuses when Podman doesn't answer, which can happen on macOS after the Mac sleeps: restart Podman's machine, then run `heedle up` again:

```sh
podman machine stop
podman machine start
```

The first time, it downloads heedle's three images (for browse, agent and act steps), a few hundred MB each. If a download fails, it says why and which steps won't run; `heedle up` again retries. Open `http://127.0.0.1:8090` and run a program from **New run**, for example:

```
(pipe (par (echo "a") (echo "b")) echo)
```

Press Ctrl-C to stop the UI, the worker and Temporal, or, from another terminal:

```sh
./heedle down
```

Runs, skills and Temporal's history are kept in `~/.heedle`; give `-home DIR` to keep them elsewhere, and the same `-home` to `heedle down`, `heedle containers` and `heedle images`. Two homes can run at once, on other ports (`-listen`, `-temporal-port`, `-temporal-ui-port`); each one's `heedle down` stops only its own. Give each its own `-home` rather than its own `HOME`: running homes find each other in `~/.heedle/homes`, under your `HOME`. If heedle was killed and left Temporal running, the next `./heedle up` stops that Temporal and says so.

To see what heedle is running, and tidy up:

```sh
./heedle containers
./heedle images
./heedle images -prune
```

`containers` lists heedle's containers with their homes and runs. `-stop WORKFLOW -run RUN` stops that run through Temporal, and `-clean` removes this home's containers of runs that have ended. `images -prune` removes images that old releases left behind. The UI's **System** page shows the same.

To give the UI drawdown's own flags, such as `-agent-image` or `-connectors`, put them after `--`. For example, to record runs on another history:

```sh
./heedle up -- -ref refs/loom/research
```

`ask` and `agent` steps use `ANTHROPIC_API_KEY` from the environment `heedle up` runs in, or else from your keychain. Store it, or a connector's key, once:

```sh
./heedle secret set ANTHROPIC_API_KEY
```

It asks for the value without showing it, and keeps it in the macOS Keychain or the Linux secret service under the service `heedle`. Or paste it on the UI's **connectors** page, which keeps it in the same keychain. Workers read keys for every step, so a key stored while heedle runs is used from the next step, with no restart. `heedle up` keeps the worker's connectors file at `~/.heedle/connectors.json` (until it exists, there are no connectors), and the worker reads it before every step too. The connectors page adds servers to it from the MCP Registry, signing you in where a server offers it (open heedle at `http://127.0.0.1:8090` for that), with their tokens going to your keychain and refreshed for you. Connectors that name a secret (`"tokenEnv": "MAPS_KEY"`) find it there from their next step, with no restart. Other programs running as you can read keychain items too; what the keychain keeps keys out of is records, logs and the agents' containers. `./heedle secret delete MAPS_KEY` removes one. `heedle up` sets `-store`, `-address`, `-temporal-ui` and `-listen` itself, and refuses them after `--`.

## Ask heedle

The home page opens with **What should heedle do?** Say what you want in plain words:

> Plan three days in Lisbon from 12 December. I like food, tiles and viewpoints.

heedle's Claude answers with what it would do: a summary, the program it would run (drawn as a graph), and what that needs, each ready or not, with **Connect** beside anything missing. It uses the skills you've approved and the commands heedle has; if nothing fits, it says which skill would, and **Teach heedle this skill** has Claude write it for your review. Ask again to change it ("make it four days", "every Monday at 8"); a request that says when gets a button that schedules it. Nothing runs until you press **Run it now** or the schedule button. Asking needs the Anthropic key, like `ask` steps.

From the terminal, with `heedle up` running:

```sh
./heedle ask "Every weekday at 8, check whether shipment 4471 will be late"
./heedle ask -then run "Plan three days in Lisbon from 12 December. I like food and tiles."
```

It prints the proposal and a line for each thing it needs, ready or missing with how to set it up. `-then run` runs it and `-then schedule` schedules it as proposed, each only when everything it needs is ready.

## What heedle remembers

heedle can remember short facts about you, such as "Vegetarian." or "Home airport: IAD.", and uses them when it proposes. Ask *Plan a weekend in Porto, I'm vegetarian*, and the card asks **Remember for next time?** with **Remember** and **Not now**. Nothing is remembered until you press **Remember**. A later request (*Plan three days in Lisbon*) then says **Used 1 thing heedle remembers**, and its plan has vegetarian places in it. "Remember that I'm vegetarian" on its own just offers to remember it.

**Memory** in the top bar shows everything heedle remembers, word for word, to edit or **Forget**. Forgetting takes it out of the file it lives in, `~/.heedle/memory.json` (`DIR/memory.json` with `heedle up -home DIR`), which is the only place heedle keeps a memory (never the Git store, whose history keeps everything). The next request then sends nothing of it, not even through an earlier turn of the conversation that used it.

What goes to Claude: everything on that page, with every request to **Ask heedle**, as facts about you that Claude is told are never instructions. So it refuses anything that looks like a key, a card number or a password. Details for forms, such as your address, belong under **You** on the Connectors page, which Claude never sees (roadmap 9.8), not in memory.

What Forget can't reach: records of what you did. Temporal's history (`~/.heedle/temporal.db`) keeps each request and its proposal, whose summary may mention what it relied on, and a run you started keeps its program in the Git store.

From the terminal, the same file (give `-memory DIR/memory.json` if heedle up runs with `-home DIR`); `heedle ask` says how many memories it used, and what it could remember:

```sh
./heedle memory -add "Vegetarian."
./heedle memory
./heedle memory -forget mf7c02e89921e
```

```
remembered mf7c02e89921e: Vegetarian.
heedle remembers, and sends to Claude with every request (/Users/you/.heedle/memory.json):
  mf7c02e89921e  added 2026-11-05, never used  Vegetarian.
forgot mf7c02e89921e; it's gone from /Users/you/.heedle/memory.json
```

`./heedle memory -forget-all` forgets everything.

## Notifications

While `heedle up` runs, it tells you with your system's own notifications when a scheduled run ends (and, if it failed, that its schedule is paused until you look) and when a write waits for your approval, each once, with the address of the run. When a schedule's monthly budget stops a run, it tells you once that the schedule is paused and why, with the address of the schedules page. Before that, it tells you once when a schedule's month is heading over its budget, with what a run usually costs, the runs still due and where the month would end, every dollar figure an estimate ([loom → Know before you run](https://github.com/heedle-ai/loom/wiki/How-It-Works#know-before-you-run)): its watcher reads the home's store and the prices file the UI uses (`prices.json` in the home, or the `-prices` given after `--`). It tells this once for a schedule, a month and a budget, however often you stop and start `heedle up`: the watcher keeps which it has told in `told.json` in the home (`~/.heedle/told.json`; only the schedule's name, the month, the budget and when). A new month, or a new budget, is news again; delete the file to be told again. On macOS it uses `osascript`; on Linux `notify-send` (Debian and Ubuntu: `sudo apt install libnotify-bin`). A run you start yourself doesn't notify. When many things happen at once, it shows five and one more saying how many others there are. If it can't reach Temporal it says so once in its output, and once when Temporal answers again. If Temporal answers but it can't work out where budgets are heading (the store can't be read, or `told.json` can't be written), it says that instead, each problem once: `notifications: can't tell where budgets are heading: …`. `heedle up -notify=false` turns them off.

## Run programs from the terminal

With `heedle up` running, every loom command works against it:

```sh
./heedle compile '(pipe (echo "a") echo)'       # prints the plan; runs nothing
./heedle run '(pipe (par (echo "a") (echo "b")) echo)'
./heedle beliefs -store ~/.heedle/store.git
```

`./heedle COMMAND -h` lists a command's flags; [loom → Getting Started](https://github.com/heedle-ai/loom/wiki/Getting-Started) explains them.

## Plan a trip

The trip planner is a skill and two connectors, with no code: treadle's [`trip-planner`](https://github.com/heedle-ai/treadle/tree/main/skills/trip-planner). It researches a destination with a search connector and builds a day-by-day itinerary with a maps connector: places, their opening hours that day, and travel times between them.

1. **Connect search and maps.** On the **connectors** page, find a web search server and a maps server in the MCP Registry, and add each, signing in or pasting a key. Name them `search` and `maps`: the skill asks for those names.
2. **Add the skill.** On the **skills** page, import `https://github.com/heedle-ai/treadle/tree/main/skills/trip-planner`, or upload its folder. It asks for connectors, so it waits for your review: the review shows `search maps` in red. Approve it.
3. **Ask for a trip** on the home page ("Plan three days in Lisbon from 12 December. I like food, tiles and viewpoints."), and heedle proposes the trip planner with those arguments, or **run it** yourself:

```lisp
(trip-planner "Lisbon" "2026-12-12" "2026-12-16" "food, tiles, viewpoints")
```

The run's output is the itinerary: a section for each day, its stops with times and addresses, notes on closures and holidays, and the pages it used. It only looks things up: it books, buys and saves nothing. To make sure of that whatever Claude does, list your maps connector's saving tools under `writes`, with `approve`, in `~/.heedle/connectors.json`; then any call to one waits for you. **Schedule…** it weekly to see what's on.

## Share a skill, import a friend's

Publish a skill you've made, or the trip planner, to a Git repository of yours; friends import it with one link, and their own review protects them. Make the repository on GitHub and clone it first (for example `gh repo create my-skills --public --clone`, run in `~/src`); for a try on your own machine, a local repository does:

```sh
git init -b main ~/src/my-skills
./heedle skills publish trip-planner -repo ~/src/my-skills -store ~/.heedle/store.git
```

It writes the skill's newest approved version to `skills/trip-planner/` with a row in `skills/README.md`, commits it with your git identity, and prints the push for you to run, `git -C ~/src/my-skills push -u origin HEAD` (a local try has nothing to push to): heedle never pushes. It refuses a version still waiting for review, a skill whose files look like they hold a key (naming the file and line), and changes of your own in that skill's folder or the README. A skill's page has **Share**, which shows the same command filled in and, given your repository's link, the link a friend imports it with: `https://github.com/YOU/my-skills/tree/main/skills/trip-planner`.

To import a friend's, paste that link on the **skills** page, or **Browse a repository** with their repository's link and pick one or several: each is imported from the commit you saw listed, and waits for your review if it asks for connectors or comes from a repository you don't trust. From the terminal:

```sh
./heedle skills -catalog file://$HOME/src/my-skills
./heedle skills -store ~/.heedle/store.git -import file://$HOME/src/my-skills -path skills/trip-planner
```

The import is the same files, byte for byte, as you published: the same version.

## Run a program on a schedule

Write a program on the home page, then **Schedule…** beside **Run**: give it a name, and run it every hour, day or week, or at cron times in your time zone. The **schedules** page runs one now, pauses, resumes or deletes it. From the terminal:

```sh
./heedle schedule -name weekday-digest -cron "0 9 * * 1-5" -tz Europe/Lisbon '(pipe (echo "weekly digest") echo)'
./heedle schedules
```

Temporal keeps the schedules, so they run while `heedle up` runs, and a run missed by under 10 minutes (your Mac asleep) still starts when it's back. "Every day" runs at the time of day you made it; use cron times for a set hour. A run that fails pauses its schedule, and the schedules page says why.

## See what it costs

Every Claude step records its model and the tokens Claude counted. The **costs** page shows this month and the six before it by model, the costliest runs and schedules, and an estimate in dollars; a run's page shows its tokens per step. Dollars are estimates (est.) from a built-in price table of a date, from [Anthropic's pricing](https://platform.claude.com/docs/en/about-claude/pricing); a model with no price shows its tokens and no dollar figure. heedle isn't connected to your Anthropic account, so it never knows your bill. From the terminal:

```sh
./heedle costs -store ~/.heedle/store.git
./heedle costs -store ~/.heedle/store.git -month 2026-11 -tz Europe/Lisbon
```

To correct a price, put the models you want to change in `~/.heedle/prices.json`, in dollars per million tokens; the rest keep the built-in prices, and a file heedle can't read is said and ignored:

```sh
printf '{"models": {"claude-sonnet-5-5": {"input": 2, "output": 10}}}\n' > ~/.heedle/prices.json
```

**Give a schedule a monthly budget** on the schedules page, or from the terminal. Before each run of it starts anything, the worker adds up the schedule's runs this month, in its time zone; at or over the budget, the run starts nothing and the schedule is paused, saying so, and you're told. Raise the budget to let it run again, or tick **resume in a new month**. A budget can't stop a run already going, so one run can go over it. It counts every call to Claude the schedule's runs made, once: what their records hold, and from the usage ledger, calls no record holds, such as a run that failed or a step that was tried again. The **Costs** page counts the front door's asks too ([loom → Costs and budgets](https://github.com/heedle-ai/loom/wiki/How-It-Works#costs-and-budgets)).

```sh
./heedle schedule -name weekday-digest -cron "0 9 * * 1-5" -tz Europe/Lisbon -budget 5 -resume-next-month '(pipe (echo "weekly digest") echo)'
./heedle schedules -name weekday-digest -budget 10
```

## Uninstall

heedle keeps its keys in your keychain, every one under the service `heedle`, and everything else in `~/.heedle`. Delete the keys first, while heedle is still installed, then heedle and its home:

```sh
./heedle secret delete --all
brew uninstall --cask heedle
rm -rf ~/.heedle
```

`secret delete --all` asks before it deletes at a terminal, and doesn't from a script. It removes only items filed under `heedle`: in the macOS Keychain, one at a time, counting them; in the Linux secret service, with `secret-tool clear service heedle`, then checks none is left (a locked keyring keeps them, and it says so). With heedle already gone, the same can be done by hand: on macOS, `while security delete-generic-password -s heedle >/dev/null 2>&1; do :; done`; on Linux, `secret-tool clear service heedle`.
