package main

import (
	"encoding/json"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"regexp"
	"slices"
	"strings"
	"testing"
)

// monitorTypes are the resource types the monitoring stack may hold, which
// is outside Thailand: none of them keeps an organisation's data.
var monitorTypes = []string{"AWS::Route53::HealthCheck", "AWS::CloudWatch::Alarm", "AWS::SNS::Topic",
	"AWS::SNS::Subscription", "AWS::Budgets::Budget"}

// AC-60: Vein is watched from outside its region, by its own /healthz over
// HTTPS, and whoever runs it is emailed within minutes of it failing.
func TestAC60TheServiceIsWatchedFromOutside(t *testing.T) {
	tpl, _ := readTemplate(t, "monitor.json")
	check := tpl.Resources["PilotHealthCheck"]
	t.Run("AC-60/the health check opens https://<pilot>/healthz every 30 seconds", func(t *testing.T) {
		cfg, _ := check.Properties["HealthCheckConfig"].(map[string]any)
		want := map[string]any{"Type": "HTTPS", "FullyQualifiedDomainName": map[string]any{"Ref": "PilotHost"},
			"Port": float64(443), "ResourcePath": "/healthz", "EnableSNI": true, "RequestInterval": float64(30),
			"FailureThreshold": float64(3)}
		if check.Type != "AWS::Route53::HealthCheck" || !reflect.DeepEqual(cfg, want) {
			t.Errorf("PilotHealthCheck = %s %v, want %v", check.Type, cfg, want)
		}
	})
	t.Run("AC-60/two failed minutes, or none measured, email the alert address", func(t *testing.T) {
		p := tpl.Resources["PilotDown"].Properties
		topic := []any{map[string]any{"Ref": "Alerts"}}
		if p["MetricName"] != "HealthCheckStatus" ||
			!reflect.DeepEqual(p["Dimensions"], []any{map[string]any{"Name": "HealthCheckId", "Value": map[string]any{"Ref": "PilotHealthCheck"}}}) ||
			p["ComparisonOperator"] != "LessThanThreshold" || p["Threshold"] != float64(1) ||
			p["Period"] != float64(60) || p["EvaluationPeriods"] != float64(2) || p["TreatMissingData"] != "breaching" ||
			!reflect.DeepEqual(p["AlarmActions"], topic) || !reflect.DeepEqual(p["OKActions"], topic) {
			t.Errorf("PilotDown = %v", p)
		}
		sub := tpl.Resources["AlertEmailSubscription"].Properties
		if sub["Protocol"] != "email" || !reflect.DeepEqual(sub["TopicArn"], map[string]any{"Ref": "Alerts"}) {
			t.Errorf("AlertEmailSubscription = %v", sub)
		}
	})
}

// AC-62: the one stack outside Thailand, the monitor, holds only a health
// check, its alarm and the budget; no organisation's data.
func TestAC62TheMonitorOutsideThailandHoldsNoOrganisationsData(t *testing.T) {
	tpl, _ := readTemplate(t, "monitor.json")
	for name, r := range tpl.Resources {
		if !slices.Contains(monitorTypes, r.Type) {
			t.Errorf("AC-62/the monitor holds %s, of type %s, which is not reviewed as holding no data", name, r.Type)
		}
	}
	want := map[string]any{"Fn::Equals": []any{map[string]any{"Ref": "AWS::Region"}, "us-east-1"}}
	if rule := tpl.Rules["OnlyInUSEast1"]; len(rule.Assertions) != 1 || !reflect.DeepEqual(rule.Assertions[0].Assert, want) {
		t.Errorf("AC-62/rule OnlyInUSEast1 = %+v", rule)
	}
}

// AC-62: the monitor's scripts reach AWS only in us-east-1, where the
// monitor is, and deploy-monitor.sh creates only the vein-pilot-monitor
// stack from monitor.json.
func TestAC62TheMonitorsScriptsReachOnlyUSEast1(t *testing.T) {
	awsCall := regexp.MustCompile(`(?:^|\$\()aws `)
	for _, name := range []string{"deploy-monitor.sh", "availability.sh"} {
		t.Run("AC-62/"+name+" names no region but us-east-1", func(t *testing.T) {
			b, err := os.ReadFile(filepath.Join(deployDir, "aws", name))
			if err != nil {
				t.Fatal(err)
			}
			calls := 0
			for line := range strings.Lines(string(b)) {
				line = strings.TrimSpace(line)
				if strings.HasPrefix(line, "#") || !awsCall.MatchString(line) {
					continue
				}
				calls++
				if !strings.Contains(line, "--region us-east-1") {
					t.Errorf("%q does not name --region us-east-1", line)
				}
			}
			if calls == 0 {
				t.Errorf("found no aws call in %s", name)
			}
			for _, r := range awsRegion.FindAllString(string(b), -1) {
				if r != "us-east-1" {
					t.Errorf("%s names the region %s", name, r)
				}
			}
		})
	}
	t.Run("AC-62/deploy-monitor.sh deploys vein-pilot-monitor from monitor.json in us-east-1", func(t *testing.T) {
		dir := t.TempDir()
		calls := filepath.Join(dir, "calls")
		// Each call is one line: its arguments, space-separated.
		stub := "#!/bin/sh\necho \"$*\" >> " + calls + "\n"
		if err := os.WriteFile(filepath.Join(dir, "aws"), []byte(stub), 0o700); err != nil {
			t.Fatal(err)
		}
		t.Setenv("PATH", dir+string(os.PathListSeparator)+os.Getenv("PATH"))
		script := filepath.Join(deployDir, "aws", "deploy-monitor.sh")
		if out, err := exec.Command(script, "PilotHost=wattana.vein.example", "AlertEmail=ops@vein.example").CombinedOutput(); err != nil {
			t.Fatalf("deploy-monitor.sh: %v\n%s", err, out)
		}
		raw, err := os.ReadFile(calls)
		if err != nil {
			t.Fatal(err)
		}
		want := []string{
			"cloudformation deploy --region us-east-1 --stack-name vein-pilot-monitor --template-file monitor.json " +
				"--no-fail-on-empty-changeset --parameter-overrides PilotHost=wattana.vein.example AlertEmail=ops@vein.example",
			"cloudformation describe-stacks --region us-east-1 --stack-name vein-pilot-monitor " +
				"--query Stacks[0].Outputs --output table",
		}
		if got := strings.Split(strings.TrimSpace(string(raw)), "\n"); !slices.Equal(got, want) {
			t.Errorf("aws was run as\n%q\nwant\n%q", got, want)
		}
	})
}

// fakeAWS puts a program named aws first on PATH that writes its arguments,
// one a line, to the file it returns, and prints out.
func fakeAWS(t *testing.T, out string) (args string) {
	t.Helper()
	dir := t.TempDir()
	args = filepath.Join(dir, "args")
	if err := os.WriteFile(filepath.Join(dir, "out"), []byte(out), 0o600); err != nil {
		t.Fatal(err)
	}
	script := "#!/bin/sh\nprintf '%s\\n' \"$@\" > " + args + "\ncat " + filepath.Join(dir, "out") + "\n"
	if err := os.WriteFile(filepath.Join(dir, "aws"), []byte(script), 0o700); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", dir+string(os.PathListSeparator)+os.Getenv("PATH"))
	return args
}

// averages returns n hourly averages of 1, then the extra ones, as aws
// prints them with --output text: tab-separated on one line.
func averages(n int, extra ...string) string {
	values := make([]string, 0, n+len(extra))
	for range n {
		values = append(values, "1.0")
	}
	return strings.Join(append(values, extra...), "\t") + "\n"
}

// AC-60: the month's availability is the health check's hourly averages
// over the month in Bangkok, with an hour not measured counted as down,
// against the target of 99.5%.
func TestAC60TheMonthlyAvailabilityIsMeasured(t *testing.T) {
	script := filepath.Join(deployDir, "aws", "availability.sh")
	for _, tc := range []struct {
		name, month, out, want string
		met                    bool
		start, end             string
	}{
		{"a November of 720 hours with one hour 40% up", "2026-11", averages(719, "0.4"),
			"2026-11: 99.92% available over 720 hours (720 measured); target 99.50%", true,
			"2026-11-01T00:00:00+07:00", "2026-12-01T00:00:00+07:00"},
		{"a February with four hours not measured", "2027-02", averages(668),
			"2027-02: 99.40% available over 672 hours (668 measured); target 99.50%", false,
			"2027-02-01T00:00:00+07:00", "2027-03-01T00:00:00+07:00"},
		{"a leap February", "2028-02", averages(696),
			"2028-02: 100.00% available over 696 hours (696 measured); target 99.50%", true,
			"2028-02-01T00:00:00+07:00", "2028-03-01T00:00:00+07:00"},
		{"a December, which ends in January", "2026-12", averages(741),
			"2026-12: 99.60% available over 744 hours (741 measured); target 99.50%", true,
			"2026-12-01T00:00:00+07:00", "2027-01-01T00:00:00+07:00"},
		{"an hour almost all down, printed in exponent form", "2026-11", averages(719, "5e-05"),
			"2026-11: 99.86% available over 720 hours (720 measured); target 99.50%", true,
			"2026-11-01T00:00:00+07:00", "2026-12-01T00:00:00+07:00"},
		{"a month with nothing measured", "2026-11", "\n",
			"2026-11: 0.00% available over 720 hours (0 measured); target 99.50%", false,
			"2026-11-01T00:00:00+07:00", "2026-12-01T00:00:00+07:00"},
	} {
		t.Run("AC-60/"+tc.name, func(t *testing.T) {
			args := fakeAWS(t, tc.out)
			out, err := exec.Command(script, tc.month, "hc-1234").Output()
			var exit *exec.ExitError
			switch {
			case tc.met && err != nil, !tc.met && (!errors.As(err, &exit) || exit.ExitCode() != 1):
				t.Errorf("availability.sh %s = %v, want the target met: %v", tc.month, err, tc.met)
			}
			if got := strings.TrimSpace(string(out)); got != tc.want {
				t.Errorf("availability.sh %s printed %q, want %q", tc.month, got, tc.want)
			}
			raw, err := os.ReadFile(args)
			if err != nil {
				t.Fatal(err)
			}
			got := strings.Join(strings.Fields(string(raw)), " ")
			want := "cloudwatch get-metric-statistics --region us-east-1 --namespace AWS/Route53 --metric-name HealthCheckStatus " +
				"--dimensions Name=HealthCheckId,Value=hc-1234 --start-time " + tc.start + " --end-time " + tc.end +
				" --period 3600 --statistics Average --query Datapoints[].Average --output text"
			if got != want {
				t.Errorf("aws was run as\n%s\nwant\n%s", got, want)
			}
		})
	}
	t.Run("AC-60/a malformed month is refused", func(t *testing.T) {
		fakeAWS(t, "")
		for _, month := range []string{"2026-13", "2026-00", "2026-1", "November"} {
			err := exec.Command(script, month, "hc-1234").Run()
			var exit *exec.ExitError
			if !errors.As(err, &exit) || exit.ExitCode() != 2 {
				t.Errorf("availability.sh %s = %v, want exit 2", month, err)
			}
		}
	})
	t.Run("AC-60/a failed read is reported as a failure, not as 0%", func(t *testing.T) {
		dir := t.TempDir()
		if err := os.WriteFile(filepath.Join(dir, "aws"), []byte("#!/bin/sh\necho 'expired token' >&2\nexit 255\n"), 0o700); err != nil {
			t.Fatal(err)
		}
		t.Setenv("PATH", dir+string(os.PathListSeparator)+os.Getenv("PATH"))
		out, err := exec.Command(script, "2026-11", "hc-1234").Output()
		if err == nil || strings.Contains(string(out), "available") {
			t.Errorf("availability.sh with a failing aws = %v, %q; want a failure and no figure", err, out)
		}
	})
}

// monitorDoc reads monitor.json as plain JSON, for the parts the template
// type does not carry.
func monitorDoc(t *testing.T) map[string]any {
	t.Helper()
	_, raw := readTemplate(t, "monitor.json")
	var doc map[string]any
	if err := json.Unmarshal([]byte(raw), &doc); err != nil {
		t.Fatal(err)
	}
	return doc
}

// AC-60: an email subscription nobody confirmed drops every alert while
// the stack reports success, so the stack gives the operator what they need
// to see the subscription confirmed and to drill the alarm, and the README
// makes both required steps.
func TestAC60TheAlertsAreProvedToArrive(t *testing.T) {
	doc := monitorDoc(t)
	outputs, _ := doc["Outputs"].(map[string]any)
	for name, ref := range map[string]string{"AlertsTopicArn": "Alerts", "PilotDownAlarmName": "PilotDown"} {
		t.Run("AC-60/the stack outputs "+name, func(t *testing.T) {
			out, _ := outputs[name].(map[string]any)
			if !reflect.DeepEqual(out["Value"], map[string]any{"Ref": ref}) {
				t.Errorf("Outputs.%s = %v, want the Ref of %s", name, outputs[name], ref)
			}
		})
	}
	readme, err := os.ReadFile(filepath.Join(deployDir, "README.md"))
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{
		"aws sns list-subscriptions-by-topic --region us-east-1",
		"PendingConfirmation",
		"aws cloudwatch set-alarm-state --region us-east-1",
		"--state-value ALARM",
	} {
		t.Run("AC-60/the README's runbook carries "+want, func(t *testing.T) {
			if !strings.Contains(string(readme), want) {
				t.Errorf("src/deploy/README.md does not carry %q", want)
			}
		})
	}
}

// AC-60: the alarm says how long it takes to notice: 3 failed checks 30 s
// apart, then 2 one-minute periods, about 4 minutes.
func TestAC60TheAlarmStatesItsDetectionTime(t *testing.T) {
	tpl, _ := readTemplate(t, "monitor.json")
	d, _ := tpl.Resources["PilotDown"].Properties["AlarmDescription"].(string)
	if !strings.Contains(d, "about 4 minutes") || strings.Contains(d, "for 2 minutes") {
		t.Errorf("AC-60/AlarmDescription %q, want it to state about 4 minutes", d)
	}
}

// AC-60: the budget's name is left to CloudFormation, so a second or a
// replacement monitor stack does not fail on a name already taken.
func TestAC60TheBudgetHasNoFixedName(t *testing.T) {
	tpl, _ := readTemplate(t, "monitor.json")
	b, _ := tpl.Resources["MonthlyBudget"].Properties["Budget"].(map[string]any)
	if b == nil {
		t.Fatal("AC-60/MonthlyBudget has no Budget")
	}
	if name, ok := b["BudgetName"]; ok {
		t.Errorf("AC-60/the budget is named %v; leave the name to CloudFormation", name)
	}
}
