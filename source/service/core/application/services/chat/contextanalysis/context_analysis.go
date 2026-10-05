// Package contextanalysis provides conversation history analysis to track what
// questions have already been answered, avoiding redundant re-asking.
package contextanalysis

import (
	"encoding/json"
	"strings"

	"naokiagents/service/core/domain/chat"
	"naokiagents/services/conversations"
)

// AnalyzeMessages scans the conversation history and extracts topics that have
// already been answered. It looks for:
// 1. naoki_ask_user tool calls with topic field and their user responses
// 2. naoki_choose_design_style tool calls and selections
// 3. Inferred answers from user messages that clearly state preferences
func AnalyzeMessages(messages []conversations.Message) chat.ConversationContext {
	ctx := chat.ConversationContext{
		AnsweredTopics: make(map[string]chat.AnsweredTopic),
	}

	// Track pending ask_user calls by call_id to match with user responses
	pendingQuestions := make(map[string]pendingQuestion)

	for i, msg := range messages {
		switch msg.Type {
		case conversations.TypeAssistant:
			var view conversations.AssistantView
			if err := msg.Payload.DecodeView(&view); err != nil {
				continue
			}
			var llm conversations.AssistantLLM
			_ = msg.Payload.DecodeLLM(&llm)
			arguments := make(map[string]json.RawMessage, len(llm.Calls))
			for _, call := range llm.Calls {
				arguments[call.ID] = call.Arguments
			}

			for _, call := range view.Calls {
				switch call.Name {
				case "naoki_ask_user":
					pq := parseAskUserCall(arguments[call.ID])
					if pq.topic != "" && pq.question != "" {
						pendingQuestions[call.ID] = pq
					}

				case "naoki_choose_design_style":
					// Design style selection — look for the result in following messages
					ctx.AnsweredTopics[chat.TopicDesignStyle] = chat.AnsweredTopic{
						Question: "Visual style selection",
						Source:   "design_canvas",
					}
				}
			}

		case conversations.TypeUser:
			var view conversations.UserView
			if err := msg.Payload.DecodeView(&view); err != nil {
				continue
			}

			text := strings.TrimSpace(view.Text)
			if text == "" {
				continue
			}

			// Match against pending questions from the immediately preceding turn
			// Look for tool_result messages right before this user message
			if i > 0 {
				for callID, pq := range pendingQuestions {
					// Record the answer
					ctx.AnsweredTopics[pq.topic] = chat.AnsweredTopic{
						Question: pq.question,
						Answer:   text,
						Source:   "ask_user",
					}
					delete(pendingQuestions, callID)
					break // Only one question should be pending at a time
				}
			}

			// Infer product type from clear statements
			inferProductType(&ctx, text)

		case conversations.TypeToolResult:
			var result conversations.ToolResultLLM
			if err := msg.Payload.DecodeLLM(&result); err != nil {
				continue
			}

			// If this is a design style result, extract the chosen style
			if strings.Contains(result.Output, "design_style") || strings.Contains(result.Output, "visual_style") {
				extractDesignStyle(&ctx, result.Output)
			}
		}
	}

	// Infer product type from answered topics
	if surface, ok := ctx.AnsweredTopics[chat.TopicProductSurface]; ok {
		ctx.ProductType = inferProductTypeFromSurface(surface.Answer)
	}

	return ctx
}

type pendingQuestion struct {
	topic    string
	question string
	options  []string
}

func parseAskUserCall(arguments []byte) pendingQuestion {
	var args struct {
		Question string   `json:"question"`
		Topic    string   `json:"topic"`
		Options  []string `json:"options"`
	}
	if err := json.Unmarshal(arguments, &args); err != nil {
		return pendingQuestion{}
	}
	return pendingQuestion{
		topic:    args.Topic,
		question: args.Question,
		options:  args.Options,
	}
}

func inferProductType(ctx *chat.ConversationContext, text string) {
	lower := strings.ToLower(text)

	// Look for clear product type indicators
	if strings.Contains(lower, "web app") || strings.Contains(lower, "webapp") ||
		strings.Contains(lower, "browser") || strings.Contains(lower, "website") {
		if _, ok := ctx.AnsweredTopics[chat.TopicProductSurface]; !ok {
			ctx.AnsweredTopics[chat.TopicProductSurface] = chat.AnsweredTopic{
				Answer: "Browser / web app",
				Source: "inferred",
			}
			ctx.ProductType = "web"
		}
	}

	if strings.Contains(lower, "mobile app") || strings.Contains(lower, "phone app") ||
		strings.Contains(lower, "ios app") || strings.Contains(lower, "android app") {
		if _, ok := ctx.AnsweredTopics[chat.TopicProductSurface]; !ok {
			ctx.AnsweredTopics[chat.TopicProductSurface] = chat.AnsweredTopic{
				Answer: "Phone / mobile app",
				Source: "inferred",
			}
			ctx.ProductType = "mobile"
		}
	}

	if strings.Contains(lower, "api") || strings.Contains(lower, "backend") ||
		strings.Contains(lower, "server") || strings.Contains(lower, "microservice") {
		if _, ok := ctx.AnsweredTopics[chat.TopicProductSurface]; !ok {
			ctx.AnsweredTopics[chat.TopicProductSurface] = chat.AnsweredTopic{
				Answer: "Backend / API",
				Source: "inferred",
			}
			ctx.ProductType = "api"
		}
	}
}

func extractDesignStyle(ctx *chat.ConversationContext, output string) {
	// Parse the design style from tool output
	var result map[string]any
	if err := json.Unmarshal([]byte(output), &result); err != nil {
		return
	}

	// Look for style in common field names
	for _, key := range []string{"style", "design_style", "visual_style", "selected_style"} {
		if style, ok := result[key].(string); ok && style != "" {
			ctx.DesignStyle = style
			if topic, exists := ctx.AnsweredTopics[chat.TopicDesignStyle]; exists {
				topic.Answer = style
				ctx.AnsweredTopics[chat.TopicDesignStyle] = topic
			}
			return
		}
	}
}

func inferProductTypeFromSurface(answer string) string {
	lower := strings.ToLower(answer)
	if strings.Contains(lower, "browser") || strings.Contains(lower, "web") {
		return "web"
	}
	if strings.Contains(lower, "phone") || strings.Contains(lower, "mobile") {
		return "mobile"
	}
	if strings.Contains(lower, "desktop") {
		return "desktop"
	}
	if strings.Contains(lower, "backend") || strings.Contains(lower, "api") {
		return "api"
	}
	return ""
}

// UnansweredTopics returns the list of required topic keys that have not yet
// been answered in the conversation context.
func UnansweredTopics(ctx chat.ConversationContext, required []string) []string {
	var unanswered []string
	for _, topic := range required {
		if _, ok := ctx.AnsweredTopics[topic]; !ok {
			unanswered = append(unanswered, topic)
		}
	}
	return unanswered
}

// HasTopic returns true if the given topic has already been answered.
func HasTopic(ctx chat.ConversationContext, topic string) bool {
	_, ok := ctx.AnsweredTopics[topic]
	return ok
}

// GetAnswer returns the answer for a topic, or empty string if not answered.
func GetAnswer(ctx chat.ConversationContext, topic string) string {
	if t, ok := ctx.AnsweredTopics[topic]; ok {
		return t.Answer
	}
	return ""
}
