// Package config reads vein-api's settings from a YAML file and an env file,
// under the process environment.
//
// A YAML key is a path of names joined by ':', written flat or nested, so
//
//	vein:base_domain: example.com
//
// and
//
//	vein:
//	  base_domain: example.com
//
// both set the setting VEIN_BASE_DOMAIN. The setting's name is the path in
// upper case, with each ':', '-' and '.' made '_'. An env file line
// VEIN_BASE_DOMAIN=other.example.com overrides the YAML value, and the process
// environment overrides both. A value that is empty in the env file or the
// process environment counts as unset, as it does everywhere vein-api reads a
// setting, so it never hides a YAML value.
package config

import (
	"bufio"
	"bytes"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"strconv"
	"strings"

	"go.yaml.in/yaml/v3"
)

// Values maps a setting's name, such as VEIN_ADDR, to its value.
type Values map[string]string

// Getenv returns a function that looks a setting up in env first, as
// os.Getenv does, and in v when env has it empty or unset.
func (v Values) Getenv(env func(string) string) func(string) string {
	return func(name string) string {
		if s := env(name); s != "" {
			return s
		}
		return v[name]
	}
}

// Load reads the YAML file at yamlPath and the env file at envPath, either of
// which may be "", and returns their settings, the env file's overriding the
// YAML file's. A file that does not exist is an error only if required says
// so for it.
func Load(yamlPath string, yamlRequired bool, envPath string, envRequired bool) (Values, error) {
	v := Values{}
	if yamlPath != "" {
		data, err := readFile(yamlPath, yamlRequired)
		if err != nil {
			return nil, err
		}
		y, err := ParseYAML(data)
		if err != nil {
			return nil, fmt.Errorf("config %s: %w", yamlPath, err)
		}
		for k, s := range y {
			v[k] = s
		}
	}
	if envPath != "" {
		data, err := readFile(envPath, envRequired)
		if err != nil {
			return nil, err
		}
		e, err := ParseEnv(data)
		if err != nil {
			return nil, fmt.Errorf("env file %s: %w", envPath, err)
		}
		for k, s := range e {
			if s != "" {
				v[k] = s
			}
		}
	}
	return v, nil
}

// readFile returns the file's contents, or nil if it does not exist and is
// not required.
func readFile(path string, required bool) ([]byte, error) {
	data, err := os.ReadFile(path)
	if errors.Is(err, fs.ErrNotExist) && !required {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("read %s: %w", path, err)
	}
	return data, nil
}

// EnvName returns the setting's name for a YAML key path: "vein:line-push"
// gives "VEIN_LINE_PUSH".
func EnvName(path string) string {
	return strings.ToUpper(strings.NewReplacer(":", "_", "-", "_", ".", "_").Replace(path))
}

// ParseYAML returns the settings a YAML document holds. The document must be
// a mapping, or empty; nested mappings join their keys with ':'. Every value
// must be a scalar, kept as written, so 30s stays "30s" and 0 stays "0", or a
// list of scalars, joined with ',' as an env file would write it; a null
// value is left unset. Two keys naming one setting are an error.
func ParseYAML(data []byte) (Values, error) {
	var doc yaml.Node
	if err := yaml.Unmarshal(data, &doc); err != nil {
		return nil, err
	}
	v := Values{}
	if len(doc.Content) == 0 {
		return v, nil
	}
	root := doc.Content[0]
	if root.Kind != yaml.MappingNode {
		return nil, fmt.Errorf("line %d: the document must be a mapping of keys to values", root.Line)
	}
	from := map[string]string{}
	if err := flatten(root, "", v, from); err != nil {
		return nil, err
	}
	return v, nil
}

// flatten adds the settings in mapping m, whose keys extend prefix, to v.
// from records the key path each setting came from, to report a collision.
func flatten(m *yaml.Node, prefix string, v Values, from map[string]string) error {
	for i := 0; i+1 < len(m.Content); i += 2 {
		k, val := m.Content[i], m.Content[i+1]
		if k.Kind != yaml.ScalarNode || k.Value == "" {
			return fmt.Errorf("line %d: a key must be a non-empty name", k.Line)
		}
		path := k.Value
		if prefix != "" {
			path = prefix + ":" + k.Value
		}
		if val.Kind == yaml.AliasNode {
			val = val.Alias
		}
		value := val.Value
		switch val.Kind {
		case yaml.MappingNode:
			if err := flatten(val, path, v, from); err != nil {
				return err
			}
			continue
		case yaml.ScalarNode:
		case yaml.SequenceNode:
			var err error
			if value, err = joinList(val, path); err != nil {
				return err
			}
		default:
			return fmt.Errorf("line %d: %s must be a value or a list of values", val.Line, path)
		}
		name := EnvName(path)
		if prev, ok := from[name]; ok {
			return fmt.Errorf("line %d: %s and %s both set %s", k.Line, prev, path, name)
		}
		from[name] = path
		if val.Tag == "!!null" {
			continue
		}
		v[name] = value
	}
	return nil
}

// joinList returns list, the YAML list at path, as the comma-separated value
// an env file would hold. Each item must be a non-empty single value without
// a comma, so the value splits back into the same items.
func joinList(list *yaml.Node, path string) (string, error) {
	items := make([]string, 0, len(list.Content))
	for _, it := range list.Content {
		if it.Kind == yaml.AliasNode {
			it = it.Alias
		}
		if it.Kind != yaml.ScalarNode || it.Tag == "!!null" || it.Value == "" {
			return "", fmt.Errorf("line %d: each item of %s must be a single value", it.Line, path)
		}
		if strings.Contains(it.Value, ",") {
			return "", fmt.Errorf("line %d: an item of %s must not hold a comma", it.Line, path)
		}
		items = append(items, it.Value)
	}
	return strings.Join(items, ","), nil
}

// ParseEnv returns the settings an env file holds: NAME=value lines, as
// systemd's EnvironmentFile and docker's --env-file read them. Blank lines
// and lines starting with '#' are skipped, a leading "export " is allowed,
// and a value in single or double quotes loses its quotes, a double-quoted
// one its escapes too.
func ParseEnv(data []byte) (Values, error) {
	v := Values{}
	sc := bufio.NewScanner(bytes.NewReader(data))
	for n := 1; sc.Scan(); n++ {
		line := strings.TrimSpace(sc.Text())
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		line = strings.TrimPrefix(line, "export ")
		name, value, ok := strings.Cut(line, "=")
		name = strings.TrimSpace(name)
		if !ok || !validName(name) {
			return nil, fmt.Errorf("line %d: want NAME=value", n)
		}
		value = strings.TrimSpace(value)
		if len(value) >= 2 && value[0] == '\'' && value[len(value)-1] == '\'' {
			value = value[1 : len(value)-1]
		} else if len(value) >= 2 && value[0] == '"' && value[len(value)-1] == '"' {
			u, err := strconv.Unquote(value)
			if err != nil {
				// The line's value may be a secret, so it is not quoted.
				return nil, fmt.Errorf("line %d: %s has an invalid double-quoted value", n, name)
			}
			value = u
		}
		v[name] = value
	}
	if err := sc.Err(); err != nil {
		return nil, err
	}
	return v, nil
}

// validName reports whether s is an environment variable name: a letter or
// '_', then letters, digits and '_'.
func validName(s string) bool {
	if s == "" {
		return false
	}
	for i, r := range s {
		switch {
		case r == '_', r >= 'A' && r <= 'Z', r >= 'a' && r <= 'z':
		case r >= '0' && r <= '9' && i > 0:
		default:
			return false
		}
	}
	return true
}
