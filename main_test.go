package main

import (
	"bytes"
	"strings"
	"testing"
)

func TestParseAgyLiveStateAndRecommend(t *testing.T) {
	statusOut := `Daemon state = running
Daemon pid = 28403
Daemon state = active
Logs: /Users/example/Library/Logs/antigravity-cli-daemon.log
Instance name: example-mac-orbital-mars (find it at https://antigravity.google.com)
`
	psOut := `
  28403 01-07:10:50 /opt/homebrew/Caskroom/antigravity-cli/1.5.27/antigravity remote-control serve
   7100    00:15:00 caffeinate -is
`
	st := ParseAgyLiveState(psOut, statusOut, 9999)
	if !st.DaemonRunning || st.DaemonPID != 28403 {
		t.Fatalf("expected running daemon 28403, got %+v", st)
	}
	if st.InstanceName != "example-mac-orbital-mars" {
		t.Fatalf("unexpected instance name %q", st.InstanceName)
	}
	if len(st.Caffeinates) != 1 || st.Caffeinates[0].PID != 7100 {
		t.Fatalf("expected caffeinate 7100, got %+v", st.Caffeinates)
	}

	if got := RecommendedNextCommand(st, ""); got != "caffeinate -is" {
		t.Errorf("when daemon already running, expected 'caffeinate -is', got %q", got)
	}

	stopped := ParseAgyLiveState("", "Daemon status: not running\nInstance name: not assigned yet\n", 9999)
	if got := RecommendedNextCommand(stopped, "my-mac"); got != "agy remote-control start --name my-mac && caffeinate -is" {
		t.Errorf("when daemon stopped, unexpected recommendation %q", got)
	}

	var buf bytes.Buffer
	RenderAgyGuide(&buf, "", RecommendedNextCommand(st, ""), st, false, false)
	rendered := buf.String()
	for _, want := range []string{
		"example-mac-orbital-mars",
		"kill 7100",
		"agy remote-control stop",
	} {
		if !strings.Contains(rendered, want) {
			t.Errorf("expected output to contain %q, got:\n%s", want, rendered)
		}
	}

	var briefReady bytes.Buffer
	RenderAgyBrief(&briefReady, RecommendedNextCommand(st, ""), st, false)
	if !strings.Contains(briefReady.String(), "READY & AWAKE") {
		t.Errorf("expected READY & AWAKE in brief output, got: %s", briefReady.String())
	}

	var briefStopped bytes.Buffer
	RenderAgyBrief(&briefStopped, RecommendedNextCommand(stopped, ""), stopped, false)
	if !strings.Contains(briefStopped.String(), "agy remote-control start && caffeinate -is") {
		t.Errorf("expected start+caffeinate in stopped brief output, got: %s", briefStopped.String())
	}
}
