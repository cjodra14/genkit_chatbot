package store

import (
	"genkit-chatbot/internal/models"
	"sync"

	"github.com/firebase/genkit/go/ai"
	"github.com/google/uuid"
)

// SessionStore is an in-memory store for chat sessions.
type SessionStore struct {
	mu       sync.RWMutex
	sessions map[string]*models.Session
}

func NewSessionStore() *SessionStore {
	return &SessionStore{
		sessions: make(map[string]*models.Session),
	}
}

func (s *SessionStore) Get(id string) (*models.Session, bool) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	sess, ok := s.sessions[id]
	return sess, ok
}

func (s *SessionStore) Create() *models.Session {
	s.mu.Lock()
	defer s.mu.Unlock()
	id := uuid.New().String()
	sess := &models.Session{
		ID:       id,
		Messages: []*ai.Message{},
	}
	s.sessions[id] = sess
	return sess
}

func (s *SessionStore) List() []models.SessionSummary {
	s.mu.RLock()
	defer s.mu.RUnlock()
	list := make([]models.SessionSummary, 0, len(s.sessions))
	for id, sess := range s.sessions {
		list = append(list, models.SessionSummary{
			ID:    id,
			Title: sess.Title,
		})
	}
	return list
}

func (s *SessionStore) Update(sess *models.Session) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.sessions[sess.ID] = sess
}
