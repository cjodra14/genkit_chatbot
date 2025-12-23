package store

import (
	"testing"
)

func TestSessionStore(t *testing.T) {
	s := NewSessionStore()

	// Test Create
	sess := s.Create()
	if sess.ID == "" {
		t.Error("expected session ID to be set")
	}

	// Test Get
	got, ok := s.Get(sess.ID)
	if !ok {
		t.Errorf("expected to find session %s", sess.ID)
	}
	if got.ID != sess.ID {
		t.Errorf("expected ID %s, got %s", sess.ID, got.ID)
	}

	// Test Update
	sess.Title = "Test Title"
	s.Update(sess)
	got, _ = s.Get(sess.ID)
	if got.Title != "Test Title" {
		t.Error("expected title to be updated")
	}

	// Test List
	list := s.List()
	if len(list) != 1 {
		t.Errorf("expected list length 1, got %d", len(list))
	}
	if list[0].ID != sess.ID {
		t.Errorf("expected list ID %s, got %s", sess.ID, list[0].ID)
	}
}
