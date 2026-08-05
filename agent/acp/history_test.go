package acp

import (
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/chenhg5/cc-connect/core"
)

const testSessionUUID = "019fc0f8-5192-7000-ad1e-80a46d19af65"

// writeTestSessionFile writes a realistic omp-style JSONL session file
// (session record + user/assistant/toolResult messages, thinking blocks,
// custom records) and returns its path.
func writeTestSessionFile(t *testing.T, root, uuid string) string {
	t.Helper()
	dir := filepath.Join(root, "sessions", "-projects-jibit-cloud-projectx")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(dir, "2026-08-02T05-35-27-122Z_"+uuid+".jsonl")
	lines := []string{
		`{"type":"title","v":1,"title":"","updatedAt":"2026-08-02T05:35:27.122Z"}`,
		`{"type":"session","version":3,"id":"` + uuid + `","timestamp":"2026-08-02T05:35:27.122Z","cwd":"/home/bs/projects/jibit/cloud/projectx"}`,
		`{"type":"message","id":"m1","timestamp":"2026-08-02T05:35:29.815Z","message":{"role":"user","content":[{"type":"text","text":"first user prompt"}],"attribution":"agent"}}`,
		`{"type":"message","id":"m2","timestamp":"2026-08-02T05:35:40.048Z","message":{"role":"assistant","content":[{"type":"thinking","thinking":"plan..."},{"type":"text","text":"first assistant reply"}],"api":"openai-completions","provider":"bifrost","model":"deepseek-v4-flash"}}`,
		`{"type":"message","id":"m3","timestamp":"2026-08-02T05:36:00.000Z","message":{"role":"assistant","content":[{"type":"thinking","thinking":"still thinking"}]}}`,
		`{"type":"custom","customType":"tool_execution_start","id":"c1","timestamp":"2026-08-02T05:36:01.000Z","data":{"toolCallId":"x"}}`,
		`{"type":"message","id":"m4","timestamp":"2026-08-02T05:36:02.000Z","message":{"role":"toolResult","toolCallId":"x","content":[{"type":"toolResult","toolResultId":"r1","content":[{"type":"text","text":"tool output"}]}]}}`,
		`{"type":"message","id":"m5","timestamp":"2026-08-02T05:36:10.000Z","message":{"role":"user","content":[{"type":"text","text":"follow-up"}]}}`,
	}
	content := ""
	for _, l := range lines {
		content += l + "\n"
	}
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
	return path
}

func TestGetSessionHistoryFound(t *testing.T) {
	tmp := t.TempDir()
	t.Setenv("PI_CODING_AGENT_DIR", tmp)
	writeTestSessionFile(t, tmp, testSessionUUID)

	a := &Agent{}
	entries, err := a.GetSessionHistory(t.Context(), testSessionUUID, 0)
	if err != nil {
		t.Fatalf("GetSessionHistory: %v", err)
	}
	if len(entries) != 3 {
		t.Fatalf("expected 3 entries, got %d: %+v", len(entries), entries)
	}

	want := []core.HistoryEntry{
		{Role: "user", Content: "first user prompt"},
		{Role: "assistant", Content: "first assistant reply"},
		{Role: "user", Content: "follow-up"},
	}
	for i, w := range want {
		if entries[i].Role != w.Role || entries[i].Content != w.Content {
			t.Errorf("entry %d = %+v, want role=%q content=%q", i, entries[i], w.Role, w.Content)
		}
	}
	// Timestamps parsed from the record-level field (thinking-only message
	// and toolResult must be skipped, so entry 1 is m2 at 05:35:40).
	if want, _ := time.Parse(time.RFC3339Nano, "2026-08-02T05:35:40.048Z"); !entries[1].Timestamp.Equal(want) {
		t.Errorf("entry 1 timestamp = %v, want %v", entries[1].Timestamp, want)
	}
}

func TestGetSessionHistoryLimit(t *testing.T) {
	tmp := t.TempDir()
	t.Setenv("PI_CODING_AGENT_DIR", tmp)
	writeTestSessionFile(t, tmp, testSessionUUID)

	a := &Agent{}
	entries, err := a.GetSessionHistory(t.Context(), testSessionUUID, 2)
	if err != nil {
		t.Fatalf("GetSessionHistory: %v", err)
	}
	if len(entries) != 2 {
		t.Fatalf("expected 2 entries, got %d", len(entries))
	}
	if entries[0].Content != "first assistant reply" || entries[1].Content != "follow-up" {
		t.Errorf("limit tail wrong: %+v", entries)
	}
}

func TestGetSessionHistoryUnknownID(t *testing.T) {
	tmp := t.TempDir()
	t.Setenv("PI_CODING_AGENT_DIR", tmp)
	writeTestSessionFile(t, tmp, testSessionUUID)

	a := &Agent{}
	entries, err := a.GetSessionHistory(t.Context(), "019f0000-0000-7000-0000-000000000000", 10)
	if err != nil {
		t.Fatalf("GetSessionHistory: %v", err)
	}
	if entries != nil {
		t.Fatalf("expected nil entries for unknown session, got %+v", entries)
	}
}

func TestGetSessionHistoryNoStore(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	t.Setenv("PI_CODING_AGENT_DIR", "")
	a := &Agent{}
	entries, err := a.GetSessionHistory(t.Context(), testSessionUUID, 10)
	if err != nil {
		t.Fatalf("GetSessionHistory: %v", err)
	}
	if entries != nil {
		t.Fatalf("expected nil entries with no session store, got %+v", entries)
	}
}

func TestGetSessionHistoryEmptyID(t *testing.T) {
	a := &Agent{}
	entries, err := a.GetSessionHistory(t.Context(), "", 10)
	if err != nil {
		t.Fatalf("GetSessionHistory: %v", err)
	}
	if entries != nil {
		t.Fatalf("expected nil entries for empty id, got %+v", entries)
	}
}

func TestReadSessionTitle_LastTitleWins(t *testing.T) {
	path := filepath.Join(t.TempDir(), "s.jsonl")
	content := "" +
		`{"type":"title","v":1,"title":"stale title","updatedAt":"2026-08-02T05:35:27.122Z"}` + "\n" +
		`{"type":"message","id":"m1","message":{"role":"user","content":[{"type":"text","text":"first"}]}}` + "\n" +
		`{"type":"title","v":1,"title":"current title","updatedAt":"2026-08-02T06:00:00.000Z"}` + "\n"
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
	if got := readSessionTitle(path); got != "current title" {
		t.Fatalf("readSessionTitle = %q, want the LAST title record", got)
	}
}

func TestReadSessionTitle_LastUserMessageFallback(t *testing.T) {
	path := filepath.Join(t.TempDir(), "s.jsonl")
	content := "" +
		`{"type":"message","id":"m1","message":{"role":"user","content":[{"type":"text","text":"first question"}]}}` + "\n" +
		`{"type":"message","id":"m2","message":{"role":"assistant","content":[{"type":"text","text":"reply"}]}}` + "\n" +
		`{"type":"message","id":"m3","message":{"role":"user","content":[{"type":"text","text":"latest topic"}]}}` + "\n"
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
	if got := readSessionTitle(path); got != "latest topic" {
		t.Fatalf("readSessionTitle fallback = %q, want the LAST user message", got)
	}
}

func TestReadSessionTitle_EmptyWithoutTitleOrUserText(t *testing.T) {
	path := filepath.Join(t.TempDir(), "s.jsonl")
	content := "" +
		`{"type":"title","v":1,"title":"","updatedAt":"2026-08-02T05:35:27.122Z"}` + "\n" +
		`{"type":"message","id":"m2","message":{"role":"assistant","content":[{"type":"text","text":"reply"}]}}` + "\n"
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
	if got := readSessionTitle(path); got != "" {
		t.Fatalf("readSessionTitle = %q, want empty", got)
	}
}
