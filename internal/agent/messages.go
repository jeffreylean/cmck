package agent

import "github.com/openai/openai-go/v3"

func SystemMessage(content string) openai.ChatCompletionMessageParamUnion {
	return openai.SystemMessage(content)
}

func UserMessage(content string) openai.ChatCompletionMessageParamUnion {
	return openai.UserMessage(content)
}

func ToolMessage(toolCallID, content string) openai.ChatCompletionMessageParamUnion {
	return openai.ToolMessage(toolCallID, content)
}
