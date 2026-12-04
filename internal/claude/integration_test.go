package claude

import (
	"context"
	"os"
	"strings"
	"testing"
	"time"
)

// TestAnthropicIntegration calls the real Claude API. It is skipped when
// ANTHROPIC_API_KEY is not set, and in short mode. It uses CLAUDE_MODEL when
// set. One run costs a few hundred tokens.
//
//	ANTHROPIC_API_KEY=... go test -race -count=1 -run Integration -v ./internal/claude/
func TestAnthropicIntegration(t *testing.T) {
	apiKey := os.Getenv("ANTHROPIC_API_KEY")
	if apiKey == "" {
		t.Skip("ANTHROPIC_API_KEY is not set")
	}
	if testing.Short() {
		t.Skip("calls the real API")
	}
	model := os.Getenv("CLAUDE_MODEL")
	if model == "" {
		model = "claude-sonnet-5-5"
	}

	ctx, cancel := context.WithTimeout(t.Context(), 60*time.Second)
	defer cancel()
	client := NewAnthropic(apiKey, model, 400)
	req := Request{
		System: "You are a test. Follow the instruction exactly.",
		Messages: []Message{
			{Role: RoleUser, Text: "My name is Lina. Remember it."},
			{Role: RoleAssistant, Text: "Got it, Lina."},
			{Role: RoleUser, Text: "What is my name? Answer with the name only."},
		},
	}

	var text strings.Builder
	var stop *Event
	for ev, err := range client.Stream(ctx, req) {
		if err != nil {
			t.Fatalf("stream error (kind %v): %v", KindOf(err), err)
		}
		switch ev.Type {
		case EventText:
			text.WriteString(ev.Text)
		case EventStop:
			stop = &ev
		}
	}

	t.Logf("answer %q, stop %+v", text.String(), stop)
	if stop == nil {
		t.Fatal("the stream ended without a stop event")
	}
	if stop.StopReason != StopEndTurn {
		t.Errorf("stop reason = %q, want %q", stop.StopReason, StopEndTurn)
	}
	if stop.Usage.InputTokens == 0 || stop.Usage.OutputTokens == 0 {
		t.Errorf("usage = %+v, want both counts above 0", stop.Usage)
	}
	if !strings.Contains(text.String(), "Lina") {
		t.Errorf("answer %q does not contain the name from the history", text.String())
	}
}
