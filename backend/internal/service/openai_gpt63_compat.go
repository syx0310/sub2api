package service

import "github.com/tidwall/gjson"

func isOpenAIVideoHistoryItemType(typ string) bool {
	switch typ {
	case "video_read_call", "video_read_call_output", "video_metadata_call", "video_metadata_call_output":
		return true
	default:
		return false
	}
}

// Guard before the legacy Chat bridge decodes away Responses-only fields.
// Media is never fetched/decoded here; the native forwarding path owns it.
func hasGPT63ResponsesOnlyFeatures(body []byte) bool {
	view := parseRawJSONView(body)
	if persistent := view.Get("reasoning.experimental.persistent"); persistent.Exists() && persistent.Type != gjson.Null {
		return true
	}
	media := func(item gjson.Result) bool {
		typ := item.Get("type").String()
		switch typ {
		case "input_audio", "input_video_reference":
			return true
		}
		return isOpenAIVideoHistoryItemType(typ)
	}
	checkItem := func(item gjson.Result) bool {
		if media(item) {
			return true
		}
		found := false
		for _, field := range []string{"content", "output"} {
			parts := item.Get(field)
			if !parts.IsArray() {
				continue
			}
			parts.ForEach(func(_, part gjson.Result) bool {
				found = media(part)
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
