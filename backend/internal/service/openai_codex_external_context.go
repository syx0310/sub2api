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
	if hasDuplicateJSONObjectKeys(item) {
		return false
	}
	callID := item.Get("call_id")
	if callID.Exists() && (callID.Type != gjson.String || strings.TrimSpace(callID.String()) != "") {
		return false
	}
	output := item.Get("output")
	namespaceValue, nameValue := item.Get("namespace"), item.Get("name")
	if namespaceValue.Type != gjson.String || nameValue.Type != gjson.String {
		return false
	}
	namespace, name := namespaceValue.String(), nameValue.String()
	if !callID.Exists() && isCodexNativeContextName(namespace, name) && output.Type == gjson.String {
		return true
	}
	if isCodexExternalContextName(namespace, name) {
		return output.Type == gjson.String && validCodexExternalContextText(name, output.String())
	}
	return !callID.Exists() && (isCodexEncryptedHookOutput(namespace, name, output) || isCodexGuardianReply(namespace, name, output))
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
	if _, exists := item["call_id"]; !exists && isCodexNativeContextName(namespace, name) {
		_, ok := item["output"].(string)
		return ok
	}
	if isCodexExternalContextName(namespace, name) {
		output, ok := item["output"].(string)
		return ok && validCodexExternalContextText(name, output)
	}
	if _, exists := item["call_id"]; exists {
		return false
	}
	if !isCodexEncryptedHookName(namespace, name) && (namespace != "guardian" || name != "subagent_reply") {
		return false
	}
	output, err := json.Marshal(item["output"])
	return err == nil &&
		(isCodexEncryptedHookOutput(namespace, name, gjson.ParseBytes(output)) || isCodexGuardianReply(namespace, name, gjson.ParseBytes(output)))
}

// Current Codex can give untrusted external context a source-defined name and
// an empty text value. It is data, never a tool declaration or authorization.
// Keep the older page snapshot adapter separate; no generic text rewriting.
func isCodexNativeContextName(namespace, name string) bool {
	// v0.2.28 also carries Codex App's standalone delegation/update inputs.
	// These are context, not tool receipts: never manufacture a call_id for them.
	if namespace == "codex_app" {
		switch name {
		case "create_thread", "send_message_to_thread", "automation_update":
			return true
		}
		return false
	}
	return namespace == "agent" && name != "" && len(name) <= 256 &&
		strings.TrimSpace(name) == name && strings.IndexFunc(name, unicode.IsControl) < 0 &&
		!strings.HasPrefix(name, "codex_apps_")
}

// Guardian projects encrypted subagent messages into standalone tool evidence.
// Preserve ordered parts and opaque IDs/ciphertext; the MCP hook's 40 KB cap
// does not apply to this format (normal request-size limits still apply).
func isCodexGuardianReply(namespace, name string, output gjson.Result) bool {
	if namespace != "guardian" || name != "subagent_reply" || !output.IsArray() {
		return false
	}
	count, encrypted, valid := 0, false, true
	output.ForEach(func(_, part gjson.Result) bool {
		if !part.IsObject() {
			valid = false
			return false
		}
		switch part.Get("type").String() {
		case "input_text":
			text := part.Get("text")
			valid = text.Type == gjson.String
			if count == 0 {
				header, _, ok := strings.Cut(text.String(), "]\n")
				author, recipient, hasPaths := strings.Cut(strings.TrimPrefix(header, "[assistant:"), " → ")
				relative, isDescendant := strings.CutPrefix(author, recipient)
				valid = valid && ok && strings.HasPrefix(header, "[assistant:") && hasPaths && isDescendant &&
					strings.HasPrefix(relative, "/") && validCodexAgentPath(author) && validCodexAgentPath(recipient)
			}
		case "encrypted_content":
			cipher := part.Get("encrypted_content")
			valid = count > 0 && cipher.Type == gjson.String && strings.TrimSpace(cipher.String()) != ""
			encrypted = true
		default:
			valid = false
		}
		count++
		return valid
	})
	return valid && encrypted
}

func validCodexAgentPath(path string) bool {
	if path == "/root" || path == "/morpheus" {
		return true
	}
	if !strings.HasPrefix(path, "/root/") {
		return false
	}
	for segment := range strings.SplitSeq(strings.TrimPrefix(path, "/root/"), "/") {
		if segment == "" || segment == "root" {
			return false
		}
		for _, ch := range segment {
			validCharacter := ch >= 'a' && ch <= 'z' || ch >= '0' && ch <= '9' || ch == '_'
			if !validCharacter {
				return false
			}
		}
	}
	return true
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
		if isOpenAIEncryptedToolCallItem(item) {
			return true
		}
		return item.Get("type").String() == "function_call_output" &&
			(isCodexEncryptedHookOutput(item.Get("namespace").String(), item.Get("name").String(), item.Get("output")) ||
				isCodexGuardianReply(item.Get("namespace").String(), item.Get("name").String(), item.Get("output")))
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
