package main

import (
	"genkit-chatbot/internal/api"
	"genkit-chatbot/internal/chat"
	"genkit-chatbot/internal/store"

	"github.com/gin-gonic/gin"
	"github.com/sirupsen/logrus"
)

var log = logrus.New()

func main() {
	// Initialize Logrus
	log.SetFormatter(&logrus.TextFormatter{
		FullTimestamp: true,
		ForceColors:   true,
	})
	log.SetLevel(logrus.InfoLevel)

	// Initialize dependencies
	sessionStore := store.NewSessionStore()
	chatService := chat.NewService(log)
	handler := api.NewHandler(sessionStore, chatService, log)

	// Setup Gin
	r := gin.New()
	r.Use(gin.LoggerWithWriter(log.Writer()), gin.Recovery())

	// API Endpoints
	apiGroup := r.Group("/api")
	{
		apiGroup.GET("/conversations", handler.GetConversations)
		apiGroup.POST("/conversations", handler.CreateConversation)
		apiGroup.GET("/conversations/:id", handler.GetConversation)
		apiGroup.POST("/conversations/:id", handler.Chat)
		apiGroup.POST("/stop/:id", handler.StopAction)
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
