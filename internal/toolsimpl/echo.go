// Package toolsimpl
package toolsimpl

import (
	"context"
	"encoding/json"

	"cmck/internal/tools"
)

type EchoTool struct{}

func NewEchoTool() *EchoTool {
	return &EchoTool{}
}

func (t *EchoTool) Spec() tools.ToolSpec {
	return tools.ToolSpec{
		Name:        "echo",
		Description: "Echoes back the provided message. Useful for testing.",
		Parameters: map[string]any{
			"type": "object",
			"properties": map[string]any{
				"message": map[string]any{
					"type":        "string",
					"description": "The message to echo back",
				},
			},
			"required": []string{"message"},
		},
	}
}

type echoArgs struct {
	Message string `json:"message"`
}

func (t *EchoTool) Call(ctx context.Context, args json.RawMessage) (any, error) {
	var a echoArgs
	if err := json.Unmarshal(args, &a); err != nil {
		return nil, err
	}
	return map[string]string{"echoed": a.Message}, nil
}
