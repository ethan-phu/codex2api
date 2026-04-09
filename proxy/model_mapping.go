package proxy

import (
	"fmt"
	"strings"

	"github.com/codex2api/auth"
	"github.com/tidwall/gjson"
	"github.com/tidwall/sjson"
)

func extractModelFromBody(rawBody []byte) string {
	return strings.TrimSpace(gjson.GetBytes(rawBody, "model").String())
}

func ApplyAPIKeyModelMapping(account *auth.Account, rawBody []byte) ([]byte, string, error) {
	model := extractModelFromBody(rawBody)
	if model == "" {
		return rawBody, "", nil
	}
	if mapped, ok := account.ModelMapping[model]; ok {
		body, err := sjson.SetBytes(rawBody, "model", mapped)
		return body, mapped, err
	}
	if account.AllowUnmappedModelPassthrough {
		return rawBody, model, nil
	}
	return nil, "", fmt.Errorf("模型 %s 未配置映射", model)
}
