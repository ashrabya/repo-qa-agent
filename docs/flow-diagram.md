# Agent Flow Diagram

```mermaid
flowchart TD
    ENV[".env file\n(GEMINI_API_KEY, optional GEMINI_MODEL)"] -- "loaded at startup\n(godotenv)" --> M["main.go"]
    M --> U["User question\n(CLI flag -q or REPL)"]
    U --> E["Agent Executor\n(langchaingo agents.Executor)"]

    E --> P["Build ReAct prompt:\nquestion + tool descriptions\n+ scratchpad of past steps"]
    P --> L["Gemini LLM\n(Google AI API, e.g. gemini-2.5-flash)"]

    L --> D{"LLM decides:\nfinal answer or tool call?"}

    D -- "Action: search_code(query)" --> SC["search_code tool\nwalks repo, grep-style\nsubstring match"]
    D -- "Action: read_file(path)" --> RF["read_file tool\nsandboxed file read\noptional line range"]
    D -- "Final Answer" --> A["Return answer to user"]

    SC --> OBS["Observation:\nmatching files + line numbers"]
    RF --> OBS2["Observation:\nfile contents (truncated if large)"]

    OBS --> P
    OBS2 --> P

    A --> U

    subgraph Repo["Local filesystem: target repository (read-only)"]
        SC
        RF
    end

    style ENV fill:#fff2cc,stroke:#b58900
    style L fill:#f5deb3,stroke:#8b5a2b
    style SC fill:#d6f5d6,stroke:#2e7d32
    style RF fill:#d6f5d6,stroke:#2e7d32
    style A fill:#dce6ff,stroke:#3355aa
```

## What's happening at each step

0. **Startup: load credentials** — `main.go` calls `godotenv.Load()` before the CLI
   runs, so a `GEMINI_API_KEY` (and optional `GEMINI_MODEL`) sitting in a local `.env`
   file is pulled into the process environment. If `.env` doesn't exist, this is a
   no-op — the key can also just be exported in the shell/CI environment directly.
1. **User asks a question** — either one-shot via `repo-qa-agent ask "..."` or
   interactively via `repo-qa-agent chat` (Cobra subcommands defined in `cmd/`).
2. **Executor builds a prompt** containing the question, the two tool descriptions, and a
   scratchpad of any previous thought/action/observation steps from this question (the
   ReAct loop state).
3. **The Gemini model reasons** about what it needs, over the network via Google's
   Generative Language API (`langchaingo`'s `llms/googleai` provider,
   authenticated with the API key resolved in step 0), and decides: answer now, or call a tool.
4. **Tool call** — the agent parses the LLM's requested action:
   - `search_code(query)` — greps the repository for a substring match, returning
     `path:line: content` for each hit.
   - `read_file(path)` — reads a file (optionally a line range like `path:10-60`),
     sandboxed to the repository root.
5. **Observation** — the tool's output is appended to the scratchpad and fed back into
   the next LLM call (step 2), so the model can decide whether it has enough information yet.
6. **Loop or finish** — this repeats (bounded by `-max-iterations`) until the LLM emits a
   final answer, which is printed to the user.

This is a standard single-agent **ReAct** (Reason + Act) loop, implemented by
langchaingo's `agents.NewOneShotAgent` + `agents.NewExecutor`, running against
Google's hosted Gemini models. Unlike the previous local-Ollama version, this
means: no model to pull ahead of time, but questions and repo excerpts sent as
tool observations are transmitted to Google's API rather than staying fully
on-device — see [Notes & limitations](../README.md#notes--limitations) in the README.
