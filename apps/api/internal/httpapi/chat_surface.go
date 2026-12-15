package httpapi

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"sort"
	"strings"

	"github.com/benaiah-muga/ChasteBusinessOS/apps/api/internal/agentturn"
)

const (
	chatSurfaceCatalogID      = "https://a2ui.org/specification/v1_0/catalogs/basic/catalog.json"
	chatSurfaceVersion        = "1.0"
	chatSurfaceMaxBytes       = 48 << 10
	chatSurfaceMaxComponents  = 48
	chatSurfaceMaxChildren    = 12
	chatSurfaceMaxDepth       = 12
	chatSurfaceMaxTitleUnits  = 140
	chatSurfaceMaxTextUnits   = 4000
	chatSurfaceMaxActionUnits = 500
	chatSurfaceMaxIDUnits     = 64
)

// chatSurface is the display payload carried by a surface event. The messages
// are A2UI v1.0 envelopes; the Chaste web client validates them again and draws
// only the small catalog enforced here.
type chatSurface struct {
	Title    string           `json:"title"`
	Messages []map[string]any `json:"messages"`
}

type chatSurfaceResult struct {
	OK   bool   `json:"ok"`
	Note string `json:"note"`
}

type chatSurfaceNode struct {
	id        string
	kind      string
	child     string
	children  []string
	text      string
	variant   string
	action    string
	justify   string
	align     string
	direction string
	axis      string
}

func (n chatSurfaceNode) references() []string {
	if n.child != "" {
		return []string{n.child}
	}
	return n.children
}

func (n chatSurfaceNode) encoded() map[string]any {
	component := map[string]any{"id": n.id, "component": n.kind}
	switch n.kind {
	case "Column", "Row":
		component["children"] = n.children
		if n.justify != "" {
			component["justify"] = n.justify
		}
		if n.align != "" {
			component["align"] = n.align
		}
	case "List":
		component["children"] = n.children
		component["direction"] = n.direction
		component["align"] = n.align
	case "Card":
		component["child"] = n.child
	case "Text":
		component["text"] = n.text
		component["variant"] = n.variant
	case "Button":
		component["child"] = n.child
		component["variant"] = n.variant
		component["action"] = map[string]any{"event": map[string]any{"name": n.action}}
	case "Divider":
		component["axis"] = n.axis
	}
	return component
}

func chatShowSurfaceToolSpec() chatToolSpec {
	return chatToolSpec{
		Name: "show_surface",
		Description: "Render a compact visual briefing in the conversation as an A2UI v1.0 surface with the basic catalog. " +
			"Use it when a brief, comparison, or plan is easier to scan as a small layout than as paragraphs. " +
			"Build a component graph with ids, starting at id root. Allowed components: " +
			"Column or Row {id, component, children:[ids], justify?, align?}; " +
			"List {id, component, children:[ids], direction:'vertical'|'horizontal', align?}; " +
			"Card {id, component, child:id}; " +
			"Text {id, component, text:'plain text or simple markdown', variant:'body'|'caption'}; " +
			"Button {id, component, child:<Text id>, variant:'default'|'primary'|'borderless', action:{event:{name:'plain-language request to send as the user next message'}}}; " +
			"Divider {id, component, axis:'horizontal'|'vertical'}. " +
			"All properties must be literal. No images, URLs, inputs, data bindings, or function calls. " +
			"Root must exist and every component must be reachable from root. Buttons only send a follow-up message to you; they do not approve or execute anything. " +
			"Keep the tree compact: at most 48 components total and 12 direct children per container. " +
			"Never put an approval decision in a surface; approvals belong to the governed proposal card.",
		Parameters: json.RawMessage(`{"type":"object","properties":{"title":{"type":"string","description":"Short plain-text heading for the briefing."},"components":{"type":"array","description":"A2UI v1.0 basic-catalog component objects in adjacency-list form. The root component id is root.","items":{"type":"object"}}},"required":["title","components"],"additionalProperties":false}`),
	}
}

// showChatSurface validates and displays one agent-authored surface. A refusal
// is returned to the model as a tool error instead of displaying a partial tree.
func (deps chatLoopDeps) showSurface(call chatToolCall) (string, bool, string) {
	surface, errMessage := chatSurfaceFromCall(call)
	if errMessage != "" {
		return chatMustEncode(chatToolRefusal{Error: errMessage}), false, errMessage
	}
	if deps.onEvent != nil {
		deps.onEvent("surface", map[string]any{"surface": surface})
	}
	return chatMustEncode(chatSurfaceResult{
		OK:   true,
		Note: "Surface shown. Explain the brief briefly, or continue the task. Buttons send a follow-up message as the user, not a governed action. Never describe a surface as approval.",
	}), true, ""
}

func chatSurfaceFromCall(call chatToolCall) (chatSurface, string) {
	if len(call.Arguments) > chatSurfaceMaxBytes {
		return chatSurface{}, "show_surface input is too large"
	}
	var input struct {
		Title      string            `json:"title"`
		Components []json.RawMessage `json:"components"`
	}
	if err := decodeChatSurfaceJSON(call.Arguments, &input); err != nil {
		return chatSurface{}, "show_surface input must contain only title and components"
	}
	title := strings.TrimSpace(agentturn.Sanitize(input.Title))
	if title == "" {
		return chatSurface{}, "show_surface title is required"
	}
	if utf16Length(title) > chatSurfaceMaxTitleUnits {
		return chatSurface{}, "show_surface title is too long"
	}
	if len(input.Components) == 0 {
		return chatSurface{}, "show_surface needs at least one component"
	}
	if len(input.Components) > chatSurfaceMaxComponents {
		return chatSurface{}, fmt.Sprintf("show_surface supports at most %d components", chatSurfaceMaxComponents)
	}
	nodes := make(map[string]chatSurfaceNode, len(input.Components))
	order := make([]chatSurfaceNode, 0, len(input.Components))
	for index, raw := range input.Components {
		node, errMessage := decodeChatSurfaceNode(raw)
		if errMessage != "" {
			return chatSurface{}, fmt.Sprintf("component %d: %s", index+1, errMessage)
		}
		if _, exists := nodes[node.id]; exists {
			return chatSurface{}, fmt.Sprintf("duplicate component id %q", node.id)
		}
		nodes[node.id] = node
		order = append(order, node)
	}
	if errMessage := validateChatSurfaceGraph(nodes); errMessage != "" {
		return chatSurface{}, errMessage
	}
	components := make([]map[string]any, 0, len(order))
	for _, node := range order {
		components = append(components, node.encoded())
	}
	surfaceID := "workmate-" + safeChatSurfaceID(call.ID)
	return chatSurface{
		Title: title,
		Messages: []map[string]any{
			{
				"version": chatSurfaceVersion,
				"createSurface": map[string]any{
					"surfaceId": surfaceID,
					"catalogId": chatSurfaceCatalogID,
				},
			},
			{
				"version": chatSurfaceVersion,
				"updateComponents": map[string]any{
					"surfaceId":  surfaceID,
					"components": components,
				},
			},
		},
	}, ""
}

func decodeChatSurfaceJSON(raw []byte, target any) error {
	decoder := json.NewDecoder(bytes.NewReader(raw))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(target); err != nil {
		return err
	}
	var trailing any
	if err := decoder.Decode(&trailing); err != io.EOF {
		if err == nil {
			return errors.New("multiple JSON values")
		}
		return err
	}
	return nil
}

func decodeChatSurfaceNode(raw json.RawMessage) (chatSurfaceNode, string) {
	var header struct {
		ID        string `json:"id"`
		Component string `json:"component"`
	}
	if err := json.Unmarshal(raw, &header); err != nil {
		return chatSurfaceNode{}, "must be an object with an id and component"
	}
	id := strings.TrimSpace(header.ID)
	if !validChatSurfaceID(id) {
		return chatSurfaceNode{}, "id must start with a letter and use only letters, numbers, underscores, or hyphens"
	}
	base := chatSurfaceNode{id: id, kind: header.Component}
	switch header.Component {
	case "Column", "Row":
		var input struct {
			ID        string   `json:"id"`
			Component string   `json:"component"`
			Children  []string `json:"children"`
			Justify   string   `json:"justify,omitempty"`
			Align     string   `json:"align,omitempty"`
		}
		if err := decodeChatSurfaceJSON(raw, &input); err != nil {
			return chatSurfaceNode{}, "only id, component, children, justify, and align are allowed"
		}
		if errMessage := validateChatSurfaceChildren(input.Children); errMessage != "" {
			return chatSurfaceNode{}, errMessage
		}
		if input.Justify != "" && !validChatSurfaceJustify(input.Justify) {
			return chatSurfaceNode{}, "justify must be start, center, end, spaceBetween, spaceAround, spaceEvenly, or stretch"
		}
		if input.Align != "" && !validChatSurfaceAlign(input.Align) {
			return chatSurfaceNode{}, "align must be start, center, end, or stretch"
		}
		base.children = input.Children
		base.justify = input.Justify
		base.align = input.Align
	case "List":
		var input struct {
			ID        string   `json:"id"`
			Component string   `json:"component"`
			Children  []string `json:"children"`
			Direction string   `json:"direction"`
			Align     string   `json:"align"`
		}
		if err := decodeChatSurfaceJSON(raw, &input); err != nil {
			return chatSurfaceNode{}, "only id, component, children, direction, and align are allowed"
		}
		if errMessage := validateChatSurfaceChildren(input.Children); errMessage != "" {
			return chatSurfaceNode{}, errMessage
		}
		if input.Direction == "" {
			input.Direction = "vertical"
		}
		if input.Direction != "vertical" && input.Direction != "horizontal" {
			return chatSurfaceNode{}, "direction must be vertical or horizontal"
		}
		if input.Align == "" {
			input.Align = "stretch"
		}
		if !validChatSurfaceAlign(input.Align) {
			return chatSurfaceNode{}, "align must be start, center, end, or stretch"
		}
		base.children = input.Children
		base.direction = input.Direction
		base.align = input.Align
	case "Card":
		var input struct {
			ID        string `json:"id"`
			Component string `json:"component"`
			Child     string `json:"child"`
		}
		if err := decodeChatSurfaceJSON(raw, &input); err != nil {
			return chatSurfaceNode{}, "only id, component, and child are allowed"
		}
		if !validChatSurfaceID(input.Child) {
			return chatSurfaceNode{}, "child must be a valid component id"
		}
		base.child = input.Child
	case "Text":
		var input struct {
			ID        string `json:"id"`
			Component string `json:"component"`
			Text      string `json:"text"`
			Variant   string `json:"variant,omitempty"`
		}
		if err := decodeChatSurfaceJSON(raw, &input); err != nil {
			return chatSurfaceNode{}, "only id, component, text, and variant are allowed"
		}
		text := strings.TrimSpace(agentturn.Sanitize(input.Text))
		if text == "" {
			return chatSurfaceNode{}, "text is required"
		}
		if utf16Length(text) > chatSurfaceMaxTextUnits {
			return chatSurfaceNode{}, "text is too long"
		}
		variant := input.Variant
		if variant == "" {
			variant = "body"
		}
		if variant != "body" && variant != "caption" {
			return chatSurfaceNode{}, "variant must be body or caption"
		}
		base.text = text
		base.variant = variant
	case "Button":
		var input struct {
			ID        string `json:"id"`
			Component string `json:"component"`
			Child     string `json:"child"`
			Variant   string `json:"variant,omitempty"`
			Action    struct {
				Event *struct {
					Name string `json:"name"`
				} `json:"event"`
				FunctionCall json.RawMessage `json:"functionCall"`
			} `json:"action"`
		}
		if err := decodeChatSurfaceJSON(raw, &input); err != nil {
			return chatSurfaceNode{}, "only id, component, child, variant, and action.event.name are allowed"
		}
		if !validChatSurfaceID(input.Child) {
			return chatSurfaceNode{}, "child must be a Text component id"
		}
		if input.Action.FunctionCall != nil {
			return chatSurfaceNode{}, "action.functionCall is not available"
		}
		if input.Action.Event == nil {
			return chatSurfaceNode{}, "action.event.name is required"
		}
		action := strings.TrimSpace(agentturn.Sanitize(input.Action.Event.Name))
		if action == "" {
			return chatSurfaceNode{}, "action.event.name is required"
		}
		if utf16Length(action) > chatSurfaceMaxActionUnits {
			return chatSurfaceNode{}, "action.event.name is too long"
		}
		variant := input.Variant
		if variant == "" {
			variant = "default"
		}
		if variant != "default" && variant != "primary" && variant != "borderless" {
			return chatSurfaceNode{}, "variant must be default, primary, or borderless"
		}
		base.child = input.Child
		base.action = action
		base.variant = variant
	case "Divider":
		var input struct {
			ID        string `json:"id"`
			Component string `json:"component"`
			Axis      string `json:"axis,omitempty"`
		}
		if err := decodeChatSurfaceJSON(raw, &input); err != nil {
			return chatSurfaceNode{}, "only id, component, and axis are allowed"
		}
		axis := input.Axis
		if axis == "" {
			axis = "horizontal"
		}
		if axis != "horizontal" && axis != "vertical" {
			return chatSurfaceNode{}, "axis must be horizontal or vertical"
		}
		base.axis = axis
	default:
		return chatSurfaceNode{}, "unsupported component; use Column, Row, List, Card, Text, Button, or Divider"
	}
	return base, ""
}

func validateChatSurfaceGraph(nodes map[string]chatSurfaceNode) string {
	if _, ok := nodes["root"]; !ok {
		return "show_surface needs a component with id root"
	}
	for id, node := range nodes {
		for _, child := range node.references() {
			if _, ok := nodes[child]; !ok {
				return fmt.Sprintf("component %q references missing component %q", id, child)
			}
		}
		if node.kind == "Button" {
			label, ok := nodes[node.child]
			if !ok || label.kind != "Text" {
				return fmt.Sprintf("button %q must use a Text component as its child", id)
			}
			if utf16Length(label.text) > 160 {
				return fmt.Sprintf("button %q label is too long", id)
			}
		}
	}
	visiting := make(map[string]bool)
	heights := make(map[string]int)
	// Memoized heights keep the depth limit honest for shared components: a
	// node reached again from a deeper path still counts at its longest depth.
	var walk func(string) (int, string)
	walk = func(id string) (int, string) {
		if visiting[id] {
			return 0, fmt.Sprintf("component references form a cycle at %q", id)
		}
		if height, ok := heights[id]; ok {
			return height, ""
		}
		visiting[id] = true
		height := 1
		for _, child := range nodes[id].references() {
			childHeight, errMessage := walk(child)
			if errMessage != "" {
				return 0, errMessage
			}
			if childHeight+1 > height {
				height = childHeight + 1
			}
		}
		visiting[id] = false
		heights[id] = height
		return height, ""
	}
	height, errMessage := walk("root")
	if errMessage != "" {
		return errMessage
	}
	if height > chatSurfaceMaxDepth {
		return fmt.Sprintf("component tree is deeper than %d levels", chatSurfaceMaxDepth)
	}
	if len(heights) != len(nodes) {
		orphans := make([]string, 0, len(nodes)-len(heights))
		for id := range nodes {
			if _, ok := heights[id]; !ok {
				orphans = append(orphans, id)
			}
		}
		sort.Strings(orphans)
		return fmt.Sprintf("components must be reachable from root; unused: %s", strings.Join(orphans, ", "))
	}
	return ""
}

func validateChatSurfaceChildren(children []string) string {
	if len(children) == 0 {
		return "children must contain at least one component id"
	}
	if len(children) > chatSurfaceMaxChildren {
		return fmt.Sprintf("children supports at most %d entries", chatSurfaceMaxChildren)
	}
	seen := make(map[string]bool, len(children))
	for _, child := range children {
		if !validChatSurfaceID(child) {
			return "children must be valid component ids"
		}
		if seen[child] {
			return fmt.Sprintf("children repeats component id %q", child)
		}
		seen[child] = true
	}
	return ""
}

func validChatSurfaceID(value string) bool {
	if value == "" || len(value) > chatSurfaceMaxIDUnits {
		return false
	}
	for index, char := range value {
		letter := (char >= 'a' && char <= 'z') || (char >= 'A' && char <= 'Z')
		number := char >= '0' && char <= '9'
		if index == 0 {
			if !letter {
				return false
			}
		} else if !letter && !number && char != '_' && char != '-' {
			return false
		}
	}
	return true
}

func validChatSurfaceJustify(value string) bool {
	switch value {
	case "start", "center", "end", "spaceBetween", "spaceAround", "spaceEvenly", "stretch":
		return true
	}
	return false
}

func validChatSurfaceAlign(value string) bool {
	switch value {
	case "start", "center", "end", "stretch":
		return true
	}
	return false
}

func safeChatSurfaceID(value string) string {
	var builder strings.Builder
	for _, char := range value {
		if (char >= 'a' && char <= 'z') || (char >= 'A' && char <= 'Z') || (char >= '0' && char <= '9') || char == '-' || char == '_' {
			builder.WriteRune(char)
		}
		if builder.Len() >= 48 {
			break
		}
	}
	if builder.Len() == 0 {
		return "briefing"
	}
	return builder.String()
}
