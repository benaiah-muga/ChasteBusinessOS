package httpapi

import (
	"encoding/json"
	"fmt"
	"net/http/httptest"
	"strings"
	"testing"
)

func validChatSurfaceArguments() string {
	return `{"title":"Cash _brief_","components":[` +
		`{"id":"root","component":"Column","children":["summary","review"]},` +
		`{"id":"summary","component":"Card","child":"summary_col"},` +
		`{"id":"summary_col","component":"Column","children":["summary_text"]},` +
		`{"id":"summary_text","component":"Text","text":"Cash is **$1.2M** _today_.","variant":"body"},` +
		`{"id":"review","component":"Button","child":"review_label","variant":"primary","action":{"event":{"name":"Explain this cash shift and propose next steps."}}},` +
		`{"id":"review_label","component":"Text","text":"Explain the shift"}` +
		`]}`
}

func TestChatSurfaceFromCallBuildsA2UIEnvelope(t *testing.T) {
	surface, errMessage := chatSurfaceFromCall(chatToolCall{ID: "call-1", Arguments: json.RawMessage(validChatSurfaceArguments())})
	if errMessage != "" {
		t.Fatalf("chatSurfaceFromCall: %s", errMessage)
	}
	if surface.Title != "Cash _brief_" {
		t.Fatalf("title=%q", surface.Title)
	}
	if len(surface.Messages) != 2 {
		t.Fatalf("messages=%d, want 2", len(surface.Messages))
	}
	create := surface.Messages[0]["createSurface"].(map[string]any)
	if surface.Messages[0]["version"] != "1.0" || create["catalogId"] != chatSurfaceCatalogID || create["surfaceId"] != "workmate-call-1" {
		t.Fatalf("createSurface=%v", surface.Messages[0])
	}
	update := surface.Messages[1]["updateComponents"].(map[string]any)
	components, ok := update["components"].([]map[string]any)
	if !ok || len(components) != 6 {
		t.Fatalf("components=%#v", update["components"])
	}
	if components[3]["component"] != "Text" || components[3]["text"] != "Cash is **$1.2M** _today_." {
		t.Fatalf("text component=%v", components[3])
	}
	action := components[4]["action"].(map[string]any)["event"].(map[string]any)
	if action["name"] != "Explain this cash shift and propose next steps." {
		t.Fatalf("action=%v", action)
	}
	encoded, err := json.Marshal(surface)
	if err != nil || !strings.Contains(string(encoded), chatSurfaceCatalogID) || strings.Contains(string(encoded), "functionCall") {
		t.Fatalf("surface json=%s err=%v", encoded, err)
	}
}

func TestChatSurfaceFromCallSanitizesDashes(t *testing.T) {
	arguments := strings.Replace(validChatSurfaceArguments(), "Cash _brief_", "Cash \u2014 brief", 1)
	arguments = strings.Replace(arguments, "Explain the shift", "Explain \u2014 the shift", 1)
	/*
	 * The encoded graph has one button label and one action; both are
	 * user-visible text, so both must pass through the same dash rule as prose.
	 */
	arguments = strings.Replace(arguments, `"action":{"event":{"name":"Explain this cash shift and propose next steps."}}`, `"action":{"event":{"name":"Explain this cash \u2014 shift and propose next steps."}}`, 1)
	surface, errMessage := chatSurfaceFromCall(chatToolCall{ID: "call-2", Arguments: json.RawMessage(arguments)})
	if errMessage != "" {
		t.Fatalf("chatSurfaceFromCall: %s", errMessage)
	}
	if strings.Contains(surface.Title, "\u2014") {
		t.Fatalf("title kept a forbidden dash: %q", surface.Title)
	}
	encoded, _ := json.Marshal(surface)
	if strings.Contains(string(encoded), "\u2014") {
		t.Fatalf("surface kept a forbidden dash: %s", encoded)
	}
}

// A shared leaf first reached through a shallow path must still count when a
// second path would render it beyond the depth limit.
func deepSharedChatSurfaceArguments() string {
	components := []map[string]any{
		{"id": "root", "component": "Column", "children": []string{"shared", "n1"}},
		{"id": "shared", "component": "Text", "text": "Leaf"},
	}
	for index := 1; index <= 11; index++ {
		child := "shared"
		if index < 11 {
			child = fmt.Sprintf("n%d", index+1)
		}
		components = append(components, map[string]any{
			"id":        fmt.Sprintf("n%d", index),
			"component": "Column",
			"children":  []string{child},
		})
	}
	encoded, err := json.Marshal(map[string]any{"title": "Deep briefing", "components": components})
	if err != nil {
		panic(err)
	}
	return string(encoded)
}

func TestChatSurfaceFromCallRejectsUnsafeOrInvalidGraphs(t *testing.T) {
	tests := []struct {
		name      string
		arguments string
		want      string
	}{
		{
			name:      "missing title",
			arguments: `{"components":[{"id":"root","component":"Text","text":"Hi"}]}`,
			want:      "title is required",
		},
		{
			name:      "unsupported component",
			arguments: `{"title":"x","components":[{"id":"root","component":"Image","url":"https://example.com/pixel"}]}`,
			want:      "unsupported component",
		},
		{
			name:      "data binding",
			arguments: `{"title":"x","components":[{"id":"root","component":"Text","text":{"@path":"/cash"}}]}`,
			want:      "only id, component, text, and variant",
		},
		{
			name:      "function action",
			arguments: `{"title":"x","components":[{"id":"root","component":"Button","child":"label","action":{"functionCall":{"call":"openUrl","args":{"url":"https://example.com"}}}},{"id":"label","component":"Text","text":"Open"}]}`,
			want:      "functionCall is not available",
		},
		{
			name:      "missing root",
			arguments: `{"title":"x","components":[{"id":"body","component":"Text","text":"Hi"}]}`,
			want:      "needs a component with id root",
		},
		{
			name:      "dangling child",
			arguments: `{"title":"x","components":[{"id":"root","component":"Column","children":["missing"]}]}`,
			want:      "references missing component",
		},
		{
			name:      "cycle",
			arguments: `{"title":"x","components":[{"id":"root","component":"Column","children":["a"]},{"id":"a","component":"Column","children":["root"]}]}`,
			want:      "cycle",
		},
		{
			name:      "unused component",
			arguments: `{"title":"x","components":[{"id":"root","component":"Text","text":"Hi"},{"id":"orphan","component":"Text","text":"Unused"}]}`,
			want:      "unused: orphan",
		},
		{
			name:      "button label is not text",
			arguments: `{"title":"x","components":[{"id":"root","component":"Column","children":["button"]},{"id":"button","component":"Button","child":"card","action":{"event":{"name":"Do something"}}},{"id":"card","component":"Card","child":"button"}]}`,
			want:      "must use a Text component",
		},
		{
			name:      "depth through a shared component",
			arguments: deepSharedChatSurfaceArguments(),
			want:      "deeper than 12 levels",
		},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			_, errMessage := chatSurfaceFromCall(chatToolCall{ID: "call", Arguments: json.RawMessage(test.arguments)})
			if !strings.Contains(errMessage, test.want) {
				t.Fatalf("error=%q, want it to contain %q", errMessage, test.want)
			}
		})
	}
}

func TestShowSurfaceEmitsOnlyAValidatedSurface(t *testing.T) {
	events := map[string]any{}
	deps := chatLoopDeps{onEvent: func(role string, content map[string]any) {
		events[role] = content
	}}
	result, ok, errMessage := deps.showSurface(chatToolCall{ID: "call-3", Arguments: json.RawMessage(validChatSurfaceArguments())})
	if !ok || errMessage != "" || !strings.Contains(result, `"ok":true`) {
		t.Fatalf("showSurface result=%q ok=%v err=%q", result, ok, errMessage)
	}
	if _, exists := events["surface"]; !exists {
		t.Fatal("showSurface did not emit a surface event")
	}
	delete(events, "surface")
	result, ok, errMessage = deps.showSurface(chatToolCall{ID: "call-4", Arguments: json.RawMessage(`{"title":"x","components":[{"id":"root","component":"Image","url":"https://example.com"}]}`)})
	if ok || errMessage == "" || !strings.Contains(result, "unsupported component") {
		t.Fatalf("invalid surface result=%q ok=%v err=%q", result, ok, errMessage)
	}
	if _, exists := events["surface"]; exists {
		t.Fatal("invalid surface still emitted an event")
	}
}

func chatSurfaceArgumentsWithComponentCount(t *testing.T, count int) string {
	t.Helper()
	if count < 25 {
		t.Fatalf("component count %d is below the multi-section test range", count)
	}
	const groupCount = 12
	leafCount := count - 1 - groupCount
	if leafCount > groupCount*12 {
		t.Fatalf("component count %d needs more than 12 leaves per group", count)
	}
	components := make([]map[string]any, 0, count)
	groups := make([]string, 0, groupCount)
	rootChildren := make([]string, 0, groupCount)
	for index := 0; index < groupCount; index++ {
		groupID := fmt.Sprintf("group%d", index+1)
		groups = append(groups, groupID)
		rootChildren = append(rootChildren, groupID)
	}
	components = append(components, map[string]any{"id": "root", "component": "Column", "children": rootChildren})
	groupChildren := make([][]string, groupCount)
	for index := 0; index < leafCount; index++ {
		group := index % groupCount
		leafID := fmt.Sprintf("text%d", index+1)
		groupChildren[group] = append(groupChildren[group], leafID)
		components = append(components, map[string]any{
			"id": leafID, "component": "Text", "text": "Briefing line", "variant": "body",
		})
	}
	for index, groupID := range groups {
		components = append(components, map[string]any{
			"id": groupID, "component": "Column", "children": groupChildren[index],
		})
	}
	encoded, err := json.Marshal(map[string]any{
		"title":      "Multi-section briefing",
		"components": components,
	})
	if err != nil {
		t.Fatalf("encode compact briefing: %v", err)
	}
	return string(encoded)
}

func TestChatSurfaceAcceptsCompactMultiSectionBriefing(t *testing.T) {
	surface, errMessage := chatSurfaceFromCall(chatToolCall{ID: "call-multi", Arguments: json.RawMessage(chatSurfaceArgumentsWithComponentCount(t, 35))})
	if errMessage != "" {
		t.Fatalf("35-component briefing refused: %s", errMessage)
	}
	update := surface.Messages[1]["updateComponents"].(map[string]any)
	if components, ok := update["components"].([]map[string]any); !ok || len(components) != 35 {
		t.Fatalf("encoded components=%#v, want 35", update["components"])
	}
}

func TestChatSurfaceRefusesOversizedBriefing(t *testing.T) {
	_, errMessage := chatSurfaceFromCall(chatToolCall{ID: "call-too-many", Arguments: json.RawMessage(chatSurfaceArgumentsWithComponentCount(t, 49))})
	if !strings.Contains(errMessage, "supports at most 48 components") {
		t.Fatalf("oversized briefing error=%q", errMessage)
	}
}

func TestHandleChatLoopEventStreamsAndPersistsSurface(t *testing.T) {
	store := newFakeChatSessionStore()
	handler := &chatSessionHandler{store: store}
	recorder := httptest.NewRecorder()
	writer := newChatNDJSONWriter(recorder, "session")
	handler.handleChatLoopEvent(writer, "org", "session", "turn-1", "surface", map[string]any{
		"surface": map[string]any{
			"title":    "Cash brief",
			"messages": []map[string]any{{"version": "1.0", "createSurface": map[string]any{"surfaceId": "workmate-call-1", "catalogId": chatSurfaceCatalogID}}},
		},
	})
	var event map[string]any
	if err := json.Unmarshal(recorder.Body.Bytes(), &event); err != nil {
		t.Fatalf("decode event: %v body=%s", err, recorder.Body.String())
	}
	surface, _ := event["surface"].(map[string]any)
	if event["type"] != "surface" || surface["title"] != "Cash brief" {
		t.Fatalf("event=%v", event)
	}
	events := store.recordedEvents()
	if len(events) != 1 || events[0].role != "surface" {
		t.Fatalf("persisted events=%+v", events)
	}
}
