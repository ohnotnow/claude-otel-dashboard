package main

import (
	"strings"
	"testing"
)

func TestHistoryLimits(t *testing.T) {
	noEnv := func(string) string { return "" }

	opts, err := parseOptions(nil, noEnv)
	if err != nil || opts.keepDays != 7 || opts.maxMB != 500 {
		t.Errorf("got %d days, %d MB and error %v by default", opts.keepDays, opts.maxMB, err)
	}
	opts, err = parseOptions([]string{"--keep-days", "30", "--max-mb", "100"}, noEnv)
	if err != nil || opts.keepDays != 30 || opts.maxMB != 100 {
		t.Errorf("got %d days, %d MB and error %v", opts.keepDays, opts.maxMB, err)
	}

	for _, args := range [][]string{{"--keep-days", "0"}, {"--keep-days", "99999999"}, {"--max-mb", "0"}, {"--max-mb", "-5"}} {
		if _, err := parseOptions(args, noEnv); err == nil {
			t.Errorf("%v should be refused", args)
		}
	}
}

func TestUpdateCheckDays(t *testing.T) {
	for value, want := range map[string]int{"": 7, "0": 0, "30": 30, "-1": -1, "366": -1} {
		args := []string{}
		if value != "" {
			args = []string{"--update-check-days", value}
		}

		opts, err := parseOptions(args, func(string) string { return "" })
		if want == -1 {
			if err == nil {
				t.Errorf("%q should be refused", value)
			}
			continue
		}
		if err != nil || opts.checkDays != want {
			t.Errorf("%q: got %d and error %v, want %d", value, opts.checkDays, err, want)
		}
	}
}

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
