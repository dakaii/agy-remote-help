package main

import (
	"flag"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
)

type RunningProc struct {
	PID     int
	Elapsed string
	Command string
}

type AgyLiveState struct {
	DaemonRunning    bool
	DaemonPID        int
	DaemonElapsed    string
	InstanceName     string
	Caffeinates      []RunningProc // standalone caffeinate or caffeinate wrapping agy
	OtherCaffeinates []RunningProc // caffeinate tied to another tool (e.g. cursor-agent)
}

func main() {
	name := flag.String("name", "", "Optional machine instance name for `agy remote-control start --name`")
	keepDisplay := flag.Bool("display", false, "Use `caffeinate -dims` to keep the display awake too (useful for Simulator UI)")
	brief := flag.Bool("brief", false, "Print a fast one-line startup reminder suitable for .zshrc")
	cmdOnly := flag.Bool("cmd", false, "Print only the command needed right now to keep Remote Control awake")
	copyClip := flag.Bool("copy", false, "Copy the recommended command to the macOS clipboard (pbcopy)")
	noColor := flag.Bool("no-color", false, "Disable ANSI color output")
	flag.Parse()

	var psOut string
	if out, err := exec.Command("ps", "-axo", "pid=,etime=,args=").Output(); err == nil {
		psOut = string(out)
	}
	var statusOut string
	if !*brief {
		if out, err := exec.Command("agy", "remote-control", "status").Output(); err == nil {
			statusOut = string(out)
		}
	}

	state := ParseAgyLiveState(psOut, statusOut, os.Getpid())
	recommended := RecommendedNextCommand(state, *name, *keepDisplay)

	if *copyClip {
		if err := copyToClipboard(recommended); err != nil {
			fmt.Fprintf(os.Stderr, "failed to copy to clipboard: %v\n", err)
			os.Exit(1)
		}
	}

	if *cmdOnly {
		fmt.Println(recommended)
		return
	}

	useColor := !*noColor && os.Getenv("NO_COLOR") == "" && isStdoutTerminal()
	if *brief {
		RenderAgyBrief(os.Stdout, recommended, state, useColor)
		return
	}
	RenderAgyGuide(os.Stdout, *name, recommended, state, *copyClip, useColor)
}

func isStdoutTerminal() bool {
	fi, err := os.Stdout.Stat()
	if err != nil {
		return false
	}
	return (fi.Mode() & os.ModeCharDevice) != 0
}

func copyToClipboard(text string) error {
	cmd := exec.Command("pbcopy")
	cmd.Stdin = strings.NewReader(text)
	return cmd.Run()
}

func ParseAgyLiveState(psOutput, statusOutput string, selfPID int) AgyLiveState {
	var st AgyLiveState

	for _, rawLine := range strings.Split(statusOutput, "\n") {
		line := strings.TrimSpace(rawLine)
		lower := strings.ToLower(line)
		if strings.HasPrefix(lower, "daemon state = running") || strings.HasPrefix(lower, "daemon state = active") {
			st.DaemonRunning = true
		}
		if strings.HasPrefix(lower, "daemon pid =") {
			val := strings.TrimSpace(strings.TrimPrefix(lower, "daemon pid ="))
			if pid, err := strconv.Atoi(val); err == nil {
				st.DaemonPID = pid
			}
		}
		if strings.HasPrefix(line, "Instance name:") {
			rawName := strings.TrimSpace(strings.TrimPrefix(line, "Instance name:"))
			if idx := strings.Index(rawName, " ("); idx != -1 {
				rawName = strings.TrimSpace(rawName[:idx])
			}
			if rawName != "" && !strings.HasPrefix(strings.ToLower(rawName), "not assigned") {
				st.InstanceName = rawName
			}
		}
	}

	for _, rawLine := range strings.Split(psOutput, "\n") {
		line := strings.TrimSpace(rawLine)
		if line == "" {
			continue
		}
		pidStr, rest, ok := cutField(line)
		if !ok {
			continue
		}
		pid, err := strconv.Atoi(pidStr)
		if err != nil || pid == selfPID {
			continue
		}
		etime, args, ok := cutField(rest)
		if !ok {
			continue
		}
		args = strings.TrimSpace(args)
		if args == "" || strings.Contains(args, "agy-remote-help") {
			continue
		}
		exe, exeArgs := splitExecutableAndArgs(args)
		base := filepath.Base(exe)

		if base == "caffeinate" {
			proc := RunningProc{
				PID:     pid,
				Elapsed: etime,
				Command: args,
			}
			if isGeneralOrAgyCaffeinate(exeArgs) {
				st.Caffeinates = append(st.Caffeinates, proc)
			} else {
				st.OtherCaffeinates = append(st.OtherCaffeinates, proc)
			}
			continue
		}

		if (base == "agy" || base == "antigravity") && !strings.Contains(exe, ".app/Contents/") {
			if hasSubcommand(exeArgs, "remote-control", "serve") {
				st.DaemonRunning = true
				if st.DaemonPID == 0 {
					st.DaemonPID = pid
				}
				st.DaemonElapsed = etime
			}
		}
	}

	return st
}

// isGeneralOrAgyCaffeinate returns true when caffeinate has no wrapped utility
// (standalone keep-awake like `caffeinate -is`) or wraps `agy`/`antigravity`.
func isGeneralOrAgyCaffeinate(exeArgs string) bool {
	fields := strings.Fields(exeArgs)
	for i := 0; i < len(fields); i++ {
		f := fields[i]
		if f == "-t" || f == "-w" {
			i++
			continue
		}
		if strings.HasPrefix(f, "-") {
			continue
		}
		targetBase := filepath.Base(f)
		return targetBase == "agy" || targetBase == "antigravity"
	}
	return true
}

func RecommendedNextCommand(state AgyLiveState, customName string, keepDisplay bool) string {
	caffCmd := "caffeinate -is"
	if keepDisplay {
		caffCmd = "caffeinate -dims"
	}
	startPart := "agy remote-control start"
	if s := strings.TrimSpace(customName); s != "" {
		startPart += " --name " + shellQuoteIfNeeded(s)
	}
	if state.DaemonRunning && strings.TrimSpace(customName) == "" {
		return caffCmd
	}
	return startPart + " && " + caffCmd
}

func shellQuoteIfNeeded(s string) string {
	if s == "" {
		return "''"
	}
	for _, r := range s {
		if !(r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z' || r >= '0' && r <= '9' || r == '-' || r == '_' || r == '.' || r == '/' || r == '~') {
			return "'" + strings.ReplaceAll(s, "'", "'\\''") + "'"
		}
	}
	return s
}

func hasSubcommand(exeArgs, sub1, sub2 string) bool {
	fields := strings.Fields(exeArgs)
	for i := 0; i+1 < len(fields); i++ {
		if fields[i] == sub1 && fields[i+1] == sub2 {
			return true
		}
	}
	return false
}

func cutField(s string) (field, rest string, ok bool) {
	s = strings.TrimSpace(s)
	if s == "" {
		return "", "", false
	}
	idx := strings.IndexAny(s, " \t")
	if idx == -1 {
		return s, "", true
	}
	return s[:idx], strings.TrimSpace(s[idx+1:]), true
}

func splitExecutableAndArgs(cmd string) (exe, rest string) {
	idx := strings.IndexAny(cmd, " \t")
	if idx == -1 {
		return cmd, ""
	}
	return cmd[:idx], strings.TrimSpace(cmd[idx+1:])
}

func joinPIDs(procs []RunningProc) string {
	out := make([]string, 0, len(procs))
	for _, p := range procs {
		out = append(out, strconv.Itoa(p.PID))
	}
	return strings.Join(out, " ")
}

func formatDaemonSummary(state AgyLiveState) string {
	if state.DaemonPID > 0 {
		s := fmt.Sprintf("PID %d", state.DaemonPID)
		if state.DaemonElapsed != "" {
			s += ", up " + state.DaemonElapsed
		}
		return s
	}
	if state.DaemonElapsed != "" {
		return "up " + state.DaemonElapsed
	}
	return ""
}

func RenderAgyBrief(w io.Writer, recommended string, state AgyLiveState, color bool) {
	var bold, green, yellow, cyan, dim, reset string
	if color {
		bold = "\033[1m"
		green = "\033[1;32m"
		yellow = "\033[1;33m"
		cyan = "\033[0;36m"
		dim = "\033[2m"
		reset = "\033[0m"
	}

	daemonInfo := formatDaemonSummary(state)

	if state.DaemonRunning && len(state.Caffeinates) > 0 {
		detail := "caffeinate PID " + joinPIDs(state.Caffeinates)
		if daemonInfo != "" {
			detail = "daemon " + daemonInfo + " · " + detail
		}
		fmt.Fprintf(w, "💡 %sAntigravity remote:%s %sREADY & AWAKE%s (%s)  %s[full guide: agy-remote-help]%s\n",
			bold, reset, green, reset, detail, dim, reset)
		return
	}

	if state.DaemonRunning {
		var details []string
		if daemonInfo != "" {
			details = append(details, daemonInfo)
		}
		action := "keep awake"
		if len(state.OtherCaffeinates) > 0 {
			details = append(details, "only external caffeinate PID "+joinPIDs(state.OtherCaffeinates))
			action = "keep awake independently"
		} else {
			details = append(details, "no caffeinate, Mac may sleep")
		}
		fmt.Fprintf(w, "💡 %sAntigravity remote:%s %sDAEMON RUNNING%s (%s) → %s: %s%s%s  %s[details/copy: agy-remote-help]%s\n",
			bold, reset, yellow, reset, strings.Join(details, " · "), action, cyan, recommended, reset, dim, reset)
		return
	}

	detail := "daemon not running · no caffeinate"
	if len(state.Caffeinates) > 0 {
		detail = "daemon not running · caffeinate PID " + joinPIDs(state.Caffeinates) + " active"
	} else if len(state.OtherCaffeinates) > 0 {
		detail = "daemon not running · external caffeinate PID " + joinPIDs(state.OtherCaffeinates) + " active"
	}
	fmt.Fprintf(w, "💡 %sAntigravity remote:%s %sSTOPPED%s (%s) → start: %s%s%s  %s[details/copy: agy-remote-help]%s\n",
		bold, reset, yellow, reset, detail, cyan, recommended, reset, dim, reset)
}

func RenderAgyGuide(w io.Writer, customName, recommended string, state AgyLiveState, copied, color bool) {
	var bold, green, yellow, cyan, dim, reset string
	if color {
		bold = "\033[1m"
		green = "\033[1;32m"
		yellow = "\033[1;33m"
		cyan = "\033[0;36m"
		dim = "\033[2m"
		reset = "\033[0m"
	}

	fmt.Fprintf(w, "%sAntigravity (`agy`) Remote Control & Keep-Awake — Quick Commands%s\n\n", bold, reset)

	if state.DaemonRunning {
		pidInfo := formatDaemonSummary(state)
		fmt.Fprintf(w, "%s● Remote Control Daemon: RUNNING%s", green, reset)
		if pidInfo != "" {
			fmt.Fprintf(w, " (%s)", pidInfo)
		}
		fmt.Fprintln(w)
		if state.InstanceName != "" {
			fmt.Fprintf(w, "  • Machine name on antigravity.google.com: %s%s%s\n", bold, state.InstanceName, reset)
		}
	} else {
		fmt.Fprintf(w, "%s○ Remote Control Daemon: STOPPED%s (background LaunchAgent not running)\n", yellow, reset)
	}

	if len(state.Caffeinates) > 0 {
		for _, c := range state.Caffeinates {
			fmt.Fprintf(w, "%s● Sleep prevention: ACTIVE%s (PID %d, up %s: %s)\n", green, reset, c.PID, c.Elapsed, c.Command)
		}
	} else if len(state.OtherCaffeinates) > 0 {
		for _, c := range state.OtherCaffeinates {
			fmt.Fprintf(w, "%s◐ Sleep prevention: TIED TO ANOTHER COMMAND%s (PID %d, up %s: %s)\n", yellow, reset, c.PID, c.Elapsed, c.Command)
		}
		fmt.Fprintf(w, "  %s• Note: sleep prevention will end when that command exits; run caffeinate standalone for Antigravity.%s\n", dim, reset)
	} else {
		fmt.Fprintf(w, "%s○ Sleep prevention (`caffeinate`): NOT RUNNING%s — Mac may sleep when idle and disconnect remote sessions\n", yellow, reset)
	}
	fmt.Fprintln(w)

	alreadyReady := state.DaemonRunning && len(state.Caffeinates) > 0 && strings.TrimSpace(customName) == ""
	if alreadyReady {
		fmt.Fprintf(w, "%s1. Status right now (phone/web access to this Mac + Simulator):%s\n", bold, reset)
		fmt.Fprintf(w, "   %sAlready running & awake!%s Open https://antigravity.google.com and pick this machine in the instance switcher.\n", green, reset)
		if copied {
			fmt.Fprintf(w, "   %s(Copied %q to clipboard!)%s\n", green, recommended, reset)
		}
		fmt.Fprintln(w)
	} else if state.DaemonRunning && strings.TrimSpace(customName) == "" {
		fmt.Fprintf(w, "%s1. What to run right now (daemon is already running — only sleep prevention is missing):%s\n", bold, reset)
		fmt.Fprintf(w, "   %s%s%s\n", cyan, recommended, reset)
		if copied {
			fmt.Fprintf(w, "   %s(Copied to clipboard!)%s\n", green, reset)
		}
		fmt.Fprintf(w, "   %sBecause `agy remote-control` runs as a background LaunchAgent, run `caffeinate` standalone (prevents idle sleep on battery & system sleep on AC).%s\n", dim, reset)
		fmt.Fprintf(w, "   %sThen open https://antigravity.google.com and pick this machine in the instance switcher.%s\n\n", dim, reset)
	} else {
		fmt.Fprintf(w, "%s1. What to run right now (starts background daemon, then keeps this Mac awake):%s\n", bold, reset)
		fmt.Fprintf(w, "   %s%s%s\n", cyan, recommended, reset)
		if copied {
			fmt.Fprintf(w, "   %s(Copied to clipboard!)%s\n", green, reset)
		}
		fmt.Fprintf(w, "   %sThen open https://antigravity.google.com and pick this machine in the instance switcher.%s\n\n", dim, reset)
	}

	startName := "my-mac"
	if strings.TrimSpace(customName) != "" {
		startName = strings.TrimSpace(customName)
	}
	fmt.Fprintf(w, "%s2. Full Remote Control daemon commands (background LaunchAgent):%s\n", bold, reset)
	fmt.Fprintf(w, "   %sagy remote-control start --name %s%s   %s# Register/start (or rename) persistent daemon%s\n", cyan, shellQuoteIfNeeded(startName), reset, dim, reset)
	fmt.Fprintf(w, "   %sagy remote-control status%s                  %s# Show daemon PID & instance name%s\n", cyan, reset, dim, reset)
	fmt.Fprintf(w, "   %scaffeinate -is%s                             %s# Keep Mac awake on battery (idle) & AC (system); display can sleep%s\n", cyan, reset, dim, reset)
	fmt.Fprintf(w, "   %scaffeinate -dims%s                           %s# Keep Mac + display awake (useful for Simulator UI)%s\n\n", cyan, reset, dim, reset)

	fmt.Fprintf(w, "%s3. Other modes:%s\n", bold, reset)
	fmt.Fprintf(w, "   %scaffeinate -is agy --remote-control%s        %s# Single-terminal session (closes when TUI exits)%s\n", cyan, reset, dim, reset)
	fmt.Fprintf(w, "   %sagy --remote-agent%s                         %s# Cloud VM coding (no local Simulator; no caffeinate needed)%s\n\n", cyan, reset, dim, reset)

	fmt.Fprintf(w, "%s4. Stop when you're done:%s\n", bold, reset)
	if len(state.Caffeinates) > 0 {
		fmt.Fprintf(w, "   %skill %s%s                                  %s# Let Mac sleep normally again (or Ctrl+C)%s\n", cyan, joinPIDs(state.Caffeinates), reset, dim, reset)
	} else {
		fmt.Fprintf(w, "   Press %sCtrl+C%s on %scaffeinate%s so your Mac sleeps normally again.\n", bold, reset, cyan, reset)
	}
	fmt.Fprintf(w, "   %sagy remote-control stop%s                    %s# Optional: stop & unregister background daemon%s\n", cyan, reset, dim, reset)
}
