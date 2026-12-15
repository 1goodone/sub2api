package service

import (
	"bytes"
	"encoding/json"
	"strings"

	"github.com/Wei-Shaw/sub2api/internal/pkg/openai"
	"github.com/tidwall/gjson"
)

// A fetched or pinned native manifest is not evidence of the inference route's
// capabilities. Restrict models this group can send through BPS or a Chat
// Completions bridge, neither of which reads native encrypted agent payloads.
// Operate on the caller's copy and update its ETag after all group transforms.
func applyCodexRouteCapabilities(body []byte, accounts []Account, group *Group) ([]byte, bool, error) {
	hasBPS := false
	for i := range accounts {
		hasBPS = hasBPS || accounts[i].IsExcelBPSEnabled() ||
			(accounts[i].IsOpenAI() && shouldForwardOpenAIResponsesViaRawChatCompletions(&accounts[i]))
	}
	if !hasBPS && !bytes.Contains(body, []byte("6.3")) && !bytes.Contains(body, []byte(`"persistent"`)) {
		return body, false, nil
	}
	var envelope map[string]json.RawMessage
	if err := json.Unmarshal(body, &envelope); err != nil {
		return nil, false, err
	}
	var models []json.RawMessage
	if err := json.Unmarshal(envelope["models"], &models); err != nil {
		return nil, false, err
	}
	changed := false
	for index, raw := range models {
		slug := strings.TrimSpace(gjson.GetBytes(raw, "slug").String())
		if !hasBPS && !openai.IsGPT63AstraModelSpelling(slug) && !bytes.Contains(raw, []byte(`"persistent"`)) {
			continue
		}
		var model map[string]json.RawMessage
		if json.Unmarshal(raw, &model) != nil {
			continue
		}
		bridge, persistent := codexRouteCapabilities(slug, accounts, group)
		updated := applyCodexPersistentLevel(model, persistent)
		if bridge {
			for _, field := range []string{"multi_agent_version", "multi_agent_reasoning_effort"} {
				if string(model[field]) != "null" {
					model[field] = json.RawMessage("null")
					updated = true
				}
			}
		}
		if updated {
			var err error
			models[index], err = json.Marshal(model)
			if err != nil {
				return nil, false, err
			}
			changed = true
		}
	}
	if !changed {
		return body, false, nil
	}
	var err error
	envelope["models"], err = json.Marshal(models)
	if err != nil {
		return nil, false, err
	}
	result, err := json.Marshal(envelope)
	return result, err == nil, err
}

// Persistent is a Responses mode implemented by the gateway. Older catalogs
// only list fixed efforts. Keep explicit no-reasoning and conflict results.
func applyCodexPersistentLevel(model map[string]json.RawMessage, allowed bool) bool {
	raw := model["supported_reasoning_levels"]
	if !allowed && !bytes.Contains(raw, []byte(`"persistent"`)) {
		return false
	}
	var levels []json.RawMessage
	if json.Unmarshal(raw, &levels) != nil || len(levels) == 0 {
		return false
	}
	effort := func(level json.RawMessage) string {
		value := gjson.ParseBytes(level)
		if value.Type == gjson.String {
			return value.String()
		}
		return value.Get("effort").String()
	}
	kept := levels[:0]
	found := false
	for _, level := range levels {
		if effort(level) == "persistent" {
			if !allowed || found {
				continue
			}
			found = true
		}
		kept = append(kept, level)
	}
	if allowed && !found {
		if first := effort(kept[0]); first == "" || (len(kept) == 1 && first == "none") {
			return false
		}
		level := json.RawMessage(`"persistent"`)
		if gjson.ParseBytes(kept[0]).IsObject() {
			level, _ = json.Marshal(configuredCodexReasoningLevel{
				Effort: "persistent", Description: configuredCodexReasoningLevelDescription("persistent"),
			})
		}
		kept = append(kept, level)
	}
	if len(kept) == len(levels) {
		return false
	}
	model["supported_reasoning_levels"], _ = json.Marshal(kept)
	if !allowed && string(model["default_reasoning_level"]) == `"persistent"` {
		delete(model, "default_reasoning_level")
		if len(kept) > 0 {
			model["default_reasoning_level"], _ = json.Marshal(effort(kept[0]))
		}
	}
	return true
}

func codexRouteCapabilities(slug string, accounts []Account, group *Group) (bridge, persistent bool) {
	if slug == "" {
		return false, false
	}
	persistent = openai.IsGPT63AstraModelSpelling(slug)
	var groupID *int64
	if group != nil {
		groupID = &group.ID
		if persistent {
			limit := NormalizeMaxReasoningEffort(group.MaxReasoningEffort)
			effective, _ := mapReasoningEffort("persistent", group.ReasoningEffortMappings, slug)
			persistent = (limit == "" || limit == "persistent") && effective == "persistent"
		}
	}
	routed := codexModelRoutingAccountIDs(group, slug)
	for i := range accounts {
		account := &accounts[i]
		if len(routed) > 0 && !containsInt64(routed, account.ID) {
			continue
		}
		if !account.IsModelAllowedInGroup(groupID, slug) || !account.IsModelSupported(slug) {
			continue
		}
		if account.IsExcelBPSEnabledForModel(slug) || (account.IsOpenAI() && shouldForwardOpenAIResponsesViaRawChatCompletions(account)) {
			return true, false
		}
		if persistent && !openai.IsGPT63AstraModelSpelling(account.GetMappedModel(slug)) {
			persistent = false
		}
	}
	return false, persistent
}
