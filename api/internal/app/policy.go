package app

import (
	"time"

	"goodwind/api/internal/provider"
)

// providerPolicy is the ADR-0002 / ARCHITECTURE.md failure policy for upstream calls.
func providerPolicy(timeout time.Duration) provider.Policy {
	return provider.DefaultPolicy(timeout)
}

// version is embedded at build time with -ldflags "-X goodwind/api/internal/app.buildVersion=...".
var buildVersion = "dev"

func version() string { return buildVersion }
