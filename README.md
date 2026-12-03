# claude-statusline

A two-line status line for [Claude Code](https://docs.claude.com/en/docs/claude-code/statusline).

```
[Opus 5.5 ◔ medium] │ repos git:(main ±3 ↑1)   cost $2.81   cache 42m
5h ███░░░│░░░ 36% (1h33m)  7d ▌│░░░░░░░░ 5% (6d1h)  ctx █▍░░░░░░░░ 14%
```

**Line 1:** model and effort level, current folder, git branch (`±` changed files, `↑` commits to push, `↓` commits to pull), session cost, and how long the prompt cache stays warm.

**Line 2:** 5-hour and 7-day usage limits, and context window usage.
- The `│` mark shows where usage would be at an even pace. Filled past the mark means you are using the limit faster than the window passes.
- The time in brackets is how long until the limit resets.
- Limit colors: blue is fine, yellow is 75 %+ or more than 10 points ahead of pace, red is 90 %+.
- Context colors: green below 70 %, yellow from 70 %, red from 85 %.
- The bars stretch to fill the terminal width (5 to 20 cells each). If the width can't be detected, they are 10 cells. On Windows the width is read only from the `COLUMNS` environment variable, so the bars are usually 10 cells there. After a window resize the bars adjust on the next status line refresh.

## Install

Requires [Go](https://go.dev/dl/) 1.22+ and `git` on `PATH`.

```sh
go install github.com/mpodaniev/claude-statusline@latest
```

The binary goes to `~/go/bin` (`%USERPROFILE%\go\bin` on Windows).

Add this to `~/.claude/settings.json`:

macOS / Linux:

```json
"statusLine": {
  "type": "command",
  "command": "~/go/bin/claude-statusline",
  "refreshInterval": 60
}
```

Windows:

```json
"statusLine": {
  "type": "command",
  "command": "C:/Users/<you>/go/bin/claude-statusline.exe",
  "refreshInterval": 60
}
```

If `~` is not expanded, use the full path, e.g. `/Users/<you>/go/bin/claude-statusline`.

Restart Claude Code.

## Update

```sh
GOPROXY=direct go install github.com/mpodaniev/claude-statusline@latest
```

`@latest` resolves to the newest release tag (e.g. `v1.1.0`), not the latest commit on `main`. `GOPROXY=direct` reads the tags from GitHub right away; without it the Go proxy may serve an older version for a while.

On Windows PowerShell:

```powershell
$env:GOPROXY='direct'; go install github.com/mpodaniev/claude-statusline@latest
```

No restart needed: Claude Code runs the binary on every status line refresh, so the new version shows up after your next message or within `refreshInterval` seconds.
