package models

import (
	"github.com/firebase/genkit/go/ai"
)

// Session represents a chat conversation history.
type Session struct {
	ID       string        `json:"id"`
	Title    string        `json:"title"`
	Messages []*ai.Message `json:"messages"`
}

// SessionSummary represents a brief overview of a session.
type SessionSummary struct {
	ID    string `json:"id"`
	Title string `json:"title"`
}

// ChatRequest represents the incoming request to generate a message.
type ChatRequest struct {
	Text     string `json:"text" binding:"required"`
	Provider string `json:"provider"`
	Model    string `json:"model"`
	Index    *int   `json:"index,omitempty"`
}
