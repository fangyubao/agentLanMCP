package store

import (
	"encoding/json"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/lan-agent-mesh/lan-agent-mesh/daemon/internal/model"
)

type state struct {
	Agents         map[string]model.Agent              `json:"agents"`
	Messages       []model.Message                     `json:"messages"`
	Transfers      map[string]model.Transfer           `json:"transfers"`
	Contexts       map[string]model.ContextRecord      `json:"contexts"`
	Threads        map[string]model.ConversationThread `json:"threads"`
	ThreadMessages map[string][]model.ThreadMessage    `json:"thread_messages"`
	ThreadCursors  map[string]model.ThreadCursor       `json:"thread_cursors"`
}

type Store struct {
	mu   sync.RWMutex
	path string
	data state
}

func Open(path string) (*Store, error) {
	if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
		return nil, err
	}
	s := &Store{path: path, data: state{Agents: map[string]model.Agent{}, Messages: []model.Message{}, Transfers: map[string]model.Transfer{}, Contexts: map[string]model.ContextRecord{}, Threads: map[string]model.ConversationThread{}, ThreadMessages: map[string][]model.ThreadMessage{}, ThreadCursors: map[string]model.ThreadCursor{}}}
	b, err := os.ReadFile(path)
	if err == nil {
		if err := json.Unmarshal(b, &s.data); err != nil {
			return nil, err
		}
		if s.data.Agents == nil {
			s.data.Agents = map[string]model.Agent{}
		}
		if s.data.Transfers == nil {
			s.data.Transfers = map[string]model.Transfer{}
		}
		if s.data.Messages == nil {
			s.data.Messages = []model.Message{}
		}
		if s.data.Contexts == nil {
			s.data.Contexts = map[string]model.ContextRecord{}
		}
		if s.data.Threads == nil {
			s.data.Threads = map[string]model.ConversationThread{}
		}
		if s.data.ThreadMessages == nil {
			s.data.ThreadMessages = map[string][]model.ThreadMessage{}
		}
		if s.data.ThreadCursors == nil {
			s.data.ThreadCursors = map[string]model.ThreadCursor{}
		}
	} else if !os.IsNotExist(err) {
		return nil, err
	}
	return s, nil
}

func (s *Store) saveLocked() error {
	b, err := json.MarshalIndent(s.data, "", "  ")
	if err != nil {
		return err
	}
	tmp := s.path + ".tmp"
	if err := os.WriteFile(tmp, append(b, '\n'), 0600); err != nil {
		return err
	}
	if err := os.Rename(tmp, s.path); err != nil {
		_ = os.Remove(tmp)
		return err
	}
	return nil
}

func (s *Store) UpsertAgent(a model.Agent) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.data.Agents[a.ID] = a
	return s.saveLocked()
}

func (s *Store) Agents() []model.Agent {
	s.mu.RLock()
	defer s.mu.RUnlock()
	out := make([]model.Agent, 0, len(s.data.Agents))
	for _, a := range s.data.Agents {
		out = append(out, a)
	}
	return out
}

func (s *Store) AddMessage(m model.Message) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, existing := range s.data.Messages {
		if existing.ID == m.ID {
			return nil
		}
	}
	s.data.Messages = append(s.data.Messages, m)
	if len(s.data.Messages) > 10000 {
		s.data.Messages = append([]model.Message(nil), s.data.Messages[len(s.data.Messages)-10000:]...)
	}
	return s.saveLocked()
}

func (s *Store) Inbox(agentID string, limit int) []model.Message {
	s.mu.RLock()
	defer s.mu.RUnlock()
	if limit <= 0 || limit > 500 {
		limit = 100
	}
	out := make([]model.Message, 0)
	for i := len(s.data.Messages) - 1; i >= 0 && len(out) < limit; i-- {
		m := s.data.Messages[i]
		if m.ToAgentID != "" && m.ToAgentID != agentID {
			continue
		}
		acked := false
		for _, id := range m.AckedBy {
			if id == agentID {
				acked = true
				break
			}
		}
		if !acked {
			out = append(out, m)
		}
	}
	for i, j := 0, len(out)-1; i < j; i, j = i+1, j-1 {
		out[i], out[j] = out[j], out[i]
	}
	return out
}

func (s *Store) AckMessage(messageID, agentID string) (bool, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	for i := range s.data.Messages {
		if s.data.Messages[i].ID != messageID {
			continue
		}
		if s.data.Messages[i].ToAgentID != "" && s.data.Messages[i].ToAgentID != agentID {
			return false, nil
		}
		for _, id := range s.data.Messages[i].AckedBy {
			if id == agentID {
				return true, nil
			}
		}
		s.data.Messages[i].AckedBy = append(s.data.Messages[i].AckedBy, agentID)
		s.data.Messages[i].ReadAt = time.Now().UTC()
		return true, s.saveLocked()
	}
	return false, nil
}

func (s *Store) PutContext(record model.ContextRecord) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if existing, ok := s.data.Contexts[record.ID]; ok {
		record.CreatedAt = existing.CreatedAt
	}
	s.data.Contexts[record.ID] = record
	return s.saveLocked()
}

func (s *Store) SearchContext(projectID, query string, limit int) []model.ContextRecord {
	s.mu.RLock()
	defer s.mu.RUnlock()
	if limit <= 0 || limit > 500 {
		limit = 100
	}
	q := strings.ToLower(strings.TrimSpace(query))
	out := make([]model.ContextRecord, 0)
	for _, record := range s.data.Contexts {
		if projectID != "" && record.ProjectID != projectID {
			continue
		}
		if q != "" {
			matched := strings.Contains(strings.ToLower(record.Title), q) || strings.Contains(strings.ToLower(record.Content), q)
			if !matched {
				for _, tag := range record.Tags {
					if strings.Contains(strings.ToLower(tag), q) {
						matched = true
						break
					}
				}
			}
			if !matched {
				continue
			}
		}
		out = append(out, record)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].UpdatedAt.After(out[j].UpdatedAt) })
	if len(out) > limit {
		out = out[:limit]
	}
	return out
}

func (s *Store) PutTransfer(t model.Transfer) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.data.Transfers[t.ID] = t
	return s.saveLocked()
}

func (s *Store) GetTransfer(id string) (model.Transfer, bool) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	t, ok := s.data.Transfers[id]
	return t, ok
}

func (s *Store) Transfers(direction, stateFilter string, limit int) []model.Transfer {
	s.mu.RLock()
	defer s.mu.RUnlock()
	if limit <= 0 || limit > 500 {
		limit = 100
	}
	out := make([]model.Transfer, 0)
	for _, t := range s.data.Transfers {
		if direction != "" && t.Direction != direction {
			continue
		}
		if stateFilter != "" && t.State != stateFilter {
			continue
		}
		out = append(out, t)
	}
	if len(out) > limit {
		out = out[:limit]
	}
	return out
}
