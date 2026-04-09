package auth

import (
	"strings"
	"time"

	"github.com/codex2api/database"
)

type AccountCapabilities struct {
	ChatCompletions bool
	Responses       bool
}

type AccountCapabilityProbe struct {
	ProbedAt         time.Time
	ChatCompletions  bool
	Responses        bool
	ChatMessage      string
	ResponsesMessage string
}

func parseAccountCapabilities(raw map[string]any) AccountCapabilities {
	return AccountCapabilities{
		ChatCompletions: database.MapBool(raw, "chat_completions"),
		Responses:       database.MapBool(raw, "responses"),
	}
}

func parseAccountCapabilityProbe(raw map[string]any) AccountCapabilityProbe {
	probe := AccountCapabilityProbe{
		ChatCompletions:  database.MapBool(raw, "chat_completions"),
		Responses:        database.MapBool(raw, "responses"),
		ChatMessage:      strings.TrimSpace(database.MapString(raw, "chat_message")),
		ResponsesMessage: strings.TrimSpace(database.MapString(raw, "responses_message")),
	}
	if probedAt := strings.TrimSpace(database.MapString(raw, "probed_at")); probedAt != "" {
		if parsed, err := time.Parse(time.RFC3339, probedAt); err == nil {
			probe.ProbedAt = parsed
		}
	}
	return probe
}

func parseStringMapping(raw map[string]any) map[string]string {
	if len(raw) == 0 {
		return nil
	}
	mapped := make(map[string]string, len(raw))
	for key, value := range raw {
		cleanKey := strings.TrimSpace(key)
		if cleanKey == "" {
			continue
		}
		if s, ok := value.(string); ok {
			cleanValue := strings.TrimSpace(s)
			if cleanValue != "" {
				mapped[cleanKey] = cleanValue
			}
		}
	}
	if len(mapped) == 0 {
		return nil
	}
	return mapped
}
