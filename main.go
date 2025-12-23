package main

import (
	"bufio"
	"context"
	"fmt"
	"os"

	"github.com/openai/openai-go/v3"
	"github.com/openai/openai-go/v3/option"
)

func main() {
	client := openai.NewClient(
		option.WithBaseURL("https://api.fireworks.ai/inference/v1"),
		option.WithAPIKey(os.Getenv("FIREWORKS_API_KEY")),
	)

	fmt.Println("Enter your message:")
	scanner := bufio.NewScanner(os.Stdin)

	for scanner.Scan() {
		content := scanner.Text()
		if content == "" {
			continue
		}

		stream := client.Chat.Completions.NewStreaming(context.Background(), openai.ChatCompletionNewParams{
			Model: "accounts/fireworks/models/deepseek-v3p2",
			Messages: []openai.ChatCompletionMessageParamUnion{
				openai.UserMessage(content),
			},
		})

		fmt.Print("Response: ")
		for stream.Next() {
			event := stream.Current()
			if len(event.Choices) > 0 {
				fmt.Print(event.Choices[0].Delta.Content)
			}
		}
		fmt.Println()

		if err := stream.Err(); err != nil {
			fmt.Println("Error:", err)
		}
	}

	if err := scanner.Err(); err != nil {
		fmt.Println("Scanner error:", err)
	}
}
