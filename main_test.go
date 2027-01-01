package main

import (
	"strings"
	"testing"
)

func TestPort(t *testing.T) {
	for _, test := range []struct {
		name  string
		args  []string
		env   string
		port  int
		error string
	}{
		{name: "default", port: 1701},
		{name: "environment", env: "1702", port: 1702},
		{name: "flag", args: []string{"--port", "1703"}, port: 1703},
		{name: "flag beats environment", args: []string{"--port=1703"}, env: "1702", port: 1703},
		{name: "environment isn't a number", env: "warp", error: portEnv},
		{name: "flag isn't a number", args: []string{"--port", "warp"}, error: "invalid value"},
		{name: "too big", args: []string{"--port", "70000"}, error: "isn't a port number"},
		{name: "stray argument", args: []string{"1703"}, error: "unexpected argument"},
	} {
		t.Run(test.name, func(t *testing.T) {
			opts, err := parseOptions(test.args, func(name string) string {
				if name == portEnv {
					return test.env
				}
				return ""
			})

			if test.error != "" {
				if err == nil || !strings.Contains(err.Error(), test.error) {
					t.Errorf("got error %v, want one about %q", err, test.error)
				}
				return
			}
			if err != nil || opts.port != test.port {
				t.Errorf("got port %d and error %v, want %d", opts.port, err, test.port)
			}
		})
	}
}
