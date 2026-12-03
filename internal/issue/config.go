package issue

import "go.yaml.in/yaml/v3"

// Config is the recognised content of .issues/config.yml (FMT-24).
type Config struct {
	DefaultBranch string // `default_branch`, see ST-1
	BranchPrefix  string // `branch_prefix`, see START-3
}

// ParseConfig reads the recognised keys as scalar text (FMT-7). Unknown keys,
// non-scalar values and a file that is not a mapping give defaults; use
// ValidateConfig to report such a file (VAL-7).
func ParseConfig(data []byte) Config {
	var doc yaml.Node
	var c Config
	if yaml.Unmarshal(data, &doc) != nil || len(doc.Content) == 0 || doc.Content[0].Kind != yaml.MappingNode {
		return c
	}
	m := doc.Content[0].Content
	for i := 0; i+1 < len(m); i += 2 {
		if m[i+1].Kind != yaml.ScalarNode {
			continue
		}
		switch m[i].Value {
		case "default_branch":
			c.DefaultBranch = m[i+1].Value
		case "branch_prefix":
			c.BranchPrefix = m[i+1].Value
		}
	}
	return c
}
