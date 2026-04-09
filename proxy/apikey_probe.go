package proxy

import (
	"context"

	"github.com/codex2api/auth"
)

var APIKeyProbeFunc = ProbeAPIKeyCapabilities

func ProbeAPIKeyCapabilities(ctx context.Context, account *auth.Account) (auth.AccountCapabilityProbe, error) {
	return auth.AccountCapabilityProbe{}, nil
}
