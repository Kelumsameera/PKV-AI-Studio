package project

import (
	"encoding/json"
	"fmt"
	"io"
	"strings"
)

const CurrentVersion = 1

type Project struct {
	SchemaVersion int       `json:"schemaVersion"`
	Name          string    `json:"name"`
	Timeline      *Timeline `json:"timeline,omitempty"`
}

func (p Project) Validate() error {
	if p.SchemaVersion != CurrentVersion {
		return fmt.Errorf("unsupported project schema version %d", p.SchemaVersion)
	}
	if strings.TrimSpace(p.Name) == "" {
		return fmt.Errorf("project name is required")
	}
	if p.Timeline != nil {
		return p.Timeline.validate()
	}
	return nil
}

func Decode(r io.Reader) (Project, error) {
	var p Project
	decoder := json.NewDecoder(r)
	if err := decoder.Decode(&p); err != nil {
		return Project{}, err
	}
	var trailing json.RawMessage
	if err := decoder.Decode(&trailing); err != io.EOF {
		if err == nil {
			return Project{}, fmt.Errorf("expected one JSON document")
		}
		return Project{}, err
	}
	return p, p.Validate()
}
