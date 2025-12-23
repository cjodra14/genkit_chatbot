package api

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"sync"

	"genkit-chatbot/internal/chat"
	"genkit-chatbot/internal/models"
	"genkit-chatbot/internal/store"

	"github.com/firebase/genkit/go/ai"
	"github.com/gin-gonic/gin"
	"github.com/sirupsen/logrus"
)

type Handler struct {
	store          *store.SessionStore
	chatService    chat.ChatService
	log            *logrus.Logger
	activeRequests sync.Map // map[string]context.CancelFunc
}

func NewHandler(s *store.SessionStore, c chat.ChatService, l *logrus.Logger) *Handler {
	return &Handler{
		store:       s,
		chatService: c,
		log:         l,
	}
}

func (h *Handler) GetConversations(c *gin.Context) {
	list := h.store.List()
	c.JSON(http.StatusOK, list)
}

func (h *Handler) CreateConversation(c *gin.Context) {
	sess := h.store.Create()
	h.log.WithField("session_id", sess.ID).Info("Created new session")
	c.JSON(http.StatusOK, sess)
}

func (h *Handler) GetConversation(c *gin.Context) {
	id := c.Param("id")
	sess, ok := h.store.Get(id)
	if !ok {
		c.JSON(http.StatusNotFound, gin.H{"error": "Conversation not found"})
		return
	}
	c.JSON(http.StatusOK, sess)
}

func (h *Handler) Chat(c *gin.Context) {
	id := c.Param("id")
	sess, ok := h.store.Get(id)
	if !ok {
		c.JSON(http.StatusNotFound, gin.H{"error": "Conversation not found"})
		return
	}

	var req models.ChatRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Invalid request"})
		return
	}

	h.log.WithFields(logrus.Fields{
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
	h.activeRequests.Store(id, cancel)
	defer h.activeRequests.Delete(id)
	defer cancel()

	// Generate title if it's the first message
	if sess.Title == "" && len(sess.Messages) == 1 {
		go func() {
			title, err := h.chatService.SummarizeTitle(context.Background(), req.Text, req.Model)
			if err == nil {
				sess.Title = title
				h.store.Update(sess)
				h.log.WithFields(logrus.Fields{
					"session_id": id,
					"title":      sess.Title,
				}).Info("Generated title for session")
			} else {
				h.log.WithError(err).Error("Failed to generate title")
				sess.Title = req.Text // Fallback
				if len(sess.Title) > 30 {
					sess.Title = sess.Title[:27] + "..."
				}
				h.store.Update(sess)
			}
		}()
	}

	c.Stream(func(w io.Writer) bool {
		resp, err := h.chatService.Generate(ctx, req.Model, sess.Messages, func(ctx context.Context, chunk *ai.ModelResponseChunk) error {
			data, _ := json.Marshal(chunk)
			fmt.Fprintf(w, "data: %s\n\n", data)
			return nil
		})

		if err != nil {
			if ctx.Err() == context.Canceled {
				h.log.WithField("session_id", id).Info("Generation canceled by user")
				fmt.Fprintf(w, "event: error\ndata: {\"error\": \"generation canceled\"}\n\n")
			} else {
				h.log.WithError(err).Error("Genkit call failed")
				fmt.Fprintf(w, "event: error\ndata: {\"error\": \"failed to generate response\"}\n\n")
			}
			return false
		}

		// Save final message
		modelMsg := resp.Message
		sess.Messages = append(sess.Messages, modelMsg)
		h.store.Update(sess)

		fmt.Fprintf(w, "event: done\ndata: {}\n\n")
		return false
	})
}

func (h *Handler) StopAction(c *gin.Context) {
	id := c.Param("id")
	if cancel, ok := h.activeRequests.Load(id); ok {
		cancel.(context.CancelFunc)()
		h.activeRequests.Delete(id)
		h.log.WithField("session_id", id).Info("Stop signal received and processed")
		c.String(http.StatusOK, "Stopped")
	} else {
		c.JSON(http.StatusNotFound, gin.H{"error": "No active generation for this session"})
	}
}
