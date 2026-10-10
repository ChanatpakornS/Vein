package main

// QA acceptance tests for VEIN-071 (AC-60, AC-62; Plan 6, Task 8 and D12):
// the pilot's outside monitor and its monthly availability. monitor.json is
// read as JSON with the standard library, and availability.sh and
// deploy-monitor.sh run with a stub aws first on PATH that records its
// arguments: no test reaches AWS or uses credentials.

import (
	"encoding/json"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"testing"
)

// qa071Monitor is monitor.json, read generically, and its raw text.
func qa071Monitor(t *testing.T) (map[string]any, string) {
	t.Helper()
	b, err := os.ReadFile(filepath.Join(deployDir, "aws", "monitor.json"))
	if err != nil {
		t.Fatal(err)
	}
	var doc map[string]any
	if err := json.Unmarshal(b, &doc); err != nil {
		t.Fatalf("monitor.json is not JSON: %v", err)
	}
	return doc, string(b)
}

// qa071Get walks doc along keys, each a map key.
func qa071Get(doc any, keys ...string) any {
	for _, k := range keys {
		m, ok := doc.(map[string]any)
		if !ok {
			return nil
		}
		doc = m[k]
	}
	return doc
}

func qa071Ref(name string) map[string]any { return map[string]any{"Ref": name} }

// AC-60: the outside check, its alarm and the alert email, setting by setting.
func TestAC60QA071TheMonitorWatchesFromOutside(t *testing.T) {
	doc, _ := qa071Monitor(t)
	res := func(name string) map[string]any { m, _ := qa071Get(doc, "Resources", name).(map[string]any); return m }

	t.Run("AC-60/the health check is HTTPS on 443 to /healthz of PilotHost, every 30 s, down after 3 failures", func(t *testing.T) {
		hc := res("PilotHealthCheck")
		if hc["Type"] != "AWS::Route53::HealthCheck" {
			t.Fatalf("PilotHealthCheck type = %v", hc["Type"])
		}
		cfg, _ := qa071Get(hc, "Properties", "HealthCheckConfig").(map[string]any)
		want := map[string]any{"Type": "HTTPS", "FullyQualifiedDomainName": qa071Ref("PilotHost"), "Port": float64(443),
			"ResourcePath": "/healthz", "EnableSNI": true, "RequestInterval": float64(30), "FailureThreshold": float64(3)}
		if !reflect.DeepEqual(cfg, want) {
			t.Errorf("HealthCheckConfig = %v, want %v", cfg, want)
		}
		// No IPAddress, so the check resolves the pilot's public name, as
		// a user would, rather than bypassing DNS.
		if _, ok := cfg["IPAddress"]; ok {
			t.Errorf("the health check pins an IPAddress")
		}
	})

	t.Run("AC-60/the alarm reads the check's own metric, its minimum each minute, below 1 for 2 minutes", func(t *testing.T) {
		p, _ := res("PilotDown")["Properties"].(map[string]any)
		if res("PilotDown")["Type"] != "AWS::CloudWatch::Alarm" {
			t.Fatalf("PilotDown type = %v", res("PilotDown")["Type"])
		}
		want := map[string]any{
			"Namespace": "AWS/Route53", "MetricName": "HealthCheckStatus", "Statistic": "Minimum",
			"Period": float64(60), "EvaluationPeriods": float64(2), "Threshold": float64(1),
			"ComparisonOperator": "LessThanThreshold",
			"Dimensions":         []any{map[string]any{"Name": "HealthCheckId", "Value": qa071Ref("PilotHealthCheck")}},
		}
		for k, v := range want {
			if !reflect.DeepEqual(p[k], v) {
				t.Errorf("PilotDown.%s = %v, want %v", k, p[k], v)
			}
		}
		if dtl, ok := p["DatapointsToAlarm"]; ok && dtl != float64(2) {
			t.Errorf("DatapointsToAlarm = %v loosens 2 of 2", dtl)
		}
	})

	t.Run("AC-60/missing data counts as down", func(t *testing.T) {
		if got := qa071Get(doc, "Resources", "PilotDown", "Properties", "TreatMissingData"); got != "breaching" {
			t.Errorf("TreatMissingData = %v, want breaching", got)
		}
	})

	t.Run("AC-60/the alarm notifies the Alerts topic on alarm and on recovery", func(t *testing.T) {
		p, _ := res("PilotDown")["Properties"].(map[string]any)
		topic := []any{qa071Ref("Alerts")}
		if !reflect.DeepEqual(p["AlarmActions"], topic) || !reflect.DeepEqual(p["OKActions"], topic) {
			t.Errorf("AlarmActions = %v, OKActions = %v, want both %v", p["AlarmActions"], p["OKActions"], topic)
		}
		if p["ActionsEnabled"] == false {
			t.Errorf("ActionsEnabled is false")
		}
		if res("Alerts")["Type"] != "AWS::SNS::Topic" {
			t.Errorf("Alerts type = %v", res("Alerts")["Type"])
		}
	})

	t.Run("AC-60/the topic emails AlertEmail, which has no default", func(t *testing.T) {
		sub := res("AlertEmailSubscription")
		p, _ := sub["Properties"].(map[string]any)
		if sub["Type"] != "AWS::SNS::Subscription" || p["Protocol"] != "email" ||
			!reflect.DeepEqual(p["TopicArn"], qa071Ref("Alerts")) || !reflect.DeepEqual(p["Endpoint"], qa071Ref("AlertEmail")) {
			t.Errorf("AlertEmailSubscription = %v", sub)
		}
		param, _ := qa071Get(doc, "Parameters", "AlertEmail").(map[string]any)
		if param == nil {
			t.Fatal("no AlertEmail parameter")
		}
		if d, ok := param["Default"]; ok {
			t.Errorf("AlertEmail has the default %v", d)
		}
		if param["Type"] != "String" {
			t.Errorf("AlertEmail type = %v", param["Type"])
		}
	})

	t.Run("AC-60/the stack outputs HealthCheckId, the check, for availability.sh", func(t *testing.T) {
		if got := qa071Get(doc, "Outputs", "HealthCheckId", "Value"); !reflect.DeepEqual(got, qa071Ref("PilotHealthCheck")) {
			t.Errorf("Outputs.HealthCheckId = %v", got)
		}
	})
}

// D12: the monthly AWS budget, US$60 by default, emailing at 80% actual and
// at 100% forecast.
func TestAC60QA071TheMonthlyBudget(t *testing.T) {
	doc, _ := qa071Monitor(t)
	t.Run("AC-60/D12 MonthlyBudgetUSD is a number defaulting to 60", func(t *testing.T) {
		p, _ := qa071Get(doc, "Parameters", "MonthlyBudgetUSD").(map[string]any)
		if p["Type"] != "Number" || p["Default"] != float64(60) {
			t.Errorf("MonthlyBudgetUSD = %v, want Number, Default 60", p)
		}
	})
	t.Run("AC-60/D12 the budget is a monthly cost budget of MonthlyBudgetUSD in USD", func(t *testing.T) {
		if typ := qa071Get(doc, "Resources", "MonthlyBudget", "Type"); typ != "AWS::Budgets::Budget" {
			t.Fatalf("MonthlyBudget type = %v", typ)
		}
		b, _ := qa071Get(doc, "Resources", "MonthlyBudget", "Properties", "Budget").(map[string]any)
		if b["BudgetType"] != "COST" || b["TimeUnit"] != "MONTHLY" ||
			!reflect.DeepEqual(b["BudgetLimit"], map[string]any{"Amount": qa071Ref("MonthlyBudgetUSD"), "Unit": "USD"}) {
			t.Errorf("Budget = %v", b)
		}
	})
	t.Run("AC-60/D12 it emails AlertEmail at 80% actual and at 100% forecast, and nothing else", func(t *testing.T) {
		ns, _ := qa071Get(doc, "Resources", "MonthlyBudget", "Properties", "NotificationsWithSubscribers").([]any)
		subs := []any{map[string]any{"SubscriptionType": "EMAIL", "Address": qa071Ref("AlertEmail")}}
		want := []any{
			map[string]any{"Notification": map[string]any{"NotificationType": "ACTUAL", "ComparisonOperator": "GREATER_THAN",
				"Threshold": float64(80), "ThresholdType": "PERCENTAGE"}, "Subscribers": subs},
			map[string]any{"Notification": map[string]any{"NotificationType": "FORECASTED", "ComparisonOperator": "GREATER_THAN",
				"Threshold": float64(100), "ThresholdType": "PERCENTAGE"}, "Subscribers": subs},
		}
		if !reflect.DeepEqual(ns, want) {
			t.Errorf("NotificationsWithSubscribers = %v\nwant %v", ns, want)
		}
	})
}

// AC-62: the monitor is pinned to us-east-1 and says so, holds exactly the
// reviewed resources, and carries no secret or address of its own.
func TestAC62QA071TheMonitorIsPinnedAndHoldsNothing(t *testing.T) {
	doc, raw := qa071Monitor(t)
	t.Run("AC-62/the rule refuses any region but us-east-1, and says why", func(t *testing.T) {
		as, _ := qa071Get(doc, "Rules", "OnlyInUSEast1", "Assertions").([]any)
		if len(as) != 1 {
			t.Fatalf("OnlyInUSEast1 has %d assertions", len(as))
		}
		a, _ := as[0].(map[string]any)
		want := map[string]any{"Fn::Equals": []any{qa071Ref("AWS::Region"), "us-east-1"}}
		if !reflect.DeepEqual(a["Assert"], want) {
			t.Errorf("Assert = %v", a["Assert"])
		}
		if d, _ := a["AssertDescription"].(string); !strings.Contains(d, "us-east-1") {
			t.Errorf("AssertDescription %q does not state the region", d)
		}
		if rules, _ := doc["Rules"].(map[string]any); len(rules) != 1 {
			t.Errorf("Rules = %v, want only OnlyInUSEast1", rules)
		}
	})
	t.Run("AC-62/the template states us-east-1 and names no other region", func(t *testing.T) {
		if d, _ := doc["Description"].(string); !strings.Contains(d, "us-east-1") || !strings.Contains(d, "AC-62") {
			t.Errorf("Description %q does not state us-east-1 and AC-62", d)
		}
		for _, r := range awsRegion.FindAllString(raw, -1) {
			if r != "us-east-1" {
				t.Errorf("monitor.json names the region %s", r)
			}
		}
	})
	t.Run("AC-62/the monitor holds exactly the five reviewed resources", func(t *testing.T) {
		got := map[string]string{}
		rs, _ := doc["Resources"].(map[string]any)
		for name := range rs {
			got[name], _ = qa071Get(rs, name, "Type").(string)
		}
		want := map[string]string{"Alerts": "AWS::SNS::Topic", "AlertEmailSubscription": "AWS::SNS::Subscription",
			"PilotHealthCheck": "AWS::Route53::HealthCheck", "PilotDown": "AWS::CloudWatch::Alarm",
			"MonthlyBudget": "AWS::Budgets::Budget"}
		if !reflect.DeepEqual(got, want) {
			t.Errorf("resources = %v, want %v", got, want)
		}
	})
	t.Run("AC-62/the check does not read the response body", func(t *testing.T) {
		cfg, _ := qa071Get(doc, "Resources", "PilotHealthCheck", "Properties", "HealthCheckConfig").(map[string]any)
		if typ, _ := cfg["Type"].(string); cfg["SearchString"] != nil || strings.Contains(typ, "STR_MATCH") {
			t.Errorf("the health check matches the body: %v", cfg)
		}
	})
	t.Run("AC-62/no secret, key, address or organisation is written into the template", func(t *testing.T) {
		cred := regexp.MustCompile(`AKIA[0-9A-Z]{16}|ASIA[0-9A-Z]{16}|-----BEGIN|(?i)aws_secret_access_key|aws_access_key_id|aws_session_token|\{\{resolve:`)
		if m := cred.FindAllString(raw, -1); len(m) > 0 {
			t.Errorf("monitor.json holds credential material: %q", m)
		}
		if m := regexp.MustCompile(`[A-Za-z0-9._%+-]+@[A-Za-z0-9-]+\.[A-Za-z.]+`).FindAllString(raw, -1); len(m) > 0 {
			t.Errorf("monitor.json holds an email address: %q", m)
		}
		params, _ := doc["Parameters"].(map[string]any)
		for name, p := range params {
			if regexp.MustCompile(`(?i)password|secret|token|key`).MatchString(name) {
				t.Errorf("parameter %s looks like a secret", name)
			}
			if _, ok := qa071Get(p, "Default").(string); ok {
				t.Errorf("parameter %s has a literal string default", name)
			}
		}
		if qa071Get(params, "PilotHost", "Default") != nil {
			t.Errorf("PilotHost has a default, naming an organisation")
		}
	})
	t.Run("AC-62/the scripts are executable in git", func(t *testing.T) {
		for _, name := range []string{"availability.sh", "deploy-monitor.sh"} {
			fi, err := os.Stat(filepath.Join(deployDir, "aws", name))
			if err != nil {
				t.Fatal(err)
			}
			if fi.Mode().Perm()&0o111 == 0 {
				t.Errorf("%s is not executable: %v", name, fi.Mode())
			}
		}
	})
}

// qa071Stub puts an aws stub first on PATH. It appends each call's
// arguments, one a line followed by "--", to the file it returns, prints
// out, and exits with code.
func qa071Stub(t *testing.T, out string, code int) (calls string) {
	t.Helper()
	dir := t.TempDir()
	calls = filepath.Join(dir, "calls")
	if err := os.WriteFile(filepath.Join(dir, "out"), []byte(out), 0o600); err != nil {
		t.Fatal(err)
	}
	stub := "#!/bin/sh\nprintf '%s\\n' \"$@\" -- >> " + calls + "\ncat " + filepath.Join(dir, "out") +
		"\nexit " + strconv.Itoa(code) + "\n"
	if err := os.WriteFile(filepath.Join(dir, "aws"), []byte(stub), 0o700); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", dir+string(os.PathListSeparator)+os.Getenv("PATH"))
	return calls
}

// qa071Calls reads the stub's calls, each as its argument list.
func qa071Calls(t *testing.T, calls string) [][]string {
	t.Helper()
	b, err := os.ReadFile(calls)
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	if err != nil {
		t.Fatal(err)
	}
	var all [][]string
	var cur []string
	for line := range strings.Lines(string(b)) {
		line = strings.TrimSuffix(line, "\n")
		if line == "--" {
			all = append(all, cur)
			cur = nil
			continue
		}
		cur = append(cur, line)
	}
	return all
}

// qa071Values is n values of v, tab-separated, then extra, as aws prints
// --output text.
func qa071Values(n int, v string, extra ...string) string {
	vals := make([]string, 0, n+len(extra))
	for range n {
		vals = append(vals, v)
	}
	return strings.Join(append(vals, extra...), "\t") + "\n"
}

// qa071Run runs availability.sh and returns its stdout, stderr and exit code.
func qa071Run(t *testing.T, env []string, args ...string) (string, string, int) {
	t.Helper()
	cmd := exec.Command(filepath.Join(deployDir, "aws", "availability.sh"), args...)
	if env != nil {
		cmd.Env = append(os.Environ(), env...)
	}
	var stdout, stderr strings.Builder
	cmd.Stdout, cmd.Stderr = &stdout, &stderr
	err := cmd.Run()
	code := 0
	var exit *exec.ExitError
	if errors.As(err, &exit) {
		code = exit.ExitCode()
	} else if err != nil {
		t.Fatalf("availability.sh: %v", err)
	}
	return stdout.String(), stderr.String(), code
}

// AC-60: the monthly figure, over the month in Bangkok time, an hour not
// measured counted as down, against 99.5%.
func TestAC60QA071TheMonthlyAvailability(t *testing.T) {
	for _, tc := range []struct {
		name, month, out, want string
		code                   int
		start, end             string
	}{
		{"a full January, every hour up", "2027-01", qa071Values(744, "1.0"),
			"2027-01: 100.00% available over 744 hours (744 measured); target 99.50%", 0,
			"2027-01-01T00:00:00+07:00", "2027-02-01T00:00:00+07:00"},
		{"a September with a 3-hour outage, still within target", "2026-09", qa071Values(717, "1.0", "0.0", "0.0", "0.0"),
			"2026-09: 99.58% available over 720 hours (720 measured); target 99.50%", 0,
			"2026-09-01T00:00:00+07:00", "2026-10-01T00:00:00+07:00"},
		{"an October with a 4-hour outage, under target", "2026-10", qa071Values(740, "1", "0", "0", "0", "0"),
			"2026-10: 99.46% available over 744 hours (744 measured); target 99.50%", 1,
			"2026-10-01T00:00:00+07:00", "2026-11-01T00:00:00+07:00"},
		{"a March missing 4 datapoints, counted down", "2027-03", qa071Values(740, "1.0"),
			"2027-03: 99.46% available over 744 hours (740 measured); target 99.50%", 1,
			"2027-03-01T00:00:00+07:00", "2027-04-01T00:00:00+07:00"},
		{"a month whose datapoints include None, which is not measured", "2026-11", qa071Values(719, "1.0", "None"),
			"2026-11: 99.86% available over 720 hours (719 measured); target 99.50%", 0,
			"2026-11-01T00:00:00+07:00", "2026-12-01T00:00:00+07:00"},
		{"an empty answer is 0%, under target", "2027-04", "",
			"2027-04: 0.00% available over 720 hours (0 measured); target 99.50%", 1,
			"2027-04-01T00:00:00+07:00", "2027-05-01T00:00:00+07:00"},
		{"February 2028, a leap year, has 696 hours", "2028-02", qa071Values(693, "1.0"),
			"2028-02: 99.57% available over 696 hours (693 measured); target 99.50%", 0,
			"2028-02-01T00:00:00+07:00", "2028-03-01T00:00:00+07:00"},
		{"February 2000, a leap year by 400, has 696 hours", "2000-02", qa071Values(696, "1.0"),
			"2000-02: 100.00% available over 696 hours (696 measured); target 99.50%", 0,
			"2000-02-01T00:00:00+07:00", "2000-03-01T00:00:00+07:00"},
		{"February 2100, not a leap year, has 672 hours", "2100-02", qa071Values(672, "1.0"),
			"2100-02: 100.00% available over 672 hours (672 measured); target 99.50%", 0,
			"2100-02-01T00:00:00+07:00", "2100-03-01T00:00:00+07:00"},
		{"December runs to 1 January of the next year", "2027-12", qa071Values(744, "1.0"),
			"2027-12: 100.00% available over 744 hours (744 measured); target 99.50%", 0,
			"2027-12-01T00:00:00+07:00", "2028-01-01T00:00:00+07:00"},
		{"99.51% meets the target", "2026-12", qa071Values(740, "1.0", "0.35"),
			"2026-12: 99.51% available over 744 hours (741 measured); target 99.50%", 0,
			"2026-12-01T00:00:00+07:00", "2027-01-01T00:00:00+07:00"},
		// Observed, not defined by the plan: the figure is rounded to 2
		// places for printing but compared unrounded, so 99.496% prints
		// 99.50% and still exits 1. The figure never flatters.
		{"99.496% prints 99.50% but exits 1 (observed)", "2026-12", qa071Values(740, "1.0", "0.25"),
			"2026-12: 99.50% available over 744 hours (741 measured); target 99.50%", 1,
			"2026-12-01T00:00:00+07:00", "2027-01-01T00:00:00+07:00"},
	} {
		t.Run("AC-60/"+tc.name, func(t *testing.T) {
			calls := qa071Stub(t, tc.out, 0)
			out, _, code := qa071Run(t, nil, tc.month, "hc-qa-071")
			if got := strings.TrimSpace(out); got != tc.want || code != tc.code {
				t.Errorf("availability.sh %s = %q, exit %d; want %q, exit %d", tc.month, got, code, tc.want, tc.code)
			}
			want := [][]string{{"cloudwatch", "get-metric-statistics", "--region", "us-east-1", "--namespace", "AWS/Route53",
				"--metric-name", "HealthCheckStatus", "--dimensions", "Name=HealthCheckId,Value=hc-qa-071",
				"--start-time", tc.start, "--end-time", tc.end, "--period", "3600", "--statistics", "Average",
				"--query", "Datapoints[].Average", "--output", "text"}}
			if got := qa071Calls(t, calls); !reflect.DeepEqual(got, want) {
				t.Errorf("aws was run as\n%q\nwant\n%q", got, want)
			}
		})
	}

	t.Run("AC-60/the month's boundaries are Bangkok's whatever the operator's TZ", func(t *testing.T) {
		for _, tz := range []string{"UTC", "America/Los_Angeles", "Pacific/Kiritimati"} {
			calls := qa071Stub(t, qa071Values(720, "1.0"), 0)
			out, _, code := qa071Run(t, []string{"TZ=" + tz}, "2026-11", "hc-qa-071")
			if code != 0 || !strings.HasPrefix(out, "2026-11: 100.00%") {
				t.Errorf("TZ=%s: %q, exit %d", tz, out, code)
			}
			got := qa071Calls(t, calls)
			if len(got) != 1 || !slices.Contains(got[0], "2026-11-01T00:00:00+07:00") || !slices.Contains(got[0], "2026-12-01T00:00:00+07:00") {
				t.Errorf("TZ=%s: aws was run as %q", tz, got)
			}
		}
	})

	t.Run("AC-60/more datapoints than hours (observed)", func(t *testing.T) {
		// Not defined by the plan: more datapoints than hours. Reported only.
		qa071Stub(t, qa071Values(721, "1.0"), 0)
		out, _, code := qa071Run(t, nil, "2026-11", "hc-qa-071")
		t.Logf("observed: 721 datapoints in a 720-hour month print %q and exit %d", strings.TrimSpace(out), code)
	})
}

// AC-60: a wrong month is refused with exit 2, before AWS is asked; a
// failed read prints no figure.
func TestAC60QA071TheMonthlyAvailabilityRefuses(t *testing.T) {
	t.Run("AC-60/a malformed month or argument list exits 2 and asks nothing of aws", func(t *testing.T) {
		for _, args := range [][]string{
			{"2026-13", "hc"}, {"2026-00", "hc"}, {"2026-1", "hc"}, {"26-11", "hc"}, {"2026-11-01", "hc"},
			{"2026/11", "hc"}, {"2026-1a", "hc"}, {"", "hc"}, {"November", "hc"}, {"2026-11"}, {"2026-11", "hc", "extra"}, {},
		} {
			calls := qa071Stub(t, qa071Values(720, "1.0"), 0)
			out, stderr, code := qa071Run(t, nil, args...)
			if code != 2 || out != "" || !strings.Contains(stderr, "usage:") {
				t.Errorf("availability.sh %q = %q (stderr %q), exit %d; want no figure, a usage line, exit 2", args, out, stderr, code)
			}
			if got := qa071Calls(t, calls); got != nil {
				t.Errorf("availability.sh %q ran aws: %q", args, got)
			}
		}
	})
	t.Run("AC-60/a failing aws prints no figure and fails", func(t *testing.T) {
		for _, out := range []string{"", qa071Values(720, "1.0")} {
			qa071Stub(t, out, 255)
			stdout, _, code := qa071Run(t, nil, "2026-11", "hc-qa-071")
			if code == 0 || stdout != "" {
				t.Errorf("aws exiting 255 after printing %d bytes: stdout %q, exit %d; want nothing and a failure", len(out), stdout, code)
			}
			t.Logf("observed: aws exit 255 gives availability.sh exit %d", code)
		}
	})
}

// AC-62: deploy-monitor.sh applies only vein-pilot-monitor, from
// monitor.json beside it, in us-east-1.
func TestAC62QA071DeployMonitor(t *testing.T) {
	script, err := filepath.Abs(filepath.Join(deployDir, "aws", "deploy-monitor.sh"))
	if err != nil {
		t.Fatal(err)
	}
	t.Run("AC-62/with no parameters it passes no overrides, from any directory", func(t *testing.T) {
		calls := qa071Stub(t, "", 0)
		cmd := exec.Command(script)
		cmd.Dir = t.TempDir()
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("deploy-monitor.sh: %v\n%s", err, out)
		}
		want := [][]string{
			{"cloudformation", "deploy", "--region", "us-east-1", "--stack-name", "vein-pilot-monitor", "--template-file", "monitor.json",
				"--no-fail-on-empty-changeset"},
			{"cloudformation", "describe-stacks", "--region", "us-east-1", "--stack-name", "vein-pilot-monitor",
				"--query", "Stacks[0].Outputs", "--output", "table"},
		}
		if got := qa071Calls(t, calls); !reflect.DeepEqual(got, want) {
			t.Errorf("aws was run as\n%q\nwant\n%q", got, want)
		}
	})
	t.Run("AC-62/monitor.json is found beside the script", func(t *testing.T) {
		dir := t.TempDir()
		stub := "#!/bin/sh\n[ \"$2\" = deploy ] || exit 0\ntest -f monitor.json || { echo 'no monitor.json in '\"$PWD\" >&2; exit 3; }\n"
		if err := os.WriteFile(filepath.Join(dir, "aws"), []byte(stub), 0o700); err != nil {
			t.Fatal(err)
		}
		t.Setenv("PATH", dir+string(os.PathListSeparator)+os.Getenv("PATH"))
		cmd := exec.Command(script, "PilotHost=wattana.vein.example", "AlertEmail=ops@vein.example", "MonthlyBudgetUSD=60")
		cmd.Dir = t.TempDir()
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Errorf("deploy-monitor.sh: %v\n%s", err, out)
		}
	})
	t.Run("AC-62/a failed deploy stops before describe-stacks and fails", func(t *testing.T) {
		calls := qa071Stub(t, "", 1)
		err := exec.Command(script, "PilotHost=wattana.vein.example", "AlertEmail=ops@vein.example").Run()
		if err == nil {
			t.Errorf("deploy-monitor.sh succeeded although aws failed")
		}
		if got := qa071Calls(t, calls); len(got) != 1 || got[0][1] != "deploy" {
			t.Errorf("aws was run as %q, want only the deploy", got)
		}
	})
}
