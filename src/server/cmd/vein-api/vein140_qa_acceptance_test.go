package main

import (
	"fmt"
	"strings"
	"testing"
)

// AC-71, QA: the vein-api process, given an argument or flag its command
// does not expect, in any position and any form, exits 1 with an error
// naming the command and the argument's position, and prints the
// argument's value on neither stdout nor stderr, as text or as JSON logs.
func TestAC71QATheProcessNeverPrintsAnUnexpectedArgument(t *testing.T) {
	const (
		pw         = "qa-Pw-7731"
		url        = "postgres://vein:" + pw + "@db.example/vein"
		notCommand = "argument 1 is not a command; the commands are create-org, migrate and version, and no argument serves"
		notFlag    = "create-org: argument %d is not one of its flags, which are -name, -slug, -admin-staff-id, -admin-name, -track, -rank and -time-zone"
		flagsOnly  = "create-org: argument %d is unexpected; create-org takes flags only"
	)
	at := fmt.Sprintf
	ok := []string{"-name", "X", "-slug", "qa-org", "-admin-staff-id", "A1", "-admin-name", "Ann"}
	with := func(tail ...string) []string {
		return append(append([]string{"create-org"}, ok...), tail...)
	}
	tests := []struct {
		name string
		args []string
		want string
	}{
		{"a bare password as the command", []string{pw}, notCommand},
		{"a URL as the command, then more words", []string{url, "migrate"}, notCommand},
		{"-flag=value as the command", []string{"-password=" + pw}, notCommand},
		{"--flag value as the command", []string{"--password", pw}, notCommand},
		{"-- then a URL as the command", []string{"--", url}, notCommand},
		{"a bare password after migrate", []string{"migrate", pw}, "migrate: argument 2 is unexpected; migrate takes no arguments"},
		{"-flag=value after migrate", []string{"migrate", "-url=" + url}, "migrate: argument 2 is unexpected; migrate takes no arguments"},
		{"--flag value after migrate", []string{"migrate", "--url", url}, "migrate: argument 2 is unexpected; migrate takes no arguments"},
		{"-- then a URL after migrate", []string{"migrate", "--", url}, "migrate: argument 2 is unexpected; migrate takes no arguments"},
		{"a URL after version", []string{"version", url}, "version: argument 2 is unexpected; version takes no arguments"},
		{"-- then a URL after version", []string{"version", "--", url}, "version: argument 2 is unexpected; version takes no arguments"},
		{"an unknown -flag=value on create-org", with("-password=" + pw), at(notFlag, 10)},
		{"an unknown --flag=value on create-org", with("--database-url=" + url), at(notFlag, 10)},
		{"an unknown --flag value on create-org", with("--password", pw), at(notFlag, 10)},
		{"an unknown -flag first on create-org", []string{"create-org", "-" + pw, "-name", "X"}, at(notFlag, 2)},
		{"a known flag's name with a typo and a value", with("-Slug=" + pw), at(notFlag, 10)},
		{"a triple-dash flag", with("---name=" + pw), at(notFlag, 10)},
		{"an empty flag name with a value", with("-=" + pw), at(notFlag, 10)},
		{"a bare password among create-org's flags", []string{"create-org", "-name", "X", pw, "-slug", "qa-org"}, at(flagsOnly, 4)},
		{"a URL first after create-org", []string{"create-org", url}, at(flagsOnly, 2)},
		{"a URL after create-org's --", with("--", url), at(flagsOnly, 11)},
		{"two words after create-org's --", with("--", "x", url), at(flagsOnly, 11)},
		{"a known flag with no value at the end", with("-rank"), "create-org: argument 10 is a flag with no value after it"},
	}
	for _, tc := range tests {
		for _, format := range []string{"text", "json"} {
			t.Run("AC-71/"+tc.name+", "+format+" logs", func(t *testing.T) {
				// A database URL is set so create-org would get as far as it can;
				// none of these cases may reach it.
				stdout, stderr, code := runVein064Process(t, tc.args, map[string]string{
					"VEIN_LOG_FORMAT": format, "VEIN_DATABASE_URL": "postgres://nobody@127.0.0.1:1/none",
				})
				if code != 1 || stdout != "" {
					t.Errorf("exit %d, stdout %q; want exit 1 and nothing on stdout", code, stdout)
				}
				if !strings.Contains(stderr, tc.want) {
					t.Errorf("stderr %q; want it to contain %q", stderr, tc.want)
				}
				if strings.Contains(stdout+stderr, pw) || strings.Contains(stdout+stderr, "db.example") {
					t.Errorf("stdout %q, stderr %q print the unexpected argument's value", stdout, stderr)
				}
				if format == "json" && strings.Count(strings.TrimSpace(stderr), "\n") != 0 {
					t.Errorf("stderr %q; want one JSON line", stderr)
				}
			})
		}
	}
}

// AC-71, QA: create-org still reads every one of its flags, in each form,
// and reaches its next check, so refusing by position took nothing away.
func TestAC71QACreateOrgStillTakesEachFlagInEachForm(t *testing.T) {
	for _, form := range []string{"-%s v", "--%s v", "-%s=v", "--%s=v"} {
		for _, name := range []string{"name", "slug", "admin-staff-id", "admin-name", "track", "rank", "time-zone"} {
			arg := strings.Replace(form, "%s", name, 1)
			t.Run("AC-71/"+arg, func(t *testing.T) {
				args := strings.Fields(arg)
				_, err := parseCreateOrg(args)
				if err != nil && strings.Contains(err.Error(), "argument") {
					t.Errorf("parseCreateOrg(%q) = %v; want the flag read", args, err)
				}
			})
		}
	}
}
