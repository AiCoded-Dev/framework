package mcp

import (
	"context"
	"encoding/json"
	"strconv"
	"strings"

	"aicoded.dev/framework/web"

	"aicoded.dev/framework/cmd/aicoded/internal/devui/deps"
	"aicoded.dev/framework/cmd/aicoded/internal/platform"
)

var _ RouteDataProvider = &DP{}

// DP provides the setup of the aicoded.cloud MCP in each assistant.
type DP struct{}

// NewDP returns the page's data provider.
func NewDP(*deps.Deps) *DP { return &DP{} }

// Data writes the setup of each assistant for the MCP of the platform this aicoded uses.
func (p *DP) Data(_ context.Context, _ *web.Request, _ web.ResponseWriter, data *RouteData) error {
	address, err := platform.Address()
	if err != nil {
		return err
	}
	url := address + "/mcp"
	data.Claude = "claude mcp add --transport http aicoded " + url
	data.Codex = "[mcp_servers.aicoded]\nurl = " + strconv.Quote(url)
	data.Cursor, err = cursorConfig(url)
	data.Guide = "https://aicoded.dev/docs/guides/assistant-setup"
	return err
}

// cursorConfig returns the .cursor/mcp.json that connects Cursor to the MCP at url.
func cursorConfig(url string) (string, error) {
	var b strings.Builder
	enc := json.NewEncoder(&b)
	enc.SetEscapeHTML(false)
	enc.SetIndent("", "  ")
	err := enc.Encode(map[string]map[string]map[string]string{"mcpServers": {"aicoded": {"url": url}}})
	return strings.TrimSuffix(b.String(), "\n"), err
}
