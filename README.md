# repo-qa-agent

A small **agentic AI** that answers questions about a code repository.
It's a proper CLI, built with [Cobra](https://github.com/spf13/cobra), that
uses [Google Gemini](https://ai.google.dev/) as its LLM via
[`langchaingo`](https://github.com/tmc/langchaingo).

The agent is given **exactly two tools**:

| Tool | Purpose |
|---|---|
| `search_code(query)` | Grep-style, case-insensitive substring search across the repo. Returns `path:line: content` for each match. |
| `read_file(path)` | Reads a file (optionally a line range like `path/to/file.go:10-60`), sandboxed to the repo root. |

The LLM reasons in a **ReAct loop**: it decides whether to call a tool or answer,
calls the tool, reads the result, and repeats until it has enough context to give
a grounded final answer — never guessing at file contents it hasn't actually read.

Your Gemini API key is read from a **`.env` file** (or the shell environment) —
it's never hard-coded, prompted for interactively, or logged.

---

## Architecture

```
   .env / env: GEMINI_API_KEY -----> loaded at startup (godotenv)
                                                │
                     ┌────────────────────┐    │
   user question --> │   Agent Executor    │ <──┘   ReAct loop (langchaingo agents)
                     └─────────┬───────────┘
                               │ prompt (question + scratchpad)
                               v
                     ┌────────────────────┐
                     │   Gemini LLM         │  (Google AI API, e.g. gemini-2.5-flash)
                     └─────────┬───────────┘
                               │ "call search_code" / "call read_file" / "final answer"
                 ┌─────────────┴─────────────┐
                 v                           v
       ┌───────────────────┐       ┌───────────────────┐
       │   search_code      │       │   read_file         │
       │   (grep repo)       │       │   (sandboxed read)  │
       └─────────┬──────────┘       └─────────┬──────────┘
                 │  observation                 │  observation
                 └─────────────┬───────────────┘
                                v
                     back into the LLM prompt (loop)
                                │
                                v
                          final answer --> user
```

See [`docs/flow-diagram.md`](docs/flow-diagram.md) for the full annotated
Mermaid diagram and a step-by-step walkthrough.

### Project layout

```
repo-qa-agent/
├── main.go                          # entrypoint: loads .env, then calls cmd.Execute()
├── cmd/
│   ├── root.go                      # Cobra root command + shared persistent flags
│   ├── ask.go                       # `ask` subcommand — one-shot question
│   └── chat.go                      # `chat` subcommand — interactive REPL
├── internal/
│   ├── agent/agent.go               # builds the Gemini LLM + ReAct executor
│   └── tools/
│       ├── searchcode/searchcode.go # search_code tool
│       └── readfile/readfile.go     # read_file tool
├── docs/
│   └── flow-diagram.md              # Mermaid flow diagram + explanation
├── .env.example                     # template — copy to .env and add your key
├── go.mod
├── Makefile
└── README.md
```

---

## Prerequisites

1. **Go 1.21+** — [install instructions](https://go.dev/doc/install)
2. **A Gemini API key** — get one for free at
   [Google AI Studio](https://aistudio.google.com/apikey).

That's it — there's no local model to install or serve; inference runs on
Google's servers via the Gemini API.

---

## Setup

```bash
git clone <this-repo> repo-qa-agent
cd repo-qa-agent
cp .env.example .env
# then edit .env and paste in your key:
#   GEMINI_API_KEY=your-gemini-api-key-here

make tidy    # go mod tidy — downloads cobra, langchaingo, and their dependencies
make build   # compiles ./bin/repo-qa-agent
```

`.env` is listed in `.gitignore`, so your key won't accidentally be committed.
If you'd rather not use a `.env` file, you can export the variable directly
in your shell instead: `export GEMINI_API_KEY=...`. A `--api-key` flag is
also available for one-off overrides, but the env var/`.env` is preferred so
the key doesn't end up in your shell history.

> `make tidy` requires internet access to fetch Go module dependencies and
> to reach the Gemini API at request time.

---

## Usage

`repo-qa-agent` is a Cobra CLI with two subcommands: `ask` (one-shot) and
`chat` (interactive REPL). Running the binary with no subcommand also
starts `chat`, as a convenience.

```
repo-qa-agent [command] [flags]

Commands:
  ask [question]   Ask a single question and print the answer
  chat             Start an interactive REPL
  completion       Generate shell completion scripts (bash/zsh/fish/powershell)
  help             Help about any command

Flags (persistent, apply to all commands):
  -r, --repo string            Path to the repository to answer questions about (default ".")
  -m, --model string           Gemini model name (default "gemini-2.5-flash")
      --api-key string         Gemini API key (overrides GEMINI_API_KEY / .env — prefer the env var)
      --max-iterations int     Max reason/act loop iterations per question (default 8)
  -v, --verbose                Print intermediate agent reasoning and tool calls
```

The Gemini model can also be set persistently via a `GEMINI_MODEL` entry in
`.env`, if you'd rather not pass `-m` every time.

### One-shot question

```bash
./bin/repo-qa-agent ask "Where is the database connection configured?" --repo /path/to/repo --model gemini-3.6-flash
```

or via Makefile:

```bash
make ask REPO=/path/to/repo MODEL=gemini-3.6-flash Q="Where is the database connection configured?"
```

### Interactive REPL

```bash
./bin/repo-qa-agent chat --repo /path/to/repo --model gemini-3.6-flash
```

or via Makefile:

```bash
make chat REPO=/path/to/repo MODEL=gemini-2.5-flash
```

```
Repo Q&A Agent ready.
  Repository: /path/to/repo
  Model:      gemini-3.6-flash
Type a question and press Enter. Type 'exit' or press Ctrl+D to quit.

> How does authentication work in this project?
...agent searches, reads relevant files, then answers...
```

### Watch the agent think

Add `-v` / `--verbose` to see each `Action` (tool call) and `Observation`
(tool result) as the agent works through the ReAct loop before printing its
`Final Answer`:

```bash
./bin/repo-qa-agent ask "What does read_file do for a directory path?" -v
```

### Shell completion

Cobra generates completion scripts for free:

```bash
source <(./bin/repo-qa-agent completion bash)
# or: ./bin/repo-qa-agent completion zsh > "${fpath[1]}/_repo-qa-agent"
```

Run `make completion` for a quick reference.

---

## How the tools work

### `search_code(query)`

- Walks the repository tree, skipping `.git`, `node_modules`, `vendor`,
  build/dist directories, and common binary file extensions.
- Case-insensitive substring match per line (not a regex).
- Returns up to 40 matches as `relative/path:line: content`.
- Long lines are truncated to keep tool output compact.

### `read_file(path)`

- Path is relative to the repository root; absolute/`..` paths that would
  escape the root are rejected.
- Supports an optional line range suffix: `path/to/file.go:10-60` (or a
  single line `path/to/file.go:42`).
- Output is truncated (400 lines / ~20,000 chars) to protect the LLM's
  context window — the agent is instructed to re-request a narrower range
  if it needs more.
- Reading a directory path lists its contents instead of erroring.

---

## Notes & limitations

- This is a **single-agent, single-repo** tool — it doesn't index or embed
  the repository; every question triggers fresh `search_code`/`read_file`
  calls. That keeps it simple and always up to date with the files on disk,
  at the cost of re-sending relevant excerpts to the API on every question.
- **Data leaves the machine.** Unlike a local-model setup, questions and any
  file/search content the agent decides to send as tool observations are
  transmitted to Google's Gemini API. Don't point this at a repository
  containing secrets or data you can't share with Google; review
  [Google's Gemini API terms](https://ai.google.dev/gemini-api/terms) if
  that matters for your use case.
- **API key required.** Every `ask`/`chat` invocation needs a valid
  `GEMINI_API_KEY` (via `.env`, the shell environment, or `--api-key`) — the
  agent fails fast with a pointer to https://aistudio.google.com/apikey if
  none is found.
- Answer quality and cost depend on the chosen Gemini model — `gemini-2.5-flash`
  (the default) is fast and inexpensive; `gemini-2.5-pro` may reason more
  reliably through longer ReAct traces on large repos, at higher latency/cost.
  If you see `agent not finished before max iterations`, try raising
  `--max-iterations` or add `-v` to watch the actual thought/action/observation
  trace and see what's happening.
- All file access is sandboxed to the `--repo` path; the agent cannot read
  or search anything outside it.

---

## Extending

Because the agent only knows about tools implementing langchaingo's
`tools.Tool` interface (`Name() string`, `Description() string`,
`Call(ctx, input string) (string, error)`), adding a third tool (e.g.
`git_blame`, `run_tests`) is a matter of writing one more file under
`internal/tools/` and appending it to the `agentTools` slice in
`internal/agent/agent.go` — though the task here asked for exactly two, by
design.

Adding a new CLI subcommand follows the standard Cobra pattern: create a
new file in `cmd/`, define a `*cobra.Command`, and register it with
`rootCmd.AddCommand(...)` in that file's `init()`.

Swapping providers again (e.g. to Vertex AI, OpenAI, or back to a local
Ollama model) only touches `internal/agent/agent.go` — everything else
(tools, CLI, ReAct loop) is provider-agnostic via langchaingo's `llms.Model`
interface.
