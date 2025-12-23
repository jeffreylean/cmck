package main

import (
	"bufio"
	"context"
	"fmt"
	"os"

	"cmck/internal/agent"
	"cmck/internal/tools"
	"cmck/internal/toolsimpl"
)

func main() {
	registry := tools.NewRegistry()
	registry.Register(toolsimpl.NewEchoTool())

	a := agent.New(agent.Config{}, registry)

	fmt.Println("Agent ready. Enter your message:")
	scanner := bufio.NewScanner(os.Stdin)

	for scanner.Scan() {
		input := scanner.Text()
		if input == "" {
			continue
		}
		if input == "exit" || input == "quit" {
			break
		}
		if input == "clear" {
			a.ClearHistory()
			fmt.Println("History cleared.")
			continue
		}

		if err := a.RunStreaming(context.Background(), input, os.Stdout); err != nil {
			fmt.Fprintf(os.Stderr, "\nError: %v\n", err)
		}
		fmt.Println()
	}

	if err := scanner.Err(); err != nil {
		fmt.Fprintf(os.Stderr, "Scanner error: %v\n", err)
	}
}
