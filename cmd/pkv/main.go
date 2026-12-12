package main

import (
	"encoding/json"
	"fmt"
	"io"
	"os"

	"pkv-ai-studio/internal/project"
)

const usage = "usage: pkv project new <name> | pkv project validate <file>"

func run(args []string, output io.Writer) error {
	if len(args) != 3 || args[0] != "project" {
		return fmt.Errorf("%s", usage)
	}
	switch args[1] {
	case "new":
		p := project.Project{SchemaVersion: project.CurrentVersion, Name: args[2]}
		if err := p.Validate(); err != nil {
			return err
		}
		encoder := json.NewEncoder(output)
		encoder.SetIndent("", "  ")
		return encoder.Encode(p)
	case "validate":
		file, err := os.Open(args[2])
		if err != nil {
			return err
		}
		defer file.Close()
		if _, err := project.Decode(file); err != nil {
			return err
		}
		_, err = fmt.Fprintln(output, "Project is valid.")
		return err
	default:
		return fmt.Errorf("%s", usage)
	}
}

func main() {
	if err := run(os.Args[1:], os.Stdout); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}
