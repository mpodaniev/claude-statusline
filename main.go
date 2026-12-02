// Status line for Claude Code.
// Claude Code passes JSON on stdin; the program prints lines to stdout.
//
//	[Opus 5.5 ◔ medium] │ repos git:(main ±3 ↑1)   cost $2.81   cache 42m
//	5h ███░░░│░░░ 36% (1h33m)  7d ▌│░░░░░░░░ 5% (6d1h)  ctx █▍░░░░░░░░ 14%
package main

import (
	"context"
	"encoding/json"
	"fmt"
	"math"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"
)

// ---- Input from Claude Code ----

type limit struct {
	UsedPercentage *float64 `json:"used_percentage"`
	ResetsAt       *float64 `json:"resets_at"` // unix seconds
}

type input struct {
	Cwd       string `json:"cwd"`
	Workspace *struct {
		CurrentDir string `json:"current_dir"`
	} `json:"workspace"`
	Model struct {
		DisplayName string `json:"display_name"`
	} `json:"model"`
	ContextWindow *struct {
		UsedPercentage *float64 `json:"used_percentage"`
	} `json:"context_window"`
	Cost *struct {
		TotalUSD *float64 `json:"total_cost_usd"`
	} `json:"cost"`
	RateLimits *struct {
		FiveHour *limit `json:"five_hour"`
		SevenDay *limit `json:"seven_day"`
	} `json:"rate_limits"`
	Effort *struct {
		Level string `json:"level"`
	} `json:"effort"`
	PromptCache *struct {
		Warm            bool     `json:"warm"`
		CachingObserved bool     `json:"caching_observed"`
		ExpiresAt       *float64 `json:"expires_at"` // unix seconds
	} `json:"prompt_cache"`
}

// ---- Colors ----

const (
	reset   = "\x1b[0m"
	bold    = "\x1b[1m"
	dim     = "\x1b[2m"
	red     = "\x1b[31m"
	green   = "\x1b[32m"
	yellow  = "\x1b[33m"
	blue    = "\x1b[94m"
	magenta = "\x1b[35m"
	cyan    = "\x1b[36m"
)

func paint(color, s string) string { return color + s + reset }

// ---- Appearance ----

const (
	barWidth     = 10 // used when the terminal width is unknown
	barMin       = 5
	barMax       = 20
	edgeMargin   = 4 // room for the padding Claude Code adds around the status line
	gap          = "   "
	gapShort     = "  "
	contextWarn  = 70
	contextAlert = 85
)

var effortSymbols = map[string]string{
	"low": "○", "medium": "◔", "high": "◑", "xhigh": "◕", "max": "●",
}

func main() {
	var in input
	_ = json.NewDecoder(os.Stdin).Decode(&in)

	dir := in.Cwd
	if in.Workspace != nil && in.Workspace.CurrentDir != "" {
		dir = in.Workspace.CurrentDir
	}

	lines := []string{headerLine(in, dir)}
	if second := secondLine(in, barSize(in)); second != "" {
		lines = append(lines, second)
	}
	fmt.Print(strings.Join(lines, "\n"))
}

func secondLine(in input, w int) string {
	var parts []string
	for _, part := range []string{usageLine(in, w), contextLine(in, w)} {
		if part != "" {
			parts = append(parts, part)
		}
	}
	return strings.Join(parts, gapShort)
}

// barSize splits the free width of the second line evenly between its bars.
func barSize(in input) int {
	cols := termWidth()
	if cols <= 0 {
		return barWidth
	}
	bars, reserve := 0, 0
	if rl := in.RateLimits; rl != nil {
		for _, l := range []*limit{rl.FiveHour, rl.SevenDay} {
			if l != nil && l.UsedPercentage != nil {
				bars++
				// Reserve the longest reset time, so bars do not jump as it ticks down.
				reserve += len(" (6d23h)") - visibleLen(resetPart(l))
			}
		}
	}
	if cw := in.ContextWindow; cw != nil && cw.UsedPercentage != nil {
		bars++
	}
	if bars == 0 {
		return barWidth
	}
	free := cols - edgeMargin - visibleLen(secondLine(in, 0)) - reserve
	return max(barMin, min(barMax, free/bars))
}

func termWidth() int {
	if n := ttyWidth(); n > 0 {
		return n
	}
	n, _ := strconv.Atoi(os.Getenv("COLUMNS"))
	return n
}

var ansi = regexp.MustCompile(`\x1b\[[0-9;]*m`)

func visibleLen(s string) int { return utf8.RuneCountInString(ansi.ReplaceAllString(s, "")) }

// [Opus 5.5 ◔ medium] │ project git:(branch ±3 ↑1 ↓2)   cost $2.81   cache 42m
func headerLine(in input, dir string) string {
	model := in.Model.DisplayName
	if model == "" {
		model = "?"
	}
	if in.Effort != nil && in.Effort.Level != "" {
		level := strings.ToLower(in.Effort.Level)
		if sym := effortSymbols[level]; sym != "" {
			model += " " + sym
		}
		model += " " + level
	}

	s := paint(cyan, "["+model+"]")
	if dir != "" {
		s += " " + paint(dim, "│") + " " + paint(yellow, filepath.Base(dir))
		if g := gitPart(dir); g != "" {
			s += " " + g
		}
	}
	if in.Cost != nil && in.Cost.TotalUSD != nil {
		s += gap + paint(dim, "cost ") + fmt.Sprintf("$%.2f", *in.Cost.TotalUSD)
	}
	if c := cachePart(in); c != "" {
		s += gap + c
	}
	return s
}

func gitPart(dir string) string {
	ctx, cancel := context.WithTimeout(context.Background(), time.Second)
	defer cancel()
	out, err := exec.CommandContext(ctx, "git", "-C", dir,
		"--no-optional-locks", "status", "--porcelain=v2", "--branch").Output()
	if err != nil {
		return ""
	}

	branch, changed, ahead, behind := "", 0, 0, 0
	for _, line := range strings.Split(string(out), "\n") {
		switch {
		case strings.HasPrefix(line, "# branch.head "):
			branch = strings.TrimPrefix(line, "# branch.head ")
		case strings.HasPrefix(line, "# branch.ab "):
			fmt.Sscanf(strings.TrimPrefix(line, "# branch.ab "), "+%d -%d", &ahead, &behind)
		case line != "" && !strings.HasPrefix(line, "#"):
			changed++
		}
	}
	if branch == "" {
		return ""
	}
	if branch == "(detached)" {
		branch = "detached"
	}

	inner := paint(cyan, branch)
	if changed > 0 {
		inner += paint(yellow, fmt.Sprintf(" ±%d", changed))
	}
	if ahead > 0 {
		inner += paint(cyan, fmt.Sprintf(" ↑%d", ahead))
	}
	if behind > 0 {
		inner += paint(cyan, fmt.Sprintf(" ↓%d", behind))
	}
	return paint(magenta, "git:(") + inner + paint(magenta, ")")
}

// ctx █░░░░░ 8%
func contextLine(in input, w int) string {
	cw := in.ContextWindow
	if cw == nil || cw.UsedPercentage == nil {
		return ""
	}
	p := *cw.UsedPercentage
	color := green
	switch {
	case p >= contextAlert:
		color = red
	case p >= contextWarn:
		color = yellow
	}
	return paint(dim, "ctx ") + bar(p, w, color) + " " + paint(color, pct(p))
}

// 5h ██░│░░ 36% (1h33m)  7d │░░░░░ 5% (6d1h)
func usageLine(in input, w int) string {
	if in.RateLimits == nil {
		return ""
	}
	var parts []string
	if l := in.RateLimits.FiveHour; l != nil && l.UsedPercentage != nil {
		parts = append(parts, paint(dim, "5h ")+limitPart(l, 5*time.Hour, w))
	}
	if l := in.RateLimits.SevenDay; l != nil && l.UsedPercentage != nil {
		parts = append(parts, paint(dim, "7d ")+limitPart(l, 7*24*time.Hour, w))
	}
	return strings.Join(parts, gapShort)
}

func limitPart(l *limit, window time.Duration, w int) string {
	p := *l.UsedPercentage
	left := untilReset(l)
	plan := planPercent(left, window)

	color := blue
	switch {
	case p >= 90:
		color = red
	case p >= 75, plan >= 0 && p > plan+10:
		color = yellow
	}

	return barWithPlan(p, plan, w, color) + " " + paint(color, pct(p)) + resetPart(l)
}

func untilReset(l *limit) time.Duration {
	if l.ResetsAt == nil {
		return 0
	}
	return time.Until(time.Unix(int64(*l.ResetsAt), 0))
}

// " (1h33m)", or "" if the reset time is unknown.
func resetPart(l *limit) string {
	if left := untilReset(l); left > 0 {
		return " (" + duration(left) + ")"
	}
	return ""
}

// Percent of the limit that would be used by now at an even pace:
// the share of the window that has already passed. -1 if the reset time is unknown.
func planPercent(left, window time.Duration) float64 {
	if left <= 0 || left > window {
		return -1
	}
	return (1 - float64(left)/float64(window)) * 100
}

// cache 42m: how long the prompt cache stays warm. After that the next message
// re-reads the whole context, which is slower and uses more of the limit.
func cachePart(in input) string {
	c := in.PromptCache
	if c == nil || !c.CachingObserved {
		return ""
	}
	var left time.Duration
	if c.Warm && c.ExpiresAt != nil {
		left = time.Until(time.Unix(int64(*c.ExpiresAt), 0))
	}
	if left <= 0 {
		return paint(dim, "cache ") + paint(yellow, "cold")
	}
	color := green
	if left < 5*time.Minute {
		color = yellow
	}
	return paint(dim, "cache ") + paint(color, duration(left))
}

// ---- Helpers ----

var partialBlocks = []string{"▏", "▎", "▍", "▌", "▋", "▊", "▉"}

func bar(p float64, w int, color string) string { return barWithPlan(p, -1, w, color) }

// Bar with a │ mark where the percent would be at an even pace (plan < 0: no mark).
// ██│░░░░░░░: within the pace, ████│█░░░░: ahead of the pace.
// The last cell is filled partially (in 1/8 steps), so even 1% is visible.
func barWithPlan(p, plan float64, w int, color string) string {
	eighths := int(math.Round(clamp(p) / 100 * float64(w) * 8))
	if p > 0 && eighths == 0 {
		eighths = 1
	}
	full, part := eighths/8, eighths%8
	mark := -1
	if plan >= 0 {
		mark = min(int(math.Round(clamp(plan)/100*float64(w))), w-1)
	}
	if mark == 0 {
		mark = -1 // at the start of the window the mark would hide the first percents
	}

	var b strings.Builder
	for i := 0; i < w; i++ {
		switch {
		case i == mark:
			b.WriteString(paint(bold, "│"))
		case i < full:
			b.WriteString(paint(color, "█"))
		case i == full && part > 0:
			b.WriteString(paint(color, partialBlocks[part-1]))
		default:
			b.WriteString(paint(dim, "░"))
		}
	}
	return b.String()
}

func pct(p float64) string { return fmt.Sprintf("%d%%", int(math.Round(clamp(p)))) }

func clamp(p float64) float64 { return math.Max(0, math.Min(100, p)) }

// 6d4h / 4h30m / 12m
func duration(d time.Duration) string {
	m := int(d.Minutes())
	days, hours, mins := m/1440, m%1440/60, m%60
	switch {
	case days > 0:
		return fmt.Sprintf("%dd%dh", days, hours)
	case hours > 0:
		return fmt.Sprintf("%dh%dm", hours, mins)
	default:
		return fmt.Sprintf("%dm", mins)
	}
}
