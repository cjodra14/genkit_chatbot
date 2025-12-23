package main

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"sync"

	"github.com/firebase/genkit/go/ai"
	"github.com/firebase/genkit/go/genkit"
	"github.com/firebase/genkit/go/plugins/compat_oai/anthropic"
	"github.com/firebase/genkit/go/plugins/compat_oai/openai"
	"github.com/firebase/genkit/go/plugins/googlegenai"
	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"github.com/sirupsen/logrus"
)

var log = logrus.New()

// Session represents a chat conversation history.
type Session struct {
	ID       string        `json:"id"`
	Title    string        `json:"title"`
	Messages []*ai.Message `json:"messages"`
}

type SessionSummary struct {
	ID    string `json:"id"`
	Title string `json:"title"`
}

// SessionStore is an in-memory store for chat sessions.
type SessionStore struct {
	mu       sync.RWMutex
	sessions map[string]*Session
}

func NewSessionStore() *SessionStore {
	return &SessionStore{
		sessions: make(map[string]*Session),
	}
}

func (s *SessionStore) Get(id string) (*Session, bool) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	sess, ok := s.sessions[id]
	return sess, ok
}

func (s *SessionStore) Create() *Session {
	s.mu.Lock()
	defer s.mu.Unlock()
	id := uuid.New().String()
	sess := &Session{
		ID:       id,
		Messages: []*ai.Message{},
	}
	s.sessions[id] = sess
	return sess
}

func (s *SessionStore) List() []SessionSummary {
	s.mu.RLock()
	defer s.mu.RUnlock()
	list := make([]SessionSummary, 0, len(s.sessions))
	for id, sess := range s.sessions {
		list = append(list, SessionSummary{
			ID:    id,
			Title: sess.Title,
		})
	}
	return list
}

func (s *SessionStore) Update(sess *Session) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.sessions[sess.ID] = sess
}

var (
	store          = NewSessionStore()
	g              *genkit.Genkit
	activeRequests sync.Map // map[string]context.CancelFunc
)

func main() {
	// Initialize Logrus
	log.SetFormatter(&logrus.TextFormatter{
		FullTimestamp: true,
		ForceColors:   true,
	})
	log.SetLevel(logrus.InfoLevel)

	ctx := context.Background()

	options := []genkit.GenkitOption{}

	// Google GenAI
	if apiKey := os.Getenv("GOOGLE_GENAI_API_KEY"); apiKey != "" {
		log.Info("Initializing Google GenAI plugin")
		options = append(options, genkit.WithPlugins(&googlegenai.GoogleAI{APIKey: apiKey}))
	}

	// OpenAI
	if apiKey := os.Getenv("OPENAI_API_KEY"); apiKey != "" {
		log.Info("Initializing OpenAI plugin")
		options = append(options, genkit.WithPlugins(&openai.OpenAI{APIKey: apiKey}))
	}

	// Anthropic
	if apiKey := os.Getenv("ANTHROPIC_API_KEY"); apiKey != "" {
		log.Info("Initializing Anthropic plugin")
		options = append(options, genkit.WithPlugins(&anthropic.Anthropic{}))
	}

	g = genkit.Init(ctx, options...)

	// Setup Gin
	r := gin.New()
	r.Use(gin.LoggerWithWriter(log.Writer()), gin.Recovery())

	// API Endpoints
	api := r.Group("/api")
	{
		api.GET("/conversations", handleConversationsGET)
		api.POST("/conversations", handleConversationsPOST)
		api.GET("/conversations/:id", handleConversationGET)
		api.POST("/conversations/:id", handleConversationPOST)
		api.POST("/stop/:id", handleStop)
	}

	// Serve static files
	r.Static("/static", "./static")
	r.NoRoute(func(c *gin.Context) {
		if c.Request.URL.Path == "/" {
			c.File("./static/index.html")
			return
		}
		c.File("./static" + c.Request.URL.Path)
	})

	log.Info("Server starting on :8080...")
	if err := r.Run(":8080"); err != nil {
		log.Fatalf("failed to start server: %v", err)
	}
}

func handleConversationsGET(c *gin.Context) {
	list := store.List()
	c.JSON(http.StatusOK, list)
}

func handleConversationsPOST(c *gin.Context) {
	sess := store.Create()
	log.WithField("session_id", sess.ID).Info("Created new session")
	c.JSON(http.StatusOK, sess)
}

type ChatRequest struct {
	Text     string `json:"text"`
	Provider string `json:"provider"`
	Model    string `json:"model"`
	Index    *int   `json:"index,omitempty"`
}

func handleConversationGET(c *gin.Context) {
	id := c.Param("id")
	sess, ok := store.Get(id)
	if !ok {
		c.JSON(http.StatusNotFound, gin.H{"error": "Conversation not found"})
		return
	}
	c.JSON(http.StatusOK, sess)
}

func handleConversationPOST(c *gin.Context) {
	id := c.Param("id")
	sess, ok := store.Get(id)
	if !ok {
		c.JSON(http.StatusNotFound, gin.H{"error": "Conversation not found"})
		return
	}

	var req ChatRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Invalid request"})
		return
	}

	log.WithFields(logrus.Fields{
		"session_id": id,
		"model":      req.Model,
		"edit":       req.Index != nil,
	}).Info("Processing chat request")

	// Handle Edit
	if req.Index != nil {
		idx := *req.Index
		if idx < 0 || idx >= len(sess.Messages) {
			c.JSON(http.StatusBadRequest, gin.H{"error": "Invalid message index"})
			return
		}
		sess.Messages = sess.Messages[:idx]
		sess.Messages = append(sess.Messages, ai.NewUserTextMessage(req.Text))
	} else {
		sess.Messages = append(sess.Messages, ai.NewUserTextMessage(req.Text))
	}

	// Context for cancellation
	ctx, cancel := context.WithCancel(context.Background())
	activeRequests.Store(id, cancel)
	defer activeRequests.Delete(id)
	defer cancel()

	modelName := req.Model
	if modelName == "" {
		modelName = "googleai/gemini-2.5-flash"
	}

	// Generate title if it's the first message
	if sess.Title == "" && len(sess.Messages) == 1 {
		go func() {
			titleResp, err := genkit.Generate(context.Background(), g,
				ai.WithModelName(modelName),
				ai.WithMessages(ai.NewUserTextMessage(fmt.Sprintf("Summarize this message into a short title of max 5 words. Do not use quotes or periods: %s", req.Text))),
			)
			if err == nil {
				sess.Title = titleResp.Text()
				store.Update(sess)
				log.WithFields(logrus.Fields{
					"session_id": id,
					"title":      sess.Title,
				}).Info("Generated title for session")
			} else {
				log.WithError(err).Error("Failed to generate title")
				sess.Title = req.Text // Fallback
				if len(sess.Title) > 30 {
					sess.Title = sess.Title[:27] + "..."
				}
				store.Update(sess)
			}
		}()
	}

	c.Stream(func(w io.Writer) bool {
		resp, err := genkit.Generate(ctx, g,
			ai.WithModelName(modelName),
			ai.WithMessages(sess.Messages...),
			ai.WithStreaming(func(ctx context.Context, chunk *ai.ModelResponseChunk) error {
				data, _ := json.Marshal(chunk)
				fmt.Fprintf(w, "data: %s\n\n", data)
				if f, ok := w.(http.Flusher); ok {
					f.Flush()
				}
				return nil
			}),
		)

		if err != nil {
			if ctx.Err() == context.Canceled {
				log.WithField("session_id", id).Info("Generation canceled by user")
				fmt.Fprintf(w, "event: error\ndata: {\"error\": \"generation canceled\"}\n\n")
			} else {
				log.WithError(err).Error("Genkit call failed")
				fmt.Fprintf(w, "event: error\ndata: {\"error\": \"failed to generate response\"}\n\n")
			}
			return false
		}

		// Save final message
		modelMsg := resp.Message
		sess.Messages = append(sess.Messages, modelMsg)
		store.Update(sess)

		fmt.Fprintf(w, "event: done\ndata: {}\n\n")
		return false
	})
}

func handleStop(c *gin.Context) {
	id := c.Param("id")
	if cancel, ok := activeRequests.Load(id); ok {
		cancel.(context.CancelFunc)()
		activeRequests.Delete(id)
		log.WithField("session_id", id).Info("Stop signal received and processed")
		c.String(http.StatusOK, "Stopped")
	} else {
		c.JSON(http.StatusNotFound, gin.H{"error": "No active generation for this session"})
	}
}
