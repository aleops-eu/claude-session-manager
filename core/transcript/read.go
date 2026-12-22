// Package transcript reads and rewrites Claude Code session .jsonl files.
package transcript

import (
	"bufio"
	"encoding/json"
	"errors"
	"io"
	"os"
	"strings"
	"time"
)

// Meta is metadata extracted from a session transcript.
type Meta struct {
	SessionID   string    `json:"sessionId"`
	CustomTitle string    `json:"customTitle"`
	AITitle     string    `json:"aiTitle"`
	FirstPrompt string    `json:"firstPrompt"`
	Cwds        []string  `json:"cwds"`   // unique, in order of appearance
	Models      []string  `json:"models"` // without "<synthetic>", in order of appearance
	LastModel   string    `json:"lastModel"`
	Created     time.Time `json:"created"`
	Modified    time.Time `json:"modified"`
	Messages    int       `json:"messages"`
	GitBranch   string    `json:"gitBranch"`
	Version     string    `json:"version"`
	Recognized  bool      `json:"recognized"`
	// RemoteSession is the Remote Control session id (cse_…) Claude Code
	// recorded for this conversation, empty if Remote Control never ran.
	RemoteSession string `json:"remoteSession"`
	// RemoteURL is where the Remote Control session opens on claude.ai.
	RemoteURL string `json:"remoteUrl"`
}

type line struct {
	Type        string          `json:"type"`
	SessionID   string          `json:"sessionId"`
	Cwd         string          `json:"cwd"`
	Timestamp   string          `json:"timestamp"`
	IsMeta      bool            `json:"isMeta"`
	IsSidechain bool            `json:"isSidechain"`
	CustomTitle string          `json:"customTitle"`
	AITitle     string          `json:"aiTitle"`
	GitBranch   string          `json:"gitBranch"`
	Version     string          `json:"version"`
	Message     json.RawMessage `json:"message"`
	Subtype     string          `json:"subtype"`
	URL         string          `json:"url"`
	BridgeID    string          `json:"bridgeSessionId"`
}

type message struct {
	Model   string          `json:"model"`
	Content json.RawMessage `json:"content"`
}

const promptMax = 120

func promptText(content json.RawMessage) string {
	var s string
	if json.Unmarshal(content, &s) == nil {
		return s
	}
	var blocks []struct {
		Type string `json:"type"`
		Text string `json:"text"`
	}
	if json.Unmarshal(content, &blocks) == nil {
		for _, b := range blocks {
			if b.Type == "text" && b.Text != "" {
				return b.Text
			}
		}
	}
	return ""
}

func isWrapper(t string) bool {
	for _, p := range []string{"<command-", "<local-command-", "<system-reminder", "<user-prompt-submit-hook", "Caveat:"} {
		if strings.HasPrefix(t, p) {
			return true
		}
	}
	return false
}

func truncate(s string, n int) string {
	r := []rune(s)
	if len(r) > n {
		return string(r[:n])
	}
	return s
}

// ReadMeta scans the transcript at path. Invalid JSON lines are skipped.
func ReadMeta(path string) (Meta, error) {
	fh, err := os.Open(path)
	if err != nil {
		return Meta{}, err
	}
	defer fh.Close()
	var m Meta
	seenCwd, seenModel := map[string]bool{}, map[string]bool{}
	gotPrompt := false
	r := bufio.NewReaderSize(fh, 1<<20)
	for {
		raw, rerr := r.ReadBytes('\n')
		if len(raw) > 0 {
			var l line
			if json.Unmarshal(raw, &l) == nil {
				apply(&m, &l, seenCwd, seenModel, &gotPrompt)
			}
		}
		if rerr != nil {
			if errors.Is(rerr, io.EOF) {
				break
			}
			return Meta{}, rerr
		}
	}
	return m, nil
}

func apply(m *Meta, l *line, seenCwd, seenModel map[string]bool, gotPrompt *bool) {
	if l.SessionID != "" {
		m.Recognized = true
		if m.SessionID == "" {
			m.SessionID = l.SessionID
		}
	}
	if l.Cwd != "" && !seenCwd[l.Cwd] {
		seenCwd[l.Cwd] = true
		m.Cwds = append(m.Cwds, l.Cwd)
	}
	if t, err := time.Parse(time.RFC3339Nano, l.Timestamp); err == nil {
		if m.Created.IsZero() || t.Before(m.Created) {
			m.Created = t
		}
		if t.After(m.Modified) {
			m.Modified = t
		}
	}
	if l.GitBranch != "" {
		m.GitBranch = l.GitBranch
	}
	if l.Version != "" {
		m.Version = l.Version
	}
	switch l.Type {
	case "bridge-session":
		if l.BridgeID != "" && l.BridgeID != m.RemoteSession {
			m.RemoteSession = l.BridgeID
			m.RemoteURL = remoteURL(l.BridgeID)
		}
	case "system":
		if l.Subtype == "bridge_status" && strings.HasPrefix(l.URL, "https://claude.ai/") {
			m.RemoteURL = l.URL
		}
	case "custom-title":
		m.CustomTitle = l.CustomTitle
	case "ai-title":
		m.AITitle = l.AITitle
	case "user", "assistant":
		if l.IsMeta || l.IsSidechain {
			return
		}
		m.Messages++
		var msg message
		_ = json.Unmarshal(l.Message, &msg)
		if l.Type == "assistant" && msg.Model != "" && msg.Model != "<synthetic>" {
			if !seenModel[msg.Model] {
				seenModel[msg.Model] = true
				m.Models = append(m.Models, msg.Model)
			}
			m.LastModel = msg.Model
		}
		if l.Type == "user" && !*gotPrompt {
			txt := strings.TrimSpace(promptText(msg.Content))
			if txt != "" && !isWrapper(txt) {
				*gotPrompt = true
				m.FirstPrompt = truncate(txt, promptMax)
			}
		}
	}
}

// remoteURL maps a Remote Control session id (cse_X) to its claude.ai page
// (https://claude.ai/code/session_X), as Claude Code prints it.
func remoteURL(bridgeID string) string {
	rest, ok := strings.CutPrefix(bridgeID, "cse_")
	if !ok || rest == "" || strings.Trim(rest, "abcdefghijklmnopqrstuvwxyzABCDEFGHIJKLMNOPQRSTUVWXYZ0123456789") != "" {
		return ""
	}
	return "https://claude.ai/code/session_" + rest
}
