package ui

import (
	"strings"

	"go.yaml.in/yaml/v3"
)

// openAPITitle is an OpenAPI document's info.title (JSON is YAML).
func openAPITitle(data []byte) string {
	var doc struct {
		Info struct {
			Title string `yaml:"title"`
		} `yaml:"info"`
	}
	if err := yaml.Unmarshal(data, &doc); err != nil {
		return ""
	}
	return strings.TrimSpace(doc.Info.Title)
}
