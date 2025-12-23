package agent

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"os"

	"cmck/internal/tools"

	"github.com/openai/openai-go/v3"
	"github.com/openai/openai-go/v3/option"
)

type Agent struct {
	client   *openai.Client
	model    string
	registry *tools.Registry
	maxSteps int
	history  []openai.ChatCompletionMessageParamUnion
}

type Config struct {
	BaseURL  string
	APIKey   string
	Model    string
	MaxSteps int
}

func New(cfg Config, registry *tools.Registry) *Agent {
	if cfg.BaseURL == "" {
		cfg.BaseURL = "https://api.fireworks.ai/inference/v1"
	}
	if cfg.APIKey == "" {
		cfg.APIKey = os.Getenv("FIREWORKS_API_KEY")
	}
	if cfg.Model == "" {
		cfg.Model = "accounts/fireworks/models/kimi-k2-instruct-0905"
	}
	if cfg.MaxSteps == 0 {
		cfg.MaxSteps = 10
	}

	client := openai.NewClient(
		option.WithBaseURL(cfg.BaseURL),
		option.WithAPIKey(cfg.APIKey),
	)

	return &Agent{
		client:   &client,
		model:    cfg.Model,
		registry: registry,
		maxSteps: cfg.MaxSteps,
		history:  make([]openai.ChatCompletionMessageParamUnion, 0),
	}
}

func (a *Agent) Run(ctx context.Context, prompt string, output io.Writer) error {
	a.history = append(a.history, openai.UserMessage(prompt))

	for step := 0; step < a.maxSteps; step++ {
		toolCalls, content, err := a.step(ctx)
		if err != nil {
			return fmt.Errorf("step %d: %w", step, err)
		}

		if len(toolCalls) == 0 {
			if content != "" {
				fmt.Fprint(output, content)
			}
			return nil
		}

		a.history = append(a.history, a.assistantMessageWithToolCalls(content, toolCalls))

		for _, tc := range toolCalls {
			fmt.Fprintf(output, "\n>>> Calling tool: %s\n", tc.Function.Name)
			fmt.Fprintf(output, "    Args: %s\n", tc.Function.Arguments)

			call := tools.ToolCall{
				ID:        tc.ID,
				Name:      tc.Function.Name,
				Arguments: json.RawMessage(tc.Function.Arguments),
			}
			result := a.registry.Execute(ctx, call)

			var resultJSON string
			if result.Error != "" {
				resultJSON = fmt.Sprintf(`{"error": %q}`, result.Error)
				fmt.Fprintf(output, "    Error: %s\n", result.Error)
			} else {
				b, _ := json.Marshal(result.Result)
				resultJSON = string(b)
				fmt.Fprintf(output, "    Result: %s\n", resultJSON)
			}

			a.history = append(a.history, openai.ToolMessage(tc.ID, resultJSON))
		}
	}

	return fmt.Errorf("max steps (%d) exceeded", a.maxSteps)
}

func (a *Agent) step(ctx context.Context) ([]openai.ChatCompletionMessageToolCallUnion, string, error) {
	params := openai.ChatCompletionNewParams{
		Model:    a.model,
		Messages: a.history,
	}

	if toolParams := a.registry.ToOpenAITools(); len(toolParams) > 0 {
		params.Tools = toolParams
	}

	resp, err := a.client.Chat.Completions.New(ctx, params)
	if err != nil {
		return nil, "", err
	}

	if len(resp.Choices) == 0 {
		return nil, "", fmt.Errorf("no choices in response")
	}

	choice := resp.Choices[0]
	return choice.Message.ToolCalls, choice.Message.Content, nil
}

func (a *Agent) RunStreaming(ctx context.Context, prompt string, output io.Writer) error {
	a.history = append(a.history, openai.UserMessage(prompt))

	for step := 0; step < a.maxSteps; step++ {
		toolCalls, content, err := a.stepStreaming(ctx, output)
		if err != nil {
			return fmt.Errorf("step %d: %w", step, err)
		}

		if len(toolCalls) == 0 {
			return nil
		}

		a.history = append(a.history, a.assistantMessageWithToolCalls(content, toolCalls))

		for _, tc := range toolCalls {
			fmt.Fprintf(output, "\n>>> Calling tool: %s\n", tc.Function.Name)
			fmt.Fprintf(output, "    Args: %s\n", tc.Function.Arguments)

			call := tools.ToolCall{
				ID:        tc.ID,
				Name:      tc.Function.Name,
				Arguments: json.RawMessage(tc.Function.Arguments),
			}
			result := a.registry.Execute(ctx, call)

			var resultJSON string
			if result.Error != "" {
				resultJSON = fmt.Sprintf(`{"error": %q}`, result.Error)
				fmt.Fprintf(output, "    Error: %s\n", result.Error)
			} else {
				b, _ := json.Marshal(result.Result)
				resultJSON = string(b)
				fmt.Fprintf(output, "    Result: %s\n", resultJSON)
			}

			a.history = append(a.history, openai.ToolMessage(tc.ID, resultJSON))
		}
	}

	return fmt.Errorf("max steps (%d) exceeded", a.maxSteps)
}

func (a *Agent) stepStreaming(ctx context.Context, output io.Writer) ([]openai.ChatCompletionMessageToolCallUnion, string, error) {
	params := openai.ChatCompletionNewParams{
		Model:    a.model,
		Messages: a.history,
	}

	toolParams := a.registry.ToOpenAITools()
	if len(toolParams) > 0 {
		params.Tools = toolParams
	}

	stream := a.client.Chat.Completions.NewStreaming(ctx, params)

	var content string
	toolCallsMap := make(map[int]*openai.ChatCompletionMessageToolCallUnion)

	for stream.Next() {
		event := stream.Current()
		if len(event.Choices) == 0 {
			continue
		}

		delta := event.Choices[0].Delta

		if delta.Content != "" {
			content += delta.Content
			fmt.Fprint(output, delta.Content)
		}

		for _, tc := range delta.ToolCalls {
			idx := int(tc.Index)
			existing, ok := toolCallsMap[idx]
			if !ok {
				toolCallsMap[idx] = &openai.ChatCompletionMessageToolCallUnion{
					ID:   tc.ID,
					Type: "function",
					Function: openai.ChatCompletionMessageFunctionToolCallFunction{
						Name:      tc.Function.Name,
						Arguments: tc.Function.Arguments,
					},
				}
			} else {
				if tc.ID != "" {
					existing.ID = tc.ID
				}
				if tc.Function.Name != "" {
					existing.Function.Name = tc.Function.Name
				}
				existing.Function.Arguments += tc.Function.Arguments
			}
		}
	}

	if err := stream.Err(); err != nil {
		return nil, "", err
	}

	var toolCalls []openai.ChatCompletionMessageToolCallUnion
	for i := 0; i < len(toolCallsMap); i++ {
		if tc, ok := toolCallsMap[i]; ok {
			toolCalls = append(toolCalls, *tc)
		}
	}

	return toolCalls, content, nil
}

func (a *Agent) assistantMessageWithToolCalls(content string, toolCalls []openai.ChatCompletionMessageToolCallUnion) openai.ChatCompletionMessageParamUnion {
	var assistant openai.ChatCompletionAssistantMessageParam
	if content != "" {
		assistant.Content.OfString = openai.String(content)
	}

	for _, tc := range toolCalls {
		assistant.ToolCalls = append(assistant.ToolCalls, openai.ChatCompletionMessageToolCallUnionParam{
			OfFunction: &openai.ChatCompletionMessageFunctionToolCallParam{
				ID: tc.ID,
				Function: openai.ChatCompletionMessageFunctionToolCallFunctionParam{
					Name:      tc.Function.Name,
					Arguments: tc.Function.Arguments,
				},
			},
		})
	}

	return openai.ChatCompletionMessageParamUnion{OfAssistant: &assistant}
}

func (a *Agent) ClearHistory() {
	a.history = make([]openai.ChatCompletionMessageParamUnion, 0)
}
