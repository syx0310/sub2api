package service

import (
	"bytes"
	"encoding/json"
	"fmt"
	"strings"

	"github.com/Wei-Shaw/sub2api/internal/pkg/apicompat"
	"github.com/tidwall/gjson"
)

// Check client errors before capability failover, without converting history or
// changing explicit tool choice. Model-name restrictions only apply to OpenAI.
func validateResponsesChatCapabilityRequest(req *apicompat.ResponsesRequest, tools []apicompat.ResponsesTool, account *Account, model string) error {
	if isOfficialOpenAICodexAccount(account) && isOpenAIGPT6Model(model) && req.Reasoning != nil {
		effort := strings.ToLower(strings.TrimSpace(req.Reasoning.Effort))
		switch effort {
		case "", "none", "minimal", "low", "medium", "high", "xhigh", "max", "ultra":
			// none/minimal/ultra retain the fork's existing downstream normalization.
		default:
			return fmt.Errorf("%s does not support reasoning effort %q", model, effort)
		}
	}
	choice := bytes.TrimSpace(req.ToolChoice)
	if len(choice) == 0 || bytes.Equal(choice, []byte("null")) {
		return nil
	}
	var mode string
	if json.Unmarshal(choice, &mode) == nil {
		switch mode {
		case "auto", "none":
			return nil
		case "required":
			if len(tools) > 0 {
				return nil
			}
		}
		return fmt.Errorf("invalid tool_choice for declared tools")
	}
	var selected struct {
		Type      string          `json:"type"`
		Name      string          `json:"name"`
		Namespace string          `json:"namespace"`
		Mode      string          `json:"mode"`
		Tools     json.RawMessage `json:"tools"`
		Function  struct {
			Name string `json:"name"`
		} `json:"function"`
	}
	if err := json.Unmarshal(choice, &selected); err != nil || selected.Type == "" {
		return fmt.Errorf("invalid tool_choice")
	}
	if selected.Type == "allowed_tools" {
		var choices []json.RawMessage
		if json.Unmarshal(selected.Tools, &choices) != nil || len(choices) == 0 ||
			(selected.Mode != "auto" && selected.Mode != "required") {
			return fmt.Errorf("invalid allowed_tools selection")
		}
		for _, choice := range choices {
			var typ struct {
				Type string `json:"type"`
			}
			if json.Unmarshal(choice, &typ) != nil || typ.Type == "" || typ.Type == "allowed_tools" {
				return fmt.Errorf("invalid allowed_tools selection")
			}
			if err := validateResponsesChatCapabilityRequest(&apicompat.ResponsesRequest{ToolChoice: choice}, tools, account, model); err != nil {
				return err
			}
		}
		return nil
	}
	if selected.Name == "" {
		selected.Name = selected.Function.Name
	}
	var declared func([]apicompat.ResponsesTool, string) bool
	declared = func(candidates []apicompat.ResponsesTool, namespace string) bool {
		for _, tool := range candidates {
			if tool.Type == "namespace" {
				if declared(tool.Tools, tool.Name) || declared(tool.Children, tool.Name) {
					return true
				}
				continue
			}
			if tool.Type == selected.Type && tool.Name == selected.Name && namespace == selected.Namespace {
				return true
			}
		}
		return false
	}
	if !declared(tools, "") {
		return fmt.Errorf("explicit tool_choice is not declared in tools or additional_tools")
	}
	return nil
}

func hasNativeCodexChatIncompatibleInput(body []byte) bool {
	input := gjson.GetBytes(body, "input")
	if !input.IsArray() {
		return false
	}
	found := false
	input.ForEach(func(_, item gjson.Result) bool {
		if isCodexExternalContextItem(item) {
			found = true
		} else if item.Get("type").String() == "agent_message" {
			_, err := apicompat.AgentMessageText(json.RawMessage(item.Get("content").Raw))
			found = err != nil
		}
		return !found
	})
	return found
}
