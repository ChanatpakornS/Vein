package main

import (
	"strings"
	"testing"
)

// secretURL is a connection URL pasted where an argument goes.
const secretURL = "postgres://vein:s3cret@db.example/vein"

// AC-71: an argument or flag a command does not expect is refused by the
// command's name and the argument's position, counted from the first word
// after vein-api, and never by its value, however it is written.
func TestAC71ACommandErrorNamesThePositionNeverTheValue(t *testing.T) {
	const createOrgFlags = "-name, -slug, -admin-staff-id, -admin-name, -track, -rank and -time-zone"
	notACommand := "argument 1 is not a command; the commands are create-org, migrate and version, and no argument serves"
	tests := []struct {
		name string
		args []string
		want string
	}{
		{"a URL as the command", []string{secretURL}, notACommand},
		{"a word as the command", []string{"s3cret"}, notACommand},
		{"a flag as the command", []string{"--addr=s3cret"}, notACommand},
		{"serve spelled out", []string{"serve"}, notACommand},
		{"an empty command", []string{""}, notACommand},
		{"migrate in another case", []string{"Migrate"}, notACommand},
		{"a URL after migrate", []string{"migrate", secretURL}, "migrate: argument 2 is unexpected; migrate takes no arguments"},
		{"a word after migrate", []string{"migrate", "s3cret", "--all"}, "migrate: argument 2 is unexpected; migrate takes no arguments"},
		{"a URL after version", []string{"version", secretURL}, "version: argument 2 is unexpected; version takes no arguments"},
		{"a URL as a create-org flag", []string{"create-org", "-name", "X", "-" + secretURL},
			"create-org: argument 4 is not one of its flags, which are " + createOrgFlags},
		{"an unknown flag with a value", []string{"create-org", "--url=" + secretURL},
			"create-org: argument 2 is not one of its flags, which are " + createOrgFlags},
		{"an unknown flag spelled like a known one", []string{"create-org", "-Name", "s3cret"},
			"create-org: argument 2 is not one of its flags, which are " + createOrgFlags},
		{"a flag with no value after it", []string{"create-org", "-slug", "s3cret", "-name"},
			"create-org: argument 4 is a flag with no value after it"},
		{"a URL after the flags", []string{"create-org", "-name", "X", secretURL},
			"create-org: argument 4 is unexpected; create-org takes flags only"},
		{"a single dash", []string{"create-org", "-"}, "create-org: argument 2 is unexpected; create-org takes flags only"},
		{"a URL after --", []string{"create-org", "-name", "X", "--", secretURL},
			"create-org: argument 5 is unexpected; create-org takes flags only"},
	}
	for _, tc := range tests {
		t.Run("AC-71/"+tc.name, func(t *testing.T) {
			// A refused command reads no setting, so it never connects.
			err := runBounded(t, tc.args, noEnv(t))
			if err == nil || err.Error() != tc.want {
				t.Fatalf("run = %v, want the error %q", err, tc.want)
			}
			if strings.Contains(err.Error(), "s3cret") {
				t.Errorf("error %q quotes a value", err)
			}
		})
	}
}

// AC-71: create-org reads the flags it takes in every form package flag
// reads, so refusing by position changes nothing that worked.
func TestAC71CreateOrgReadsItsFlagsInEveryForm(t *testing.T) {
	got, err := parseCreateOrg([]string{"-name", "Wattana", "--slug=wattana", "-admin-staff-id=A1", "--admin-name", "Ann",
		"-track", "First", "-track", "Nursing", "--time-zone=Asia/Tokyo", "--"})
	want := createOrgFlags{name: "Wattana", slug: "wattana", adminStaffID: "A1", adminName: "Ann", track: "Nursing", rank: "Administrator",
		timeZone: "Asia/Tokyo"}
	if err != nil || got != want {
		t.Errorf("parseCreateOrg = %+v, %v; want %+v", got, err, want)
	}
	for _, help := range []string{"-h", "--help", "-help"} {
		if _, err := parseCreateOrg([]string{"-name", "X", help}); err != errCreateOrgHelp {
			t.Errorf("parseCreateOrg(%s) = %v, want the usage line", help, err)
		}
	}
	if got, err := parseCreateOrg([]string{"-name", "-slug", "-slug", "s", "-admin-staff-id", "A1", "-admin-name", "Ann"}); err != nil ||
		got.name != "-slug" || got.slug != "s" {
		t.Errorf("a value that starts with a dash = %+v, %v; want it taken as the value, as package flag does", got, err)
	} else if got.track != "Administration" || got.timeZone != "Asia/Bangkok" {
		t.Errorf("the defaults = %q, %q; want Administration and Asia/Bangkok", got.track, got.timeZone)
	}
}

// AC-71: the process prints the same error, with no value, as a text line
// and as a JSON log line.
func TestAC71TheProcessPrintsNoValue(t *testing.T) {
	for _, format := range []string{"text", "json"} {
		t.Run("AC-71/a URL after migrate, with "+format+" logs", func(t *testing.T) {
			stdout, stderr, code := runVein064Process(t, []string{"migrate", secretURL}, map[string]string{"VEIN_LOG_FORMAT": format})
			if code != 1 || stdout != "" || !strings.Contains(stderr, "migrate: argument 2 is unexpected; migrate takes no arguments") {
				t.Errorf("exit %d, stdout %q, stderr %q; want exit 1 and the error by position", code, stdout, stderr)
			}
			if strings.Contains(stderr, "s3cret") || strings.Contains(stderr, "postgres://") {
				t.Errorf("stderr %q quotes the argument", stderr)
			}
		})
	}
}
