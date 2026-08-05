package acp

import (
	"bufio"
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/chenhg5/cc-connect/core"
)

// sessionStoreRoot returns the agent session-store root. omp and the pi
// CLI share the JSONL session format, so the same reader serves both:
// $PI_CODING_AGENT_DIR/sessions when the env var is set, otherwise
// ~/.omp/agent/sessions (omp) with a fallback to ~/.pi/agent/sessions
// (pi CLI) when no omp store exists.
func sessionStoreRoot() string {
	if d := os.Getenv("PI_CODING_AGENT_DIR"); d != "" {
		return filepath.Join(d, "sessions")
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return ""
	}
	ompDir := filepath.Join(home, ".omp", "agent", "sessions")
	if _, err := os.Stat(ompDir); err == nil {
		return ompDir
	}
	return filepath.Join(home, ".pi", "agent", "sessions")
}

// GetSessionHistory implements core.HistoryProvider for the acp agent by
// reading the session JSONL store directly.
//
// The ACP protocol has no history method: omp's session/list,
// _omp/sessions/listAll and _omp/chats/byCwd return session metadata only
// (sessionId, cwd, title, updatedAt, messageCount — no message content,
// verified in omp v17.1.3 cli.js). Session files live at
// <root>/<slug>/<ts>_<uuid>.jsonl with one JSON object per line — the same
// format the pi agent reads, so non-omp ACP agents without a JSONL store
// simply get an empty history (no error).
func (a *Agent) GetSessionHistory(_ context.Context, sessionID string, limit int) ([]core.HistoryEntry, error) {
	if sessionID == "" {
		return nil, nil
	}
	path := findSessionFileRec(sessionStoreRoot(), sessionID)
	if path == "" {
		return nil, nil
	}
	return readSessionHistory(path, limit)
}

// findSessionFileRec locates the .jsonl file whose filename uuid matches
// sessionID, walking the slug subdirectories of the session store. Files
// are named <timestamp>_<uuid>.jsonl; the uuid is extracted after the last
// "_" and matched exactly (same convention as the pi agent) to avoid
// partial-match confusion.
func findSessionFileRec(root, sessionID string) string {
	var found string
	err := filepath.WalkDir(root, func(path string, d os.DirEntry, err error) error {
		if err != nil || d.IsDir() || found != "" {
			return nil
		}
		name := d.Name()
		if !strings.HasSuffix(name, ".jsonl") {
			return nil
		}
		base := strings.TrimSuffix(name, ".jsonl")
		if idx := strings.LastIndex(base, "_"); idx >= 0 && base[idx+1:] == sessionID {
			found = path
			return filepath.SkipAll
		}
		return nil
	})
	if err != nil {
		slog.Warn("acp: walk session store", "root", root, "error", err)
	}
	return found
}

// readSessionHistory reads user/assistant messages from a session JSONL
// file. Content is the first text block of each message (thinking and
// toolCall blocks are skipped). Timestamps come from the record-level
// timestamp field; entries without a parseable timestamp keep the zero
// value. Returns the last `limit` entries, or all of them when limit <= 0.
func readSessionHistory(path string, limit int) ([]core.HistoryEntry, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()

	scanner := bufio.NewScanner(f)
	scanner.Buffer(make([]byte, 0, 64*1024), 1*1024*1024)

	var all []core.HistoryEntry
	for scanner.Scan() {
		var entry map[string]any
		if err := json.Unmarshal(scanner.Bytes(), &entry); err != nil {
			continue
		}
		if entry["type"] != "message" {
			continue
		}
		msg, _ := entry["message"].(map[string]any)
		if msg == nil {
			continue
		}
		role, _ := msg["role"].(string)
		if role != "user" && role != "assistant" {
			continue
		}

		var text string
		content, _ := msg["content"].([]any)
		for _, c := range content {
			item, _ := c.(map[string]any)
			if item != nil {
				if t, ok := item["text"].(string); ok && t != "" {
					text = t
					break
				}
			}
		}
		if text == "" {
			continue
		}

		var ts time.Time
		if tsStr, ok := entry["timestamp"].(string); ok {
			ts, _ = time.Parse(time.RFC3339Nano, tsStr)
		}
		all = append(all, core.HistoryEntry{Role: role, Content: text, Timestamp: ts})
	}
	if err := scanner.Err(); err != nil {
		return nil, fmt.Errorf("acp: read history: %w", err)
	}

	if limit > 0 && len(all) > limit {
		all = all[len(all)-limit:]
	}
	return all, nil
}

// sessionTitle returns a display title for a session: the LAST title record's
// title if present, else the last user text message (omp rewrites its title
// record as the conversation evolves, so "latest" reflects the current
// topic). Empty when neither exists. Used to fill summary for /ls entries
// whose session/list metadata carries no title.
func sessionTitle(root, sessionID string) string {
	path := findSessionFileRec(root, sessionID)
	if path == "" {
		return ""
	}
	return readSessionTitle(path)
}

func readSessionTitle(path string) string {
	f, err := os.Open(path)
	if err != nil {
		return ""
	}
	defer f.Close()

	scanner := bufio.NewScanner(f)
	scanner.Buffer(make([]byte, 0, 64*1024), 1*1024*1024)
	var lastTitle, lastUserText string
	for scanner.Scan() {
		var rec struct {
			Type    string `json:"type"`
			Title   string `json:"title"`
			Message *struct {
				Role    string `json:"role"`
				Content []struct {
					Type string `json:"type"`
					Text string `json:"text"`
				} `json:"content"`
			} `json:"message"`
		}
		if err := json.Unmarshal(scanner.Bytes(), &rec); err != nil {
			continue
		}
		if rec.Type == "title" {
			if t := strings.TrimSpace(rec.Title); t != "" {
				lastTitle = t
			}
		}
		if rec.Type == "message" && rec.Message != nil && rec.Message.Role == "user" {
			for _, b := range rec.Message.Content {
				if b.Type == "text" {
					if t := strings.TrimSpace(b.Text); t != "" {
						lastUserText = t
					}
				}
			}
		}
	}
	if lastTitle != "" {
		return truncateForSummary(lastTitle)
	}
	return truncateForSummary(lastUserText)
}

// truncateForSummary bounds a session summary to 200 runes so oversized
// first messages don't bloat /ls metadata.
func truncateForSummary(s string) string {
	r := []rune(s)
	if len(r) <= 200 {
		return s
	}
	return string(r[:200])
}
