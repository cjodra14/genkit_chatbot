package chat

import (
	"context"
	"fmt"
	"os"

	"github.com/firebase/genkit/go/ai"
	"github.com/firebase/genkit/go/genkit"
	"github.com/firebase/genkit/go/plugins/compat_oai/anthropic"
	"github.com/firebase/genkit/go/plugins/compat_oai/openai"
	"github.com/firebase/genkit/go/plugins/googlegenai"
	"github.com/sirupsen/logrus"
)

type ChatService interface {
	Generate(ctx context.Context, modelName string, messages []*ai.Message, cb ai.ModelStreamCallback) (*ai.ModelResponse, error)
	SummarizeTitle(ctx context.Context, text string, modelName string) (string, error)
}

type Service struct {
	Genkit *genkit.Genkit
	log    *logrus.Logger
}

func NewService(log *logrus.Logger) *Service {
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

	g := genkit.Init(ctx, options...)

	return &Service{
		Genkit: g,
		log:    log,
	}
}

func (s *Service) Generate(ctx context.Context, modelName string, messages []*ai.Message, cb ai.ModelStreamCallback) (*ai.ModelResponse, error) {
	if modelName == "" {
		modelName = "googleai/gemini-2.5-flash"
	}

	return genkit.Generate(ctx, s.Genkit,
		ai.WithModelName(modelName),
		ai.WithMessages(messages...),
		ai.WithStreaming(cb),
	)
}

func (s *Service) SummarizeTitle(ctx context.Context, text string, modelName string) (string, error) {
	if modelName == "" {
		modelName = "googleai/gemini-2.5-flash"
	}

	resp, err := genkit.Generate(ctx, s.Genkit,
		ai.WithModelName(modelName),
		ai.WithMessages(ai.NewUserTextMessage(fmt.Sprintf("Summarize this message into a short title of max 5 words. Do not use quotes or periods: %s", text))),
	)
	if err != nil {
		return "", err
	}
	return resp.Text(), nil
}
