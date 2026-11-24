package service

import (
	"encoding/json"
	"strings"
	"unicode"

	"github.com/tidwall/gjson"
)

// Codex AdditionalContextToolOutput is external user context, not the result of
// a model tool call. Keep its native representation across WS and HTTP replay.
// Deliberately do not exempt arbitrary orphan function results or malformed IDs.
func isCodexExternalContextName(namespace, name string) bool {
	if namespace != "agent" {
		return false
	}
	switch name {
	case "browser_info", "goal_objective", "untrusted_context", "untrusted_content", "ide_context", "proposed_plan":
		return true
	}
	return false
}

func isCodexExternalContextItem(item gjson.Result) bool {
	if item.Get("type").String() != "function_call_output" {
		return false
	}
	callID := item.Get("call_id")
	if callID.Exists() && (callID.Type != gjson.String || strings.TrimSpace(callID.String()) != "") {
		return false
	}
	output := item.Get("output")
	namespace, name := item.Get("namespace").String(), item.Get("name").String()
	if isCodexExternalContextName(namespace, name) {
		return output.Type == gjson.String && validCodexExternalContextText(name, output.String())
	}
	return !callID.Exists() && isCodexEncryptedHookOutput(namespace, name, output)
}

func isCodexExternalContextMap(item map[string]any) bool {
	namespace, _ := item["namespace"].(string)
	name, _ := item["name"].(string)
	if item["type"] != "function_call_output" {
		return false
	}
	if value, exists := item["call_id"]; exists {
		callID, ok := value.(string)
		if !ok || strings.TrimSpace(callID) != "" {
			return false
		}
	}
	if isCodexExternalContextName(namespace, name) {
		output, ok := item["output"].(string)
		return ok && validCodexExternalContextText(name, output)
	}
	if _, exists := item["call_id"]; exists || !isCodexEncryptedHookName(namespace, name) {
		return false
	}
	output, err := json.Marshal(item["output"])
	return err == nil &&
		isCodexEncryptedHookOutput(namespace, name, gjson.ParseBytes(output))
}

func validCodexExternalContextText(name, output string) bool {
	switch name {
	case "untrusted_content":
		return true // Codex's unnamed-context fallback may be empty.
	case "proposed_plan":
		return output != "" // Byte-sized plan chunks may contain only whitespace.
	default:
		return strings.TrimSpace(output) != ""
	}
}

// Codex main #63474 emits encrypted SessionStart MCP results as standalone
// function_call_output items. They are opaque context, not orphan model calls.
// Do not broaden the exception to ordinary unpaired tool results.
const codexEncryptedHookOutputMaxBytes = 40_000

func isCodexEncryptedHookName(namespace, name string) bool {
	if !strings.HasPrefix(namespace, "mcp__") || len(namespace) <= len("mcp__") ||
		len(namespace) > 256 || len(name) == 0 || len(name) > 256 {
		return false
	}
	return strings.IndexFunc(namespace+name, unicode.IsControl) < 0 &&
		strings.TrimSpace(namespace) == namespace && strings.TrimSpace(name) == name
}

func isCodexEncryptedHookOutput(namespace, name string, output gjson.Result) bool {
	if !isCodexEncryptedHookName(namespace, name) || !output.IsArray() ||
		len(output.Raw) > codexEncryptedHookOutputMaxBytes+4096 {
		return false
	}
	count, size, valid := 0, 0, true
	output.ForEach(func(_, part gjson.Result) bool {
		ciphertext := part.Get("encrypted_content")
		size += len(part.Raw)
		valid = part.IsObject() && part.Get("type").String() == "encrypted_content" &&
			ciphertext.Type == gjson.String && strings.TrimSpace(ciphertext.String()) != "" && size <= codexEncryptedHookOutputMaxBytes
		count++
		return valid
	})
	return valid && count > 0
}

// An encrypted hook may be the only retained copy of SessionStart context.
// An ambiguous invalid_encrypted_content must not be attributed to unrelated
// reasoning, nor trigger an automatic replay with missing history.
func hasOpenAIProtectedEncryptedContextInput(body []byte) bool {
	if hasOpenAIEncryptedCompactionInput(body) {
		return true
	}
	input := gjson.GetBytes(body, "input")
	protected := func(item gjson.Result) bool {
		return item.Get("type").String() == "function_call_output" &&
			isCodexEncryptedHookOutput(item.Get("namespace").String(), item.Get("name").String(), item.Get("output"))
	}
	if input.IsObject() {
		return protected(input)
	}
	found := false
	if input.IsArray() {
		input.ForEach(func(_, item gjson.Result) bool { found = protected(item); return !found })
	}
	return found
}
