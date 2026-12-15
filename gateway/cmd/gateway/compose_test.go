package main

import (
	"os"
	"strings"
	"testing"
)

// G3 (plans/log-ids-localhost.md): compose publishes every port on 127.0.0.1 only.
// No YAML library: a line scan of each ports: list is enough for this file.

func TestComposePortsLocalOnly(t *testing.T) {
	b, err := os.ReadFile("../../../deploy/compose.yaml")
	if err != nil {
		t.Fatal(err)
	}
	var ports []string
	inPorts := false
	for _, line := range strings.Split(string(b), "\n") {
		trimmed := strings.TrimSpace(line)
		if trimmed == "ports:" {
			inPorts = true
			continue
		}
		if !inPorts {
			continue
		}
		if !strings.HasPrefix(trimmed, "- ") {
			inPorts = false
			continue
		}
		item := strings.TrimSpace(strings.TrimPrefix(trimmed, "- "))
		if i := strings.Index(item, "#"); i >= 0 {
			item = strings.TrimSpace(item[:i])
		}
		ports = append(ports, strings.Trim(item, `"'`))
	}
	if len(ports) == 0 {
		t.Fatal("no ports found in deploy/compose.yaml")
	}
	for _, p := range ports {
		if !strings.HasPrefix(p, "127.0.0.1:") {
			t.Errorf("published port %q is not bound to 127.0.0.1", p)
		}
	}
}
