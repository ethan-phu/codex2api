package auth

type RequestCapability string

const (
	RequestCapabilityChatCompletions RequestCapability = "chat_completions"
	RequestCapabilityResponses       RequestCapability = "responses"
)

type AccountSelectionFilter struct {
	RequestCapability RequestCapability
	Model             string
	LockedAccountType string
}

func supportsCapability(acc *Account, capability RequestCapability) bool {
	if acc == nil {
		return false
	}
	if acc.Type != "api_key" {
		return true
	}
	switch capability {
	case RequestCapabilityChatCompletions:
		return acc.Capabilities.ChatCompletions
	case RequestCapabilityResponses:
		return acc.Capabilities.Responses
	default:
		return true
	}
}

func apiKeyAccountSupportsModel(acc *Account, model string) bool {
	if acc == nil || acc.Type != "api_key" {
		return true
	}
	if model == "" {
		return true
	}
	if acc.ModelMapping != nil {
		if _, ok := acc.ModelMapping[model]; ok {
			return true
		}
	}
	return acc.AllowUnmappedModelPassthrough
}

func accountMatchesFilter(acc *Account, filter AccountSelectionFilter) bool {
	if acc == nil {
		return false
	}
	if filter.LockedAccountType != "" && acc.Type != filter.LockedAccountType {
		return false
	}
	if !supportsCapability(acc, filter.RequestCapability) {
		return false
	}
	if !apiKeyAccountSupportsModel(acc, filter.Model) {
		return false
	}
	return true
}
