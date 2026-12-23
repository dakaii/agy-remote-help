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
  28403 01-07:10:50 /opt/homebrew/Caskroom/antigravity-cli/1.5.27,6126849739325440/antigravity remote-control serve
   7100    00:15:00 caffeinate -is
   7200    00:05:00 caffeinate -is cursor-agent worker --name my-mac start
`
	st := ParseAgyLiveState(psOut, statusOut, 9999)
	if !st.DaemonRunning || st.DaemonPID != 28403 {
		t.Fatalf("expected running daemon 28403, got %+v", st)
	}
	if st.InstanceName != "example-mac-orbital-mars" {
		t.Fatalf("unexpected instance name %q", st.InstanceName)
	}
	if len(st.Caffeinates) != 1 || st.Caffeinates[0].PID != 7100 {
		t.Fatalf("expected standalone caffeinate 7100, got %+v", st.Caffeinates)
	}
	if len(st.OtherCaffeinates) != 1 || st.OtherCaffeinates[0].PID != 7200 {
		t.Fatalf("expected worker-bound caffeinate 7200 in OtherCaffeinates, got %+v", st.OtherCaffeinates)
	}

	if got := RecommendedNextCommand(st, "", false); got != "caffeinate -is" {
		t.Errorf("when daemon already running, expected 'caffeinate -is', got %q", got)
	}
	if got := RecommendedNextCommand(st, "", true); got != "caffeinate -dims" {
		t.Errorf("with --display, expected 'caffeinate -dims', got %q", got)
	}

	stopped := ParseAgyLiveState("", "Daemon status: not running\nInstance name: not assigned yet\n", 9999)
	if got := RecommendedNextCommand(stopped, "my-mac", false); got != "agy remote-control start --name my-mac && caffeinate -is" {
		t.Errorf("when daemon stopped, unexpected recommendation %q", got)
	}

	var buf bytes.Buffer
	RenderAgyGuide(&buf, "", RecommendedNextCommand(st, "", false), st, false, false)
	rendered := buf.String()
	for _, want := range []string{
		"example-mac-orbital-mars",
		"Already running & awake!",
		"kill 7100",
		"agy remote-control stop",
	} {
		if !strings.Contains(rendered, want) {
			t.Errorf("expected output to contain %q, got:\n%s", want, rendered)
		}
	}
	if strings.Contains(rendered, "kill 7100 7200") || strings.Contains(rendered, "kill 7200") {
		t.Errorf("should not suggest killing cursor-agent's caffeinate 7200:\n%s", rendered)
	}

	var briefReady bytes.Buffer
	RenderAgyBrief(&briefReady, RecommendedNextCommand(st, "", false), st, false)
	if !strings.Contains(briefReady.String(), "READY & AWAKE (daemon PID 28403, up 01-07:10:50 · caffeinate PID 7100)") {
		t.Errorf("expected detailed READY & AWAKE in brief output, got: %s", briefReady.String())
	}

	var briefStopped bytes.Buffer
	RenderAgyBrief(&briefStopped, RecommendedNextCommand(stopped, "", false), stopped, false)
	if !strings.Contains(briefStopped.String(), "STOPPED (daemon not running · no caffeinate) → start: agy remote-control start && caffeinate -is") {
		t.Errorf("expected detailed STOPPED brief output, got: %s", briefStopped.String())
	}
}

func TestBriefClarifiesRunningDaemonWithoutCaffeinate(t *testing.T) {
	psDaemonOnly := `
  28403 01-07:10:50 /opt/homebrew/Caskroom/antigravity-cli/1.5.27/antigravity remote-control serve
`
	st := ParseAgyLiveState(psDaemonOnly, "", 9999)
	var brief bytes.Buffer
	RenderAgyBrief(&brief, RecommendedNextCommand(st, "", false), st, false)
	got := brief.String()
	want := "DAEMON RUNNING (PID 28403, up 01-07:10:50 · no caffeinate, Mac may sleep) → keep awake: caffeinate -is"
	if !strings.Contains(got, want) {
		t.Errorf("expected %q in brief output, got: %s", want, got)
	}

	var guide bytes.Buffer
	RenderAgyGuide(&guide, "", RecommendedNextCommand(st, "", false), st, false, false)
	if !strings.Contains(guide.String(), "daemon is already running — only sleep prevention is missing") {
		t.Errorf("expected guide to explain why only caffeinate is recommended, got:\n%s", guide.String())
	}

	// Only cursor-agent's caffeinate is running — should NOT mark Antigravity READY & AWAKE.
	psWorkerCaff := psDaemonOnly + "  7200 00:05:00 caffeinate -is cursor-agent worker start\n"
	stOther := ParseAgyLiveState(psWorkerCaff, "", 9999)
	var briefOther bytes.Buffer
	RenderAgyBrief(&briefOther, RecommendedNextCommand(stOther, "", false), stOther, false)
	if strings.Contains(briefOther.String(), "READY & AWAKE") {
		t.Errorf("worker-bound caffeinate should not trigger READY & AWAKE: %s", briefOther.String())
	}
	wantOther := "DAEMON RUNNING (PID 28403, up 01-07:10:50 · only external caffeinate PID 7200) → keep awake independently: caffeinate -is"
	if !strings.Contains(briefOther.String(), wantOther) {
		t.Errorf("expected %q in brief output, got: %s", wantOther, briefOther.String())
	}
}
