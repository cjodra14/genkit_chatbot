package chat

import (
	"context"
	"testing"

	"github.com/sirupsen/logrus"
)

func TestNewService(t *testing.T) {
	log := logrus.New()
	// Test initialization (won't actually call any APIs without keys)
	svc := NewService(log)
	if svc.Genkit == nil {
		t.Error("expected Genkit instance to be initialized")
	}
}

func TestSummarizeTitleError(t *testing.T) {
	log := logrus.New()
	svc := NewService(log)

	// This will fail because no models are registered/configured, which is fine for a unit test
	_, err := svc.SummarizeTitle(context.Background(), "test message", "invalid-model")
	if err == nil {
		t.Error("expected an error for invalid model/unconfigured service")
	}
}
