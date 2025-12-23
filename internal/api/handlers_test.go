package api

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"genkit-chatbot/internal/models"
	"genkit-chatbot/internal/store"

	"github.com/firebase/genkit/go/ai"
	"github.com/gin-gonic/gin"
	"github.com/sirupsen/logrus"
)

type MockChatService struct{}

func (m *MockChatService) Generate(ctx context.Context, modelName string, messages []*ai.Message, cb ai.ModelStreamCallback) (*ai.ModelResponse, error) {
	return &ai.ModelResponse{Message: ai.NewModelTextMessage("mock response")}, nil
}

func (m *MockChatService) SummarizeTitle(ctx context.Context, text string, modelName string) (string, error) {
	return "Mock Title", nil
}

type CloseNotifyRecorder struct {
	*httptest.ResponseRecorder
}

func (c *CloseNotifyRecorder) CloseNotify() <-chan bool {
	return make(chan bool)
}

func TestHandlers(t *testing.T) {
	gin.SetMode(gin.TestMode)
	log := logrus.New()
	s := store.NewSessionStore()
	c := &MockChatService{}
	h := NewHandler(s, c, log)

	r := gin.New()
	r.GET("/api/conversations", h.GetConversations)
	r.POST("/api/conversations", h.CreateConversation)
	r.GET("/api/conversations/:id", h.GetConversation)

	// Test Create
	w := httptest.NewRecorder()
	req, _ := http.NewRequest("POST", "/api/conversations", nil)
	r.ServeHTTP(w, req)

	if w.Code != http.StatusOK {
		t.Errorf("expected status 200, got %d", w.Code)
	}

	var sess models.Session
	json.Unmarshal(w.Body.Bytes(), &sess)
	if sess.ID == "" {
		t.Error("expected session ID in response")
	}

	// Test List
	w = httptest.NewRecorder()
	req, _ = http.NewRequest("GET", "/api/conversations", nil)
	r.ServeHTTP(w, req)

	var list []models.SessionSummary
	json.Unmarshal(w.Body.Bytes(), &list)
	if len(list) != 1 {
		t.Errorf("expected 1 conversation, got %d", len(list))
	}

	// Test Get
	w = httptest.NewRecorder()
	req, _ = http.NewRequest("GET", "/api/conversations/"+sess.ID, nil)
	r.ServeHTTP(w, req)

	if w.Code != http.StatusOK {
		t.Errorf("expected status 200, got %d", w.Code)
	}

	// Test Stop (NotFound as no active request)
	r.POST("/api/stop/:id", h.StopAction)
	w = httptest.NewRecorder()
	req, _ = http.NewRequest("POST", "/api/stop/"+sess.ID, nil)
	r.ServeHTTP(w, req)
	if w.Code != http.StatusNotFound {
		t.Errorf("expected status 404 for no active request, got %d", w.Code)
	}

	// Test NotFound for GetConversation
	w = httptest.NewRecorder()
	req, _ = http.NewRequest("GET", "/api/conversations/nonexistent", nil)
	r.ServeHTTP(w, req)
	if w.Code != http.StatusNotFound {
		t.Errorf("expected 404, got %d", w.Code)
	}

	// Test Chat validation (missing body)
	r.POST("/api/conversations/:id", h.Chat)
	w = httptest.NewRecorder()
	req, _ = http.NewRequest("POST", "/api/conversations/"+sess.ID, nil)
	r.ServeHTTP(w, req)
	if w.Code != http.StatusBadRequest {
		t.Errorf("expected 400 for missing body, got %d", w.Code)
	}

	// Test Stop Success
	_, cancel := context.WithCancel(context.Background())
	h.activeRequests.Store(sess.ID, cancel)
	w = httptest.NewRecorder()
	req, _ = http.NewRequest("POST", "/api/stop/"+sess.ID, nil)
	r.ServeHTTP(w, req)
	if w.Code != http.StatusOK {
		t.Errorf("expected 200, got %d", w.Code)
	}
	if _, ok := h.activeRequests.Load(sess.ID); ok {
		t.Error("expected active request to be deleted after stop")
	}

	// Test Chat with truncation (dummy setup)
	sInStore, _ := h.store.Get(sess.ID)
	sInStore.Messages = append(sInStore.Messages, ai.NewUserTextMessage("msg1"), ai.NewModelTextMessage("resp1"))
	idx := 1
	chatReq := models.ChatRequest{
		Text:     "new msg",
		Provider: "googleai",
		Model:    "googleai/gemini-2.5-flash",
		Index:    &idx,
	}
	body, _ := json.Marshal(chatReq)
	w = httptest.NewRecorder()
	cnw := &CloseNotifyRecorder{ResponseRecorder: w}
	req, _ = http.NewRequest("POST", "/api/conversations/"+sess.ID, bytes.NewBuffer(body))
	r.ServeHTTP(cnw, req)

	// Check truncation: [msg1, "new msg", "mock response"]
	if len(sInStore.Messages) != 3 {
		t.Errorf("expected 3 messages after truncation, got %d", len(sInStore.Messages))
	}
	if sInStore.Messages[1].Content[0].Text != "new msg" {
		t.Errorf("expected second message to be 'new msg', got %s", sInStore.Messages[1].Content[0].Text)
	}
}
