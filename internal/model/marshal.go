package model

import (
	"bytes"
	"fmt"
	"sort"
	"strconv"

	"gopkg.in/yaml.v3"
)

// Marshal renders FileGroups in the exact style the Python app and
// PowerShell scripts wrote: "default" first (plain), then numeric
// section keys in order (single-quoted), two-space indent, sequences
// dash-aligned with their key.
func (fg *FileGroups) Marshal() ([]byte, error) {
	root := &yaml.Node{Kind: yaml.DocumentNode}
	top := &yaml.Node{Kind: yaml.MappingNode}
	root.Content = []*yaml.Node{top}

	topKey := scalar("file_groups", 0)
	sections := &yaml.Node{Kind: yaml.MappingNode}
	top.Content = append(top.Content, topKey, sections)

	if d := fg.Groups["default"]; d != nil {
		sections.Content = append(sections.Content, scalar("default", 0), sectionNode(d))
	}
	for i := 1; ; i++ {
		k := strconv.Itoa(i)
		s, ok := fg.Groups[k]
		if !ok {
			break
		}
		sections.Content = append(sections.Content, scalar(k, yaml.SingleQuotedStyle), sectionNode(s))
	}
	// Any non-numeric leftover keys, sorted, for round-trip safety.
	var rest []string
	for k := range fg.Groups {
		if k == "default" {
			continue
		}
		if _, err := strconv.Atoi(k); err != nil {
			rest = append(rest, k)
		}
	}
	sort.Strings(rest)
	for _, k := range rest {
		sections.Content = append(sections.Content, scalar(k, yaml.SingleQuotedStyle), sectionNode(fg.Groups[k]))
	}

	var buf bytes.Buffer
	enc := yaml.NewEncoder(&buf)
	enc.SetIndent(2)
	if err := enc.Encode(root); err != nil {
		return nil, err
	}
	enc.Close()
	return buf.Bytes(), nil
}

func sectionNode(s *Section) *yaml.Node {
	n := &yaml.Node{Kind: yaml.MappingNode}
	n.Content = append(n.Content,
		scalar("header", 0), scalar(s.Header, 0),
	)
	files := &yaml.Node{Kind: yaml.SequenceNode}
	for _, f := range s.Files {
		files.Content = append(files.Content, scalar(f, 0))
	}
	n.Content = append(n.Content, scalar("files", 0), files)
	return n
}

func scalar(v string, style yaml.Style) *yaml.Node {
	return &yaml.Node{Kind: yaml.ScalarNode, Value: v, Style: style}
}

var _ = fmt.Sprintf
