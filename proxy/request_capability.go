package proxy

type RequestCapability string

const (
	RequestCapabilityChatCompletions RequestCapability = "chat_completions"
	RequestCapabilityResponses       RequestCapability = "responses"
)
