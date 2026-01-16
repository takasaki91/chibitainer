package main

import (
	"fmt"
	"os"
	"os/exec"
)

func main() {
	if err := runMain(); err != nil {
		fmt.Fprintf(os.Stderr, "Error: %v\n", err)
		os.Exit(1)
	}
}

func runMain() error {
	if len(os.Args) < 2 {
		return fmt.Errorf("Usage: go run main.go <command> [args...]\n")
	}

	command := os.Args[1]
	args := os.Args[2:]

	fmt.Printf("[chibitainer] executing: %s %v\n", command, args)

	cmd := exec.Command(command, args...)

	cmd.Stdin = os.Stdin
	cmd.Stdout = os.Stdout
	cmd.Stderr = os.Stderr

	if err := cmd.Run(); err != nil {
		return fmt.Errorf("Error: %w", err)
	}

	fmt.Println("[chibitainer] Command finished successfully")
	return nil
}
