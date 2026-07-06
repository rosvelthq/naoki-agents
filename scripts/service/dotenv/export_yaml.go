package main

import (
	"bytes"
	"sort"
	"strings"

	"gopkg.in/yaml.v3"
)

func flatEnvToYAML(m map[string]string) (string, error) {
	root := nestFlatEnv(m)
	var buf bytes.Buffer
	enc := yaml.NewEncoder(&buf)
	enc.SetIndent(4)
	if err := enc.Encode(root); err != nil {
		return "", err
	}
	if err := enc.Close(); err != nil {
		return "", err
	}
	var b strings.Builder
	b.WriteString("# FORMAT: YAML\n")
	b.WriteString("# Canonical config — see .env.example.yaml\n\n")
	b.Write(buf.Bytes())
	return b.String(), nil
}

func nestFlatEnv(m map[string]string) map[string]interface{} {
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	root := make(map[string]interface{})
	for _, key := range keys {
		setNested(root, strings.Split(key, "__"), m[key])
	}
	return root
}

func setNested(node map[string]interface{}, parts []string, value string) {
	if len(parts) == 0 {
		return
	}
	if len(parts) == 1 {
		node[parts[0]] = value
		return
	}
	head := parts[0]
	child, ok := node[head].(map[string]interface{})
	if !ok {
		child = make(map[string]interface{})
		node[head] = child
	}
	setNested(child, parts[1:], value)
}
