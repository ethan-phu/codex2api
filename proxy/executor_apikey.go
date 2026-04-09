package proxy

import (
	"bytes"
	"context"
	"fmt"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/codex2api/auth"
)

var APIKeyExecuteFunc = executeAPIKeyRequest

func executeAPIKeyRequest(ctx context.Context, account *auth.Account, requestBody []byte, capability RequestCapability, proxyOverride string, headers http.Header) (*http.Response, error) {
	if ctx == nil {
		ctx = context.Background()
	}

	account.Mu().RLock()
	accessToken := account.AccessToken
	baseURL := strings.TrimSpace(account.BaseURL)
	account.Mu().RUnlock()
	_ = proxyOverride
	if accessToken == "" {
		return nil, ErrNoAvailableAccount()
	}
	endpoint, err := buildAPIKeyEndpoint(baseURL, capability)
	if err != nil {
		return nil, ErrInternalError("无效的 base_url", err)
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodPost, endpoint, bytes.NewReader(requestBody))
	if err != nil {
		return nil, ErrInternalError("创建请求失败", err)
	}
	req.Header.Set("Authorization", "Bearer "+accessToken)
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Accept", "application/json")
	for key, values := range headers {
		for _, value := range values {
			req.Header.Add(key, value)
		}
	}

	client := &http.Client{Timeout: 120 * time.Second}
	resp, err := client.Do(req)
	if err != nil {
		return nil, ErrUpstream(0, "请求上游失败", err)
	}
	return resp, nil
}

func buildAPIKeyEndpoint(baseURL string, capability RequestCapability) (string, error) {
	baseURL = strings.TrimRight(strings.TrimSpace(baseURL), "/")
	if baseURL == "" {
		return "", fmt.Errorf("empty base_url")
	}
	parsed, err := url.Parse(baseURL)
	if err != nil {
		return "", err
	}
	path := strings.TrimRight(parsed.Path, "/")
	switch capability {
	case RequestCapabilityChatCompletions:
		parsed.Path = path + "/chat/completions"
	case RequestCapabilityResponses:
		parsed.Path = path + "/responses"
	default:
		parsed.Path = path + "/responses"
	}
	return parsed.String(), nil
}
