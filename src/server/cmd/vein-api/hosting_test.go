package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"regexp"
	"strings"
	"testing"
)

// pilotRegion is the AWS region of the pilot's hosting: Asia Pacific
// (Thailand), in Bangkok (Plan 6, D4). Changing it is a decision, not an
// edit: AC-62 asks for the region nearest Thailand.
const pilotRegion = "ap-southeast-7"

// awsRegion matches an AWS region's name, such as us-east-1 or
// ap-southeast-7.
var awsRegion = regexp.MustCompile(`\b(?:af|ap|ca|cn|eu|il|me|mx|sa|us)(?:-gov|-iso[a-z]?)?-[a-z]+-[0-9]\b`)

// template is the part of a CloudFormation template these tests read.
type template struct {
	Parameters map[string]struct {
		MinValue *float64
	}
	Rules     map[string]struct{ Assertions []struct{ Assert any } }
	Resources map[string]struct {
		Type       string
		Properties map[string]any
	}
}

// readTemplate reads the CloudFormation template name in src/deploy/aws.
func readTemplate(t *testing.T, name string) (template, string) {
	t.Helper()
	raw, err := os.ReadFile(filepath.Join(deployDir, "aws", name))
	if err != nil {
		t.Fatal(err)
	}
	var tpl template
	if err := json.Unmarshal(raw, &tpl); err != nil {
		t.Fatalf("%s: %v", name, err)
	}
	return tpl, string(raw)
}

// pilotTypes are the resource types the pilot's stack may hold, each
// reviewed for where it keeps data; true marks those that keep an
// organisation's data, which must be encrypted. A type not listed fails
// TestAC62EveryStoreOfAnOrganisationsDataIsInThailand until it is reviewed
// in.
var pilotTypes = map[string]bool{
	"AWS::RDS::DBInstance":        true, // the database, and its automated backups
	"AWS::S3::Bucket":             true, // the nightly dumps
	"AWS::EC2::Instance":          true, // its disk: the local dumps, the journal, the certificates
	"AWS::SecretsManager::Secret": false,
	"AWS::S3::BucketPolicy":       false,
	"AWS::RDS::DBSubnetGroup":     false,
	"AWS::EC2::SecurityGroup":     false,
	"AWS::EC2::EIP":               false,
	"AWS::EC2::EIPAssociation":    false,
	"AWS::IAM::Role":              false,
	"AWS::IAM::InstanceProfile":   false,
	"AWS::CloudWatch::Alarm":      false,
}

// AC-62: the stack that stores every organisation's data can only be made
// in Bangkok, its scripts name no other region, and nothing in it copies the
// data elsewhere.
func TestAC62EveryStoreOfAnOrganisationsDataIsInThailand(t *testing.T) {
	tpl, raw := readTemplate(t, "pilot.json")

	t.Run("AC-62/the stack refuses any region but Bangkok", func(t *testing.T) {
		want := map[string]any{"Fn::Equals": []any{map[string]any{"Ref": "AWS::Region"}, pilotRegion}}
		rule := tpl.Rules["OnlyInThailand"]
		if len(rule.Assertions) != 1 || !reflect.DeepEqual(rule.Assertions[0].Assert, want) {
			t.Errorf("rule OnlyInThailand = %+v, want the assertion %v", rule, want)
		}
	})

	t.Run("AC-62/no other region is named in the stack or the scripts that reach AWS", func(t *testing.T) {
		files := map[string]string{"pilot.json": raw}
		for _, name := range []string{"deploy-stack.sh", "upload-backup.sh"} {
			b, err := os.ReadFile(filepath.Join(deployDir, "aws", name))
			if err != nil {
				t.Fatal(err)
			}
			files[name] = string(b)
			for line := range strings.Lines(string(b)) {
				if strings.HasPrefix(strings.TrimSpace(line), "aws ") && !strings.Contains(line, "--region "+pilotRegion) {
					t.Errorf("%s: %q does not name --region %s", name, strings.TrimSpace(line), pilotRegion)
				}
			}
		}
		for name, text := range files {
			for _, r := range awsRegion.FindAllString(text, -1) {
				if r != pilotRegion {
					t.Errorf("%s names the region %s", name, r)
				}
			}
		}
	})

	t.Run("AC-62/every resource is of a reviewed type, and the data's stores are encrypted", func(t *testing.T) {
		for name, r := range tpl.Resources {
			holdsData, ok := pilotTypes[r.Type]
			if !ok {
				t.Errorf("%s is of type %s, which no one has reviewed for where it keeps data", name, r.Type)
				continue
			}
			if !holdsData {
				continue
			}
			switch r.Type {
			case "AWS::RDS::DBInstance":
				if r.Properties["StorageEncrypted"] != true {
					t.Errorf("%s is not encrypted", name)
				}
			case "AWS::S3::Bucket":
				if _, ok := r.Properties["BucketEncryption"]; !ok {
					t.Errorf("%s has no encryption", name)
				}
			case "AWS::EC2::Instance":
				disks, _ := r.Properties["BlockDeviceMappings"].([]any)
				for _, d := range disks {
					ebs, _ := d.(map[string]any)["Ebs"].(map[string]any)
					if ebs["Encrypted"] != true {
						t.Errorf("%s has a disk that is not encrypted", name)
					}
				}
				if len(disks) == 0 {
					t.Errorf("%s does not say its disk is encrypted", name)
				}
			}
		}
	})

	t.Run("AC-62/nothing copies the data out of the region or to the internet", func(t *testing.T) {
		for name, r := range tpl.Resources {
			for _, key := range []string{"ReplicationConfiguration", "SourceRegion", "SourceDBInstanceIdentifier", "ReplicaMode"} {
				if _, ok := r.Properties[key]; ok {
					t.Errorf("%s sets %s", name, key)
				}
			}
			if r.Type == "AWS::RDS::DBInstance" && r.Properties["PubliclyAccessible"] != false {
				t.Errorf("%s is reachable from the internet", name)
			}
			if r.Type == "AWS::S3::Bucket" {
				block, _ := r.Properties["PublicAccessBlockConfiguration"].(map[string]any)
				for _, k := range []string{"BlockPublicAcls", "BlockPublicPolicy", "IgnorePublicAcls", "RestrictPublicBuckets"} {
					if block[k] != true {
						t.Errorf("%s: %s is not true", name, k)
					}
				}
			}
		}
	})
}

// AC-62: upload-backup.sh, the program VEIN_BACKUP_UPLOAD names, hands one
// dump to the AWS CLI for the bucket in Bangkok and nowhere else. The aws on
// PATH is a stub that records its arguments, so no account is reached.
func TestAC62UploadBackupCopiesADumpOnlyToTheBucketInBangkok(t *testing.T) {
	script := filepath.Join(deployDir, "aws", "upload-backup.sh")
	bin, dir := t.TempDir(), t.TempDir()
	calls := filepath.Join(dir, "calls")
	stub := "#!/bin/sh\nprintf '%s\\n' \"$*\" >> '" + calls + "'\n"
	if err := os.WriteFile(filepath.Join(bin, "aws"), []byte(stub), 0o755); err != nil {
		t.Fatal(err)
	}
	dump := filepath.Join(dir, "vein-20261010T193000Z.dump")
	if err := os.WriteFile(dump, []byte("dump"), 0o600); err != nil {
		t.Fatal(err)
	}
	path := "PATH=" + bin + string(os.PathListSeparator) + os.Getenv("PATH")

	t.Run("AC-62/it copies the dump to the bucket, naming ap-southeast-7", func(t *testing.T) {
		if err := os.RemoveAll(calls); err != nil {
			t.Fatal(err)
		}
		if _, errOut, err := runScript(t, script, []string{path, "VEIN_BACKUP_BUCKET=vein-pilot-dumps"}, dump); err != nil {
			t.Fatalf("upload-backup.sh: %v\n%s", err, errOut)
		}
		got, err := os.ReadFile(calls)
		want := "s3 cp --region " + pilotRegion + " --only-show-errors " + dump + " s3://vein-pilot-dumps/vein-20261010T193000Z.dump\n"
		if err != nil || string(got) != want {
			t.Errorf("aws was called with %q, %v; want %q", got, err, want)
		}
	})

	for _, tc := range []struct {
		name string
		env  []string
		args []string
	}{
		{"AC-62/it refuses to run without VEIN_BACKUP_BUCKET", []string{path, "VEIN_BACKUP_BUCKET="}, []string{dump}},
		{"AC-62/it refuses to run without exactly one dump", []string{path, "VEIN_BACKUP_BUCKET=vein-pilot-dumps"}, nil},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if err := os.RemoveAll(calls); err != nil {
				t.Fatal(err)
			}
			if _, _, err := runScript(t, script, tc.env, tc.args...); err == nil {
				t.Error("upload-backup.sh succeeded, want a non-zero exit")
			}
			if _, err := os.Stat(calls); !os.IsNotExist(err) {
				t.Errorf("aws was called (%v)", err)
			}
		})
	}
}

// readResources reads pilot.json's resources whole, attributes such as
// DeletionPolicy included, which template does not carry.
func readResources(t *testing.T) map[string]map[string]any {
	t.Helper()
	_, raw := readTemplate(t, "pilot.json")
	var doc struct{ Resources map[string]map[string]any }
	if err := json.Unmarshal([]byte(raw), &doc); err != nil {
		t.Fatal(err)
	}
	return doc.Resources
}

// AC-60: a routine redeploy of the stack neither replaces the only server
// nor fails on a version RDS moved, and deleting the stack leaves the
// passwords of the database it keeps.
func TestAC60TheStackSurvivesARoutineRedeploy(t *testing.T) {
	res := readResources(t)

	t.Run("AC-60/RDS does not upgrade the minor version behind the template's back", func(t *testing.T) {
		db, _ := res["Database"]["Properties"].(map[string]any)
		if db["AutoMinorVersionUpgrade"] != false {
			t.Errorf("AutoMinorVersionUpgrade = %v, want false: DatabaseEngineVersion pins the minor version", db["AutoMinorVersionUpgrade"])
		}
	})

	t.Run("AC-60/the server's image is a fixed ID the human passes, so a redeploy does not replace the server", func(t *testing.T) {
		_, raw := readTemplate(t, "pilot.json")
		var doc struct{ Parameters map[string]map[string]any }
		if err := json.Unmarshal([]byte(raw), &doc); err != nil {
			t.Fatal(err)
		}
		p := doc.Parameters["ServerImageId"]
		if p["Type"] != "AWS::EC2::Image::Id" {
			t.Errorf("ServerImageId is of type %v, want AWS::EC2::Image::Id: an SSM parameter re-resolves to the newest image on every update", p["Type"])
		}
		if d, ok := p["Default"]; ok {
			t.Errorf("ServerImageId defaults to %v, want no default", d)
		}
	})

	t.Run("AC-60/the roles' passwords outlive the stack, as the database and bucket do", func(t *testing.T) {
		for _, name := range []string{"OwnerPassword", "AppPassword"} {
			if res[name]["DeletionPolicy"] != "Retain" || res[name]["UpdateReplacePolicy"] != "Retain" {
				t.Errorf("%s: DeletionPolicy %v, UpdateReplacePolicy %v; want Retain", name, res[name]["DeletionPolicy"], res[name]["UpdateReplacePolicy"])
			}
		}
	})
}

// AC-62: the bucket drops the parts of an upload that never finished; the
// server's role cannot read the admin's password, which bypasses row-level
// security; and only the server itself, not a container on it, reaches the
// role's credentials.
func TestAC62TheBucketAndTheServerKeepNothingStray(t *testing.T) {
	res := readResources(t)

	t.Run("AC-62/the bucket aborts an incomplete upload after a day", func(t *testing.T) {
		b, _ := res["DumpBucket"]["Properties"].(map[string]any)
		lc, _ := b["LifecycleConfiguration"].(map[string]any)
		rules, _ := lc["Rules"].([]any)
		found := false
		for _, r := range rules {
			rule, _ := r.(map[string]any)
			abort, _ := rule["AbortIncompleteMultipartUpload"].(map[string]any)
			if rule["Status"] == "Enabled" && abort["DaysAfterInitiation"] == float64(1) {
				found = true
			}
		}
		if !found {
			t.Errorf("no enabled rule aborts an incomplete multipart upload after 1 day: %v", rules)
		}
	})

	t.Run("AC-62/the server's role cannot read the database admin's password", func(t *testing.T) {
		role, _ := res["ServerRole"]["Properties"].(map[string]any)
		policies, err := json.Marshal(role["Policies"])
		if err != nil {
			t.Fatal(err)
		}
		if strings.Contains(string(policies), "MasterUserSecret") {
			t.Errorf("ServerRole's policies name the RDS master secret: %s", policies)
		}
	})

	t.Run("AC-62/the instance metadata answers one hop only", func(t *testing.T) {
		s, _ := res["Server"]["Properties"].(map[string]any)
		m, _ := s["MetadataOptions"].(map[string]any)
		if m["HttpTokens"] != "required" || m["HttpPutResponseHopLimit"] != float64(1) {
			t.Errorf("MetadataOptions = %v, want HttpTokens required and HttpPutResponseHopLimit 1", m)
		}
	})
}

// AC-60: AWS moves the server to healthy hardware when its host fails, and
// reboots it when its system stops answering; the database keeps at least a
// week of point-in-time recovery and cannot be deleted by accident.
func TestAC60TheHostingRecoversFromAFailedServer(t *testing.T) {
	tpl, _ := readTemplate(t, "pilot.json")
	actions := map[string]string{}
	for _, r := range tpl.Resources {
		if r.Type != "AWS::CloudWatch::Alarm" {
			continue
		}
		metric, _ := r.Properties["MetricName"].(string)
		list, _ := r.Properties["AlarmActions"].([]any)
		if len(list) == 1 {
			if sub, ok := list[0].(map[string]any)["Fn::Sub"].(string); ok {
				actions[metric] = sub
			}
		}
	}
	for metric, want := range map[string]string{
		"StatusCheckFailed_System":   "arn:aws:automate:${AWS::Region}:ec2:recover",
		"StatusCheckFailed_Instance": "arn:aws:automate:${AWS::Region}:ec2:reboot",
	} {
		if actions[metric] != want {
			t.Errorf("AC-60/the alarm on %s does %q, want %q", metric, actions[metric], want)
		}
	}
	db := tpl.Resources["Database"].Properties
	if db["DeletionProtection"] != true || !reflect.DeepEqual(db["BackupRetentionPeriod"], map[string]any{"Ref": "DatabaseBackupDays"}) {
		t.Errorf("AC-60/the database: DeletionProtection %v, BackupRetentionPeriod %v", db["DeletionProtection"], db["BackupRetentionPeriod"])
	}
	if p := tpl.Parameters["DatabaseBackupDays"]; p.MinValue == nil || *p.MinValue < 7 {
		t.Errorf("AC-60/DatabaseBackupDays may be under 7 days")
	}
}
