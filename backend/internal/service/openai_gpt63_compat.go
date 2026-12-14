package service

import (
	"strings"

	"github.com/tidwall/gjson"
)

// Hosted clock and video calls are paired by opaque IDs, not function IDs.
func isOpenAIOpaqueHistoryCall(typ string) bool {
	switch typ {
	case "clock_call", "clock_call_output", "video_read_call", "video_read_call_output", "video_metadata_call", "video_metadata_call_output":
		return true
	default:
		return false
	}
}

// Guard before the legacy Chat bridge decodes away Responses-only fields.
// Media is never fetched/decoded here; the native forwarding path owns it.
func hasGPT63ResponsesOnlyFeatures(body []byte) bool {
	view := parseRawJSONView(body)
	if persistent := view.Get(publicPersistentPath); persistent.Exists() && persistent.Type != gjson.Null {
		return true
	}
	for _, path := range []string{"reasoning.effort", "reasoning_effort"} {
		if strings.EqualFold(strings.TrimSpace(view.Get(path).Str), "disabled") {
			return true
		}
	}
	if view.Get(`tools.#(type=="clock")`).Exists() {
		return true
	}
	nativeItem := func(item gjson.Result) bool {
		typ := item.Get("type").String()
		switch typ {
		case "configuration_update", "reasoning_deadline", "current_time_reminder", "input_audio", "input_video_reference":
			return true
		case "additional_tools":
			return item.Get(`tools.#(type=="clock")`).Exists()
		}
		return isOpenAIOpaqueHistoryCall(typ)
	}
	checkItem := func(item gjson.Result) bool {
		if nativeItem(item) {
			return true
		}
		found := false
		for _, field := range []string{"content", "output"} {
			parts := item.Get(field)
			if !parts.IsArray() {
				continue
			}
			parts.ForEach(func(_, part gjson.Result) bool {
				found = nativeItem(part)
				return !found
			})
			if found {
				break
			}
		}
		return found
	}
	input := view.Get("input")
	if input.IsObject() {
		return checkItem(input)
	}
	if !input.IsArray() {
		return false
	}
	found := false
	input.ForEach(func(_, item gjson.Result) bool {
		found = checkItem(item)
		return !found
	})
	return found
}
