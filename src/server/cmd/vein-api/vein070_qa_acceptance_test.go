package main

// QA acceptance tests for VEIN-070 (AC-62, and AC-60 in part): the pilot's
// hosting in Bangkok, judged against the plan (Plan 6, Task 7). The
// CloudFormation template is read as JSON with the standard library, and the
// two scripts run with a stub aws on PATH that records its arguments: no
// test reaches AWS or uses credentials.

import (
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"regexp"
	"slices"
	"sort"
	"strings"
	"testing"
	"time"
)

// qa070Region is the only region the plan allows: ap-southeast-7, Bangkok.
const qa070Region = "ap-southeast-7"

// qa070Template is pilot.json, read generically.
type qa070Template struct {
	raw        string
	doc        map[string]any
	parameters map[string]map[string]any
	resources  map[string]map[string]any // the whole resource: Type, Properties, policies
}

func qa070Read(t *testing.T) qa070Template {
	t.Helper()
	b, err := os.ReadFile(filepath.Join(deployDir, "aws", "pilot.json"))
	if err != nil {
		t.Fatal(err)
	}
	var doc map[string]any
	if err := json.Unmarshal(b, &doc); err != nil {
		t.Fatalf("pilot.json is not JSON: %v", err)
	}
	tpl := qa070Template{raw: string(b), doc: doc, parameters: map[string]map[string]any{}, resources: map[string]map[string]any{}}
	params, _ := doc["Parameters"].(map[string]any)
	for k, v := range params {
		tpl.parameters[k], _ = v.(map[string]any)
	}
	res, _ := doc["Resources"].(map[string]any)
	for k, v := range res {
		tpl.resources[k], _ = v.(map[string]any)
	}
	return tpl
}

// props is a resource's Properties.
func (tpl qa070Template) props(name string) map[string]any {
	p, _ := tpl.resources[name]["Properties"].(map[string]any)
	return p
}

// ofType lists the names of the resources of type typ, sorted.
func (tpl qa070Template) ofType(typ string) []string {
	var names []string
	for n, r := range tpl.resources {
		if r["Type"] == typ {
			names = append(names, n)
		}
	}
	sort.Strings(names)
	return names
}

// qa070Walk calls fn for every key and value below v, with its path.
func qa070Walk(path string, v any, fn func(path, key string, value any)) {
	switch x := v.(type) {
	case map[string]any:
		for k, val := range x {
			fn(path, k, val)
			qa070Walk(path+"."+k, val, fn)
		}
	case []any:
		for i, val := range x {
			qa070Walk(fmt.Sprintf("%s[%d]", path, i), val, fn)
		}
	}
}

// qa070Strings lists every string value below v.
func qa070Strings(v any) []string {
	var out []string
	var walk func(any)
	walk = func(v any) {
		switch x := v.(type) {
		case string:
			out = append(out, x)
		case map[string]any:
			for _, val := range x {
				walk(val)
			}
		case []any:
			for _, val := range x {
				walk(val)
			}
		}
	}
	walk(v)
	return out
}

func qa070Ref(name string) map[string]any { return map[string]any{"Ref": name} }

func qa070GetAtt(res, attr string) map[string]any {
	return map[string]any{"Fn::GetAtt": []any{res, attr}}
}

func qa070Sub(s string) map[string]any { return map[string]any{"Fn::Sub": s} }

// qa070AsList reads a value that IAM accepts as a string or a list.
func qa070AsList(v any) []any {
	if l, ok := v.([]any); ok {
		return l
	}
	return []any{v}
}

// AC-62: every regional resource is made only in ap-southeast-7, and nothing
// in the stack copies or replicates the data to another region.
func TestAC62QA070EveryRegionalResourceIsPinnedToBangkok(t *testing.T) {
	tpl := qa070Read(t)

	t.Run("AC-62/the only rule asserts the stack's region is ap-southeast-7", func(t *testing.T) {
		rules, _ := tpl.doc["Rules"].(map[string]any)
		if len(rules) != 1 {
			t.Errorf("Rules = %v, want only OnlyInThailand", rules)
		}
		rule, _ := rules["OnlyInThailand"].(map[string]any)
		if _, conditional := rule["RuleCondition"]; conditional {
			t.Errorf("OnlyInThailand has a RuleCondition, so it does not always apply: %v", rule["RuleCondition"])
		}
		asserts, _ := rule["Assertions"].([]any)
		want := map[string]any{"Fn::Equals": []any{qa070Ref("AWS::Region"), qa070Region}}
		if len(asserts) != 1 || !reflect.DeepEqual(asserts[0].(map[string]any)["Assert"], want) {
			t.Errorf("OnlyInThailand's assertions = %v, want exactly %v", asserts, want)
		}
	})

	t.Run("AC-62/no other region and no other partition is named anywhere in the template", func(t *testing.T) {
		region := regexp.MustCompile(`\b[a-z]{2}(?:-gov|-iso[a-z]?)?-[a-z]+-[0-9]\b`)
		for _, r := range region.FindAllString(tpl.raw, -1) {
			if r != qa070Region {
				t.Errorf("pilot.json names the region %s", r)
			}
		}
		arn := regexp.MustCompile(`^arn:([^:]*):([^:]*):([^:]*):`)
		for _, s := range qa070Strings(tpl.doc) {
			m := arn.FindStringSubmatch(strings.ReplaceAll(s, "${AWS::Region}", "REGION"))
			if m == nil {
				continue
			}
			if m[1] != "aws" {
				t.Errorf("%q is in the partition %q, want aws", s, m[1])
			}
			if m[3] != "" && m[3] != "REGION" && m[3] != qa070Region {
				t.Errorf("%q names the region %q", s, m[3])
			}
		}
	})

	t.Run("AC-62/no property replicates, copies or names a source or destination region", func(t *testing.T) {
		suspicious := regexp.MustCompile(`(?i)replica|replicat|sourceregion|destinationregion|crossregion|copyregion|^region$|regions$|globalcluster`)
		for name, r := range tpl.resources {
			qa070Walk(name, r, func(path, key string, value any) {
				if suspicious.MatchString(key) {
					t.Errorf("%s.%s = %v", path, key, value)
				}
			})
		}
	})

	t.Run("AC-62/no resource is of a global or cross-region kind", func(t *testing.T) {
		global := regexp.MustCompile(`^AWS::(CloudFront|Route53|GlobalAccelerator|Backup|DLM|S3::MultiRegionAccessPoint|RDS::GlobalCluster|DynamoDB::GlobalTable|ECR::ReplicationConfiguration|IAM::User|IAM::AccessKey)`)
		for name, r := range tpl.resources {
			typ, _ := r["Type"].(string)
			if !strings.HasPrefix(typ, "AWS::") {
				t.Errorf("%s is of type %q, not an AWS resource of this stack", name, typ)
			}
			if global.MatchString(typ) {
				t.Errorf("%s is of type %s, which reaches beyond the region", name, typ)
			}
		}
		if _, ok := tpl.doc["Transform"]; ok {
			t.Errorf("the template has a Transform, %v, which may add resources no test reads", tpl.doc["Transform"])
		}
	})

	t.Run("AC-62/the stores of data are the database, the bucket and the server's disk, each encrypted", func(t *testing.T) {
		if got := tpl.ofType("AWS::RDS::DBInstance"); !slices.Equal(got, []string{"Database"}) {
			t.Errorf("databases = %q, want only Database", got)
		}
		if got := tpl.ofType("AWS::S3::Bucket"); !slices.Equal(got, []string{"DumpBucket"}) {
			t.Errorf("buckets = %q, want only DumpBucket", got)
		}
		if got := tpl.ofType("AWS::EC2::Instance"); !slices.Equal(got, []string{"Server"}) {
			t.Errorf("instances = %q, want only Server", got)
		}
		for _, typ := range []string{"AWS::EC2::Volume", "AWS::EFS::FileSystem", "AWS::RDS::DBCluster", "AWS::DynamoDB::Table", "AWS::Logs::LogGroup"} {
			if got := tpl.ofType(typ); len(got) > 0 {
				t.Errorf("%s holds data the plan does not list: %q", typ, got)
			}
		}
	})
}

// AC-62: the scripts that reach AWS name ap-southeast-7 on every call, even
// when the environment points the AWS CLI at another region.
func TestAC62QA070TheScriptsCallAWSOnlyInBangkok(t *testing.T) {
	awsDir, err := filepath.Abs(filepath.Join(deployDir, "aws"))
	if err != nil {
		t.Fatal(err)
	}

	// stub is an aws that records its working directory and arguments, one
	// call per line, and exits with code.
	stub := func(t *testing.T, code int) (path, calls string) {
		t.Helper()
		bin, dir := t.TempDir(), t.TempDir()
		calls = filepath.Join(dir, "calls")
		body := fmt.Sprintf("#!/bin/sh\nprintf '%%s|%%s\\n' \"$PWD\" \"$*\" >> '%s'\nexit %d\n", calls, code)
		if err := os.WriteFile(filepath.Join(bin, "aws"), []byte(body), 0o755); err != nil {
			t.Fatal(err)
		}
		return bin + string(os.PathListSeparator) + os.Getenv("PATH"), calls
	}
	// run runs script from an unrelated directory with only env, no AWS
	// credentials and the region variables set elsewhere.
	run := func(t *testing.T, script string, env []string, args ...string) (string, error) {
		t.Helper()
		cmd := exec.Command(filepath.Join(awsDir, script), args...)
		cmd.Dir = t.TempDir()
		cmd.Env = append([]string{"HOME=" + t.TempDir(), "AWS_REGION=us-east-1", "AWS_DEFAULT_REGION=eu-west-1"}, env...)
		out, err := cmd.CombinedOutput()
		return string(out), err
	}
	read := func(t *testing.T, calls string) []string {
		t.Helper()
		b, err := os.ReadFile(calls)
		if os.IsNotExist(err) {
			return nil
		}
		if err != nil {
			t.Fatal(err)
		}
		return strings.Split(strings.TrimSuffix(string(b), "\n"), "\n")
	}

	t.Run("AC-62/deploy-stack.sh deploys vein-pilot from pilot.json, then shows its outputs, both in ap-southeast-7", func(t *testing.T) {
		path, calls := stub(t, 0)
		if out, err := run(t, "deploy-stack.sh", []string{"PATH=" + path}, "VpcId=vpc-1", "ServerSubnetId=subnet-1", "DatabaseSubnetIds=subnet-2,subnet-3"); err != nil {
			t.Fatalf("deploy-stack.sh: %v\n%s", err, out)
		}
		want := []string{
			awsDir + "|cloudformation deploy --region ap-southeast-7 --stack-name vein-pilot --template-file pilot.json --capabilities CAPABILITY_IAM --no-fail-on-empty-changeset --parameter-overrides VpcId=vpc-1 ServerSubnetId=subnet-1 DatabaseSubnetIds=subnet-2,subnet-3",
			awsDir + "|cloudformation describe-stacks --region ap-southeast-7 --stack-name vein-pilot --query Stacks[0].Outputs --output table",
		}
		if got := read(t, calls); !slices.Equal(got, want) {
			t.Errorf("aws calls =\n%s\nwant\n%s", strings.Join(got, "\n"), strings.Join(want, "\n"))
		}
	})

	t.Run("AC-62/deploy-stack.sh with no parameters passes no --parameter-overrides", func(t *testing.T) {
		path, calls := stub(t, 0)
		if out, err := run(t, "deploy-stack.sh", []string{"PATH=" + path}); err != nil {
			t.Fatalf("deploy-stack.sh: %v\n%s", err, out)
		}
		got := read(t, calls)
		if len(got) != 2 || strings.Contains(got[0], "--parameter-overrides") || !strings.Contains(got[0], "--region "+qa070Region) {
			t.Errorf("aws calls = %q", got)
		}
	})

	t.Run("AC-62/upload-backup.sh copies to the bucket in ap-southeast-7 though AWS_REGION names another", func(t *testing.T) {
		path, calls := stub(t, 0)
		dump := filepath.Join(t.TempDir(), "vein-20261011T183000Z.dump")
		if err := os.WriteFile(dump, []byte("dump"), 0o600); err != nil {
			t.Fatal(err)
		}
		if out, err := run(t, "upload-backup.sh", []string{"PATH=" + path, "VEIN_BACKUP_BUCKET=vein-pilot-dumpbucket-x"}, dump); err != nil {
			t.Fatalf("upload-backup.sh: %v\n%s", err, out)
		}
		got := read(t, calls)
		want := "s3 cp --region ap-southeast-7 --only-show-errors " + dump + " s3://vein-pilot-dumpbucket-x/vein-20261011T183000Z.dump"
		if len(got) != 1 || !strings.HasSuffix(got[0], "|"+want) {
			t.Errorf("aws calls = %q, want one: %q", got, want)
		}
	})

	t.Run("AC-62/upload-backup.sh refuses to run with VEIN_BACKUP_BUCKET unset, and calls no aws", func(t *testing.T) {
		path, calls := stub(t, 0)
		dump := filepath.Join(t.TempDir(), "vein.dump")
		if err := os.WriteFile(dump, []byte("dump"), 0o600); err != nil {
			t.Fatal(err)
		}
		out, err := run(t, "upload-backup.sh", []string{"PATH=" + path}, dump)
		if err == nil {
			t.Errorf("upload-backup.sh succeeded with no bucket: %s", out)
		}
		if !strings.Contains(out, "VEIN_BACKUP_BUCKET") {
			t.Errorf("its message %q does not name VEIN_BACKUP_BUCKET", out)
		}
		if got := read(t, calls); got != nil {
			t.Errorf("aws was called: %q", got)
		}
	})

	t.Run("AC-62/upload-backup.sh refuses two dumps, and calls no aws", func(t *testing.T) {
		path, calls := stub(t, 0)
		out, err := run(t, "upload-backup.sh", []string{"PATH=" + path, "VEIN_BACKUP_BUCKET=b"}, "a.dump", "b.dump")
		if err == nil {
			t.Errorf("upload-backup.sh succeeded with two dumps: %s", out)
		}
		if got := read(t, calls); got != nil {
			t.Errorf("aws was called: %q", got)
		}
	})

	t.Run("AC-62/a failed upload exits non-zero, so the backup is not reported as stored", func(t *testing.T) {
		path, _ := stub(t, 1)
		dump := filepath.Join(t.TempDir(), "vein.dump")
		if err := os.WriteFile(dump, []byte("dump"), 0o600); err != nil {
			t.Fatal(err)
		}
		if out, err := run(t, "upload-backup.sh", []string{"PATH=" + path, "VEIN_BACKUP_BUCKET=b"}, dump); err == nil {
			t.Errorf("upload-backup.sh succeeded though aws failed: %s", out)
		}
	})

	t.Run("AC-62/the scripts carry no credentials and set no region but ap-southeast-7", func(t *testing.T) {
		creds := regexp.MustCompile(`AKIA[0-9A-Z]{16}|AWS_ACCESS_KEY_ID|AWS_SECRET_ACCESS_KEY|AWS_SESSION_TOKEN|aws_secret_access_key|AWS_REGION|AWS_DEFAULT_REGION`)
		for _, name := range []string{"deploy-stack.sh", "upload-backup.sh"} {
			b, err := os.ReadFile(filepath.Join(awsDir, name))
			if err != nil {
				t.Fatal(err)
			}
			if m := creds.FindAllString(string(b), -1); len(m) > 0 {
				t.Errorf("%s names %q", name, m)
			}
			info, err := os.Stat(filepath.Join(awsDir, name))
			if err != nil || info.Mode()&0o111 != 0o111 {
				t.Errorf("%s is not executable: %v %v", name, info.Mode(), err)
			}
		}
	})
}

// AC-60 and AC-62: the database is private, encrypted, kept by point-in-time
// recovery for DatabaseBackupDays, protected from deletion with a final
// snapshot, and backed up and maintained at night in Bangkok.
func TestAC60QA070TheDatabase(t *testing.T) {
	tpl := qa070Read(t)
	db := tpl.props("Database")
	if db == nil {
		t.Fatal("there is no Database resource")
	}

	t.Run("AC-62/the database is not publicly accessible and takes 5432 only through its own group", func(t *testing.T) {
		if v, ok := db["PubliclyAccessible"].(bool); !ok || v {
			t.Errorf("PubliclyAccessible = %#v, want false", db["PubliclyAccessible"])
		}
		if want := []any{qa070GetAtt("DatabaseSecurityGroup", "GroupId")}; !reflect.DeepEqual(db["VPCSecurityGroups"], want) {
			t.Errorf("VPCSecurityGroups = %v, want only DatabaseSecurityGroup", db["VPCSecurityGroups"])
		}
		if _, ok := db["DBSecurityGroups"]; ok {
			t.Error("the database uses classic DBSecurityGroups")
		}
		if !reflect.DeepEqual(db["DBSubnetGroupName"], qa070Ref("DatabaseSubnetGroup")) {
			t.Errorf("DBSubnetGroupName = %v", db["DBSubnetGroupName"])
		}
	})

	t.Run("AC-62/the database is encrypted PostgreSQL 17 on gp3", func(t *testing.T) {
		if db["StorageEncrypted"] != true {
			t.Errorf("StorageEncrypted = %#v", db["StorageEncrypted"])
		}
		if db["Engine"] != "postgres" || db["StorageType"] != "gp3" {
			t.Errorf("Engine %v, StorageType %v", db["Engine"], db["StorageType"])
		}
		if !reflect.DeepEqual(db["EngineVersion"], qa070Ref("DatabaseEngineVersion")) {
			t.Errorf("EngineVersion = %v", db["EngineVersion"])
		}
	})

	t.Run("AC-60/backups are kept for DatabaseBackupDays", func(t *testing.T) {
		if !reflect.DeepEqual(db["BackupRetentionPeriod"], qa070Ref("DatabaseBackupDays")) {
			t.Errorf("BackupRetentionPeriod = %v, want Ref DatabaseBackupDays", db["BackupRetentionPeriod"])
		}
	})

	t.Run("AC-60/deletion protection and a final snapshot", func(t *testing.T) {
		if db["DeletionProtection"] != true {
			t.Errorf("DeletionProtection = %#v", db["DeletionProtection"])
		}
		r := tpl.resources["Database"]
		if r["DeletionPolicy"] != "Snapshot" || r["UpdateReplacePolicy"] != "Snapshot" {
			t.Errorf("DeletionPolicy %v, UpdateReplacePolicy %v; want Snapshot (a final snapshot)", r["DeletionPolicy"], r["UpdateReplacePolicy"])
		}
		if _, ok := db["DeleteAutomatedBackups"]; ok {
			t.Errorf("DeleteAutomatedBackups = %v", db["DeleteAutomatedBackups"])
		}
	})

	t.Run("AC-60/backups run at 01:00 and maintenance on Monday at 02:00, Bangkok time", func(t *testing.T) {
		bkk, err := time.LoadLocation("Asia/Bangkok")
		if err != nil {
			t.Fatal(err)
		}
		bw, _ := db["PreferredBackupWindow"].(string)
		start, err := time.Parse("15:04", strings.Split(bw, "-")[0])
		if err != nil {
			t.Fatalf("PreferredBackupWindow %q: %v", bw, err)
		}
		start = time.Date(2026, 10, 10, start.Hour(), start.Minute(), 0, 0, time.UTC)
		if got := start.In(bkk).Format("15:04"); got != "01:00" {
			t.Errorf("PreferredBackupWindow %q (UTC) starts at %s in Bangkok, want 01:00", bw, got)
		}
		mw, _ := db["PreferredMaintenanceWindow"].(string)
		days := map[string]time.Weekday{"sun": time.Sunday, "mon": time.Monday, "tue": time.Tuesday, "wed": time.Wednesday, "thu": time.Thursday, "fri": time.Friday, "sat": time.Saturday}
		day, clock, ok := strings.Cut(strings.Split(mw, "-")[0], ":")
		at, err := time.Parse("15:04", clock)
		if !ok || err != nil {
			t.Fatalf("PreferredMaintenanceWindow %q: %v", mw, err)
		}
		// 2026-10-04 is a Sunday; place the window in that week, in UTC.
		utc := time.Date(2026, 10, 4+int(days[day]), at.Hour(), at.Minute(), 0, 0, time.UTC).In(bkk)
		if utc.Weekday() != time.Monday || utc.Format("15:04") != "02:00" {
			t.Errorf("PreferredMaintenanceWindow %q (UTC) is %s %s in Bangkok, want Monday 02:00", mw, utc.Weekday(), utc.Format("15:04"))
		}
	})

	t.Run("AC-62/RDS keeps the admin's password; none is in the template", func(t *testing.T) {
		if db["ManageMasterUserPassword"] != true {
			t.Errorf("ManageMasterUserPassword = %#v", db["ManageMasterUserPassword"])
		}
		if _, ok := db["MasterUserPassword"]; ok {
			t.Error("the template sets MasterUserPassword")
		}
	})
}

// AC-62 and AC-60: the dump bucket is private, encrypted, TLS only and
// versioned, and expires dumps after DumpRetentionDays.
func TestAC62QA070TheDumpBucket(t *testing.T) {
	tpl := qa070Read(t)
	b := tpl.props("DumpBucket")
	if b == nil {
		t.Fatal("there is no DumpBucket resource")
	}

	t.Run("AC-62/the bucket blocks every kind of public access and sets no ACL", func(t *testing.T) {
		want := map[string]any{"BlockPublicAcls": true, "BlockPublicPolicy": true, "IgnorePublicAcls": true, "RestrictPublicBuckets": true}
		if !reflect.DeepEqual(b["PublicAccessBlockConfiguration"], want) {
			t.Errorf("PublicAccessBlockConfiguration = %v, want %v", b["PublicAccessBlockConfiguration"], want)
		}
		for _, k := range []string{"AccessControl", "WebsiteConfiguration", "CorsConfiguration"} {
			if _, ok := b[k]; ok {
				t.Errorf("the bucket sets %s = %v", k, b[k])
			}
		}
	})

	t.Run("AC-62/the bucket is encrypted by default", func(t *testing.T) {
		enc, _ := b["BucketEncryption"].(map[string]any)
		rules, _ := enc["ServerSideEncryptionConfiguration"].([]any)
		if len(rules) == 0 {
			t.Fatalf("BucketEncryption = %v", b["BucketEncryption"])
		}
		for _, r := range rules {
			def, _ := r.(map[string]any)["ServerSideEncryptionByDefault"].(map[string]any)
			if alg := def["SSEAlgorithm"]; alg != "AES256" && alg != "aws:kms" && alg != "aws:kms:dsse" {
				t.Errorf("SSEAlgorithm = %v", alg)
			}
		}
	})

	t.Run("AC-60/the bucket is versioned and expires each dump after DumpRetentionDays", func(t *testing.T) {
		if v, _ := b["VersioningConfiguration"].(map[string]any); v["Status"] != "Enabled" {
			t.Errorf("VersioningConfiguration = %v", b["VersioningConfiguration"])
		}
		lc, _ := b["LifecycleConfiguration"].(map[string]any)
		rules, _ := lc["Rules"].([]any)
		found := false
		for _, r := range rules {
			rule, _ := r.(map[string]any)
			if rule["Status"] != "Enabled" || !reflect.DeepEqual(rule["ExpirationInDays"], qa070Ref("DumpRetentionDays")) {
				continue
			}
			// A rule that applies to every object: no prefix or tag filter.
			if _, ok := rule["Prefix"]; ok {
				continue
			}
			if _, ok := rule["TagFilters"]; ok {
				continue
			}
			found = true
		}
		if !found {
			t.Errorf("no enabled rule expires every object after Ref DumpRetentionDays: %v", rules)
		}
	})

	t.Run("AC-62/the bucket's policy denies every request not over TLS, on the bucket and its objects", func(t *testing.T) {
		policies := tpl.ofType("AWS::S3::BucketPolicy")
		if !slices.Equal(policies, []string{"DumpBucketPolicy"}) {
			t.Fatalf("bucket policies = %q, want DumpBucketPolicy", policies)
		}
		p := tpl.props("DumpBucketPolicy")
		if !reflect.DeepEqual(p["Bucket"], qa070Ref("DumpBucket")) {
			t.Errorf("DumpBucketPolicy is for %v", p["Bucket"])
		}
		doc, _ := p["PolicyDocument"].(map[string]any)
		found := false
		for _, s := range qa070AsList(doc["Statement"]) {
			st, _ := s.(map[string]any)
			if st["Effect"] == "Allow" {
				t.Errorf("the bucket policy allows %v", st)
			}
			if st["Effect"] != "Deny" || st["Principal"] != "*" || st["Action"] != "s3:*" {
				continue
			}
			cond, _ := st["Condition"].(map[string]any)
			boolean, _ := cond["Bool"].(map[string]any)
			if boolean["aws:SecureTransport"] != "false" && boolean["aws:SecureTransport"] != false {
				continue
			}
			res := qa070AsList(st["Resource"])
			if slices.ContainsFunc(res, func(v any) bool { return reflect.DeepEqual(v, qa070GetAtt("DumpBucket", "Arn")) }) &&
				slices.ContainsFunc(res, func(v any) bool { return reflect.DeepEqual(v, qa070Sub("${DumpBucket.Arn}/*")) }) {
				found = true
			}
		}
		if !found {
			t.Errorf("no statement denies s3:* to * on the bucket and its objects when aws:SecureTransport is false: %v", doc)
		}
	})
}

// AC-62 and AC-60: the server takes 80 and 443 from anywhere and nothing
// else, and the database takes 5432 from the server only.
func TestAC62QA070TheSecurityGroups(t *testing.T) {
	tpl := qa070Read(t)
	if got := tpl.ofType("AWS::EC2::SecurityGroup"); !slices.Equal(got, []string{"DatabaseSecurityGroup", "ServerSecurityGroup"}) {
		t.Errorf("security groups = %q", got)
	}
	for _, typ := range []string{"AWS::EC2::SecurityGroupIngress", "AWS::EC2::SecurityGroupEgress", "AWS::EC2::NetworkAclEntry"} {
		if got := tpl.ofType(typ); len(got) > 0 {
			t.Errorf("%s resources %q open more than the groups say", typ, got)
		}
	}
	rules := func(name string) []map[string]any {
		var out []map[string]any
		for _, r := range qa070AsList(tpl.props(name)["SecurityGroupIngress"]) {
			m, _ := r.(map[string]any)
			out = append(out, m)
		}
		return out
	}

	t.Run("AC-62/the server's group takes only 80 and 443, over IPv4 and IPv6, and no SSH", func(t *testing.T) {
		got := map[string]bool{}
		for _, r := range rules("ServerSecurityGroup") {
			from, to := fmt.Sprint(r["FromPort"]), fmt.Sprint(r["ToPort"])
			cidr := fmt.Sprint(r["CidrIp"]) + fmt.Sprint(r["CidrIpv6"])
			if r["IpProtocol"] != "tcp" || from != to || (from != "80" && from != "443") {
				t.Errorf("the server's group takes %v", r)
			}
			got[from+" "+strings.ReplaceAll(cidr, "<nil>", "")] = true
		}
		want := map[string]bool{"80 0.0.0.0/0": true, "80 ::/0": true, "443 0.0.0.0/0": true, "443 ::/0": true}
		if !reflect.DeepEqual(got, want) {
			t.Errorf("the server's group takes %v, want %v", got, want)
		}
	})

	t.Run("AC-62/the database's group takes 5432 only from the server's group", func(t *testing.T) {
		got := rules("DatabaseSecurityGroup")
		want := []map[string]any{{"IpProtocol": "tcp", "FromPort": float64(5432), "ToPort": float64(5432), "SourceSecurityGroupId": qa070GetAtt("ServerSecurityGroup", "GroupId")}}
		if !reflect.DeepEqual(got, want) {
			t.Errorf("the database's group takes %v, want %v", got, want)
		}
	})

	t.Run("AC-62/the server uses only its own group", func(t *testing.T) {
		s := tpl.props("Server")
		if want := []any{qa070GetAtt("ServerSecurityGroup", "GroupId")}; !reflect.DeepEqual(s["SecurityGroupIds"], want) {
			t.Errorf("Server's SecurityGroupIds = %v", s["SecurityGroupIds"])
		}
		if _, ok := s["KeyName"]; ok {
			t.Errorf("Server has an SSH key pair, %v", s["KeyName"])
		}
	})

	t.Run("AC-62/no rule anywhere opens all ports or all protocols", func(t *testing.T) {
		for _, name := range []string{"ServerSecurityGroup", "DatabaseSecurityGroup"} {
			for _, k := range []string{"SecurityGroupIngress", "SecurityGroupEgress"} {
				for _, r := range qa070AsList(tpl.props(name)[k]) {
					m, _ := r.(map[string]any)
					if m == nil {
						continue
					}
					if p := fmt.Sprint(m["IpProtocol"]); p == "-1" || p == "all" {
						t.Errorf("%s.%s has %v", name, k, m)
					}
				}
			}
		}
	})
}

// AC-62 and AC-60: the server's role may put dumps in the bucket, read the
// two app passwords and use Session Manager, and nothing else; not the RDS
// master secret.
func TestAC62QA070LeastPrivilege(t *testing.T) {
	tpl := qa070Read(t)
	if got := tpl.ofType("AWS::IAM::Role"); !slices.Equal(got, []string{"ServerRole"}) {
		t.Fatalf("roles = %q, want ServerRole", got)
	}
	for _, typ := range []string{"AWS::IAM::Policy", "AWS::IAM::ManagedPolicy", "AWS::IAM::User", "AWS::IAM::Group", "AWS::IAM::AccessKey", "AWS::IAM::RolePolicy"} {
		if got := tpl.ofType(typ); len(got) > 0 {
			t.Errorf("%s resources %q grant beyond the server's role", typ, got)
		}
	}
	role := tpl.props("ServerRole")

	t.Run("AC-62/only EC2 may assume the role", func(t *testing.T) {
		doc, _ := role["AssumeRolePolicyDocument"].(map[string]any)
		want := []any{map[string]any{"Effect": "Allow", "Principal": map[string]any{"Service": "ec2.amazonaws.com"}, "Action": "sts:AssumeRole"}}
		if !reflect.DeepEqual(doc["Statement"], want) {
			t.Errorf("AssumeRolePolicyDocument = %v", doc)
		}
	})

	t.Run("AC-62/the only managed policy is Session Manager's", func(t *testing.T) {
		want := []any{"arn:aws:iam::aws:policy/AmazonSSMManagedInstanceCore"}
		if !reflect.DeepEqual(role["ManagedPolicyArns"], want) {
			t.Errorf("ManagedPolicyArns = %v, want %v", role["ManagedPolicyArns"], want)
		}
		for _, k := range []string{"PermissionsBoundary", "Path"} {
			if v, ok := role[k]; ok {
				t.Logf("the role sets %s = %v", k, v)
			}
		}
	})

	t.Run("AC-62/inline grants are exactly s3:PutObject on the bucket's objects and secretsmanager:GetSecretValue on the two app passwords", func(t *testing.T) {
		type grant struct{ action, resource string }
		var got []grant
		for _, p := range qa070AsList(role["Policies"]) {
			pm, _ := p.(map[string]any)
			doc, _ := pm["PolicyDocument"].(map[string]any)
			for _, s := range qa070AsList(doc["Statement"]) {
				st, _ := s.(map[string]any)
				if st["Effect"] != "Allow" {
					continue
				}
				for _, k := range []string{"NotAction", "NotResource", "Principal"} {
					if _, ok := st[k]; ok {
						t.Errorf("statement %v uses %s", st["Sid"], k)
					}
				}
				for _, a := range qa070AsList(st["Action"]) {
					for _, r := range qa070AsList(st["Resource"]) {
						rj, _ := json.Marshal(r)
						got = append(got, grant{fmt.Sprint(a), string(rj)})
					}
				}
			}
		}
		js := func(v any) string { b, _ := json.Marshal(v); return string(b) }
		want := []grant{
			{"s3:PutObject", js(qa070Sub("${DumpBucket.Arn}/*"))},
			{"secretsmanager:GetSecretValue", js(qa070Ref("OwnerPassword"))},
			{"secretsmanager:GetSecretValue", js(qa070Ref("AppPassword"))},
		}
		less := func(a, b grant) int { return strings.Compare(a.action+a.resource, b.action+b.resource) }
		slices.SortFunc(got, less)
		slices.SortFunc(want, less)
		if !slices.Equal(got, want) {
			t.Errorf("grants =\n%v\nwant\n%v", got, want)
		}
		// The admin runs roles.sql with an operator's own credentials, so
		// the server may not read RDS's master secret (VEIN-070, Feedback,
		// Round 1).
		master := regexp.MustCompile(`MasterUserSecret`)
		for _, g := range got {
			if master.MatchString(g.resource) {
				t.Errorf("%s is granted on the RDS master secret, %s", g.action, g.resource)
			}
			if strings.Contains(g.action, "*") {
				t.Errorf("action %q has a wildcard", g.action)
			}
			if g.resource == `"*"` {
				t.Errorf("%s is granted on every resource", g.action)
			}
		}
	})

	t.Run("AC-62/the server's instance profile holds only that role", func(t *testing.T) {
		if got := tpl.ofType("AWS::IAM::InstanceProfile"); !slices.Equal(got, []string{"ServerInstanceProfile"}) {
			t.Errorf("instance profiles = %q", got)
		}
		if want := []any{qa070Ref("ServerRole")}; !reflect.DeepEqual(tpl.props("ServerInstanceProfile")["Roles"], want) {
			t.Errorf("ServerInstanceProfile's Roles = %v", tpl.props("ServerInstanceProfile")["Roles"])
		}
		if !reflect.DeepEqual(tpl.props("Server")["IamInstanceProfile"], qa070Ref("ServerInstanceProfile")) {
			t.Errorf("Server's IamInstanceProfile = %v", tpl.props("Server")["IamInstanceProfile"])
		}
	})
}

// AC-60: the server recovers onto new hardware when its host fails and
// reboots when it stops answering, keeping its fixed address and its disk.
func TestAC60QA070TheServerAutoRecovers(t *testing.T) {
	tpl := qa070Read(t)
	alarms := map[string]map[string]any{}
	for _, n := range tpl.ofType("AWS::CloudWatch::Alarm") {
		p := tpl.props(n)
		alarms[fmt.Sprint(p["MetricName"])] = p
	}
	if len(alarms) != 2 {
		t.Errorf("alarms on %d metrics, want 2", len(alarms))
	}
	for metric, action := range map[string]string{
		"StatusCheckFailed_System":   "arn:aws:automate:${AWS::Region}:ec2:recover",
		"StatusCheckFailed_Instance": "arn:aws:automate:${AWS::Region}:ec2:reboot",
	} {
		t.Run("AC-60/"+metric+" on the server triggers "+action[strings.LastIndex(action, ":")+1:], func(t *testing.T) {
			p := alarms[metric]
			if p == nil {
				t.Fatalf("no alarm watches %s", metric)
			}
			if p["Namespace"] != "AWS/EC2" {
				t.Errorf("Namespace = %v", p["Namespace"])
			}
			want := []any{map[string]any{"Name": "InstanceId", "Value": qa070Ref("Server")}}
			if !reflect.DeepEqual(p["Dimensions"], want) {
				t.Errorf("Dimensions = %v, want the Server only", p["Dimensions"])
			}
			if !reflect.DeepEqual(p["AlarmActions"], []any{qa070Sub(action)}) {
				t.Errorf("AlarmActions = %v, want %s", p["AlarmActions"], action)
			}
			if p["ComparisonOperator"] != "GreaterThanOrEqualToThreshold" || p["Threshold"] != float64(1) || p["Statistic"] != "Maximum" {
				t.Errorf("fires on %v %v %v, want Maximum >= 1", p["Statistic"], p["ComparisonOperator"], p["Threshold"])
			}
			if e, _ := p["EvaluationPeriods"].(float64); e < 1 {
				t.Errorf("EvaluationPeriods = %v", p["EvaluationPeriods"])
			}
			if v, ok := p["ActionsEnabled"]; ok && v != true {
				t.Errorf("ActionsEnabled = %v", v)
			}
		})
	}

	t.Run("AC-60/the server keeps a fixed address, an encrypted gp3 disk and IMDSv2 only", func(t *testing.T) {
		s := tpl.props("Server")
		if !reflect.DeepEqual(tpl.props("ServerAddressAssociation")["InstanceId"], qa070Ref("Server")) ||
			!reflect.DeepEqual(tpl.props("ServerAddressAssociation")["AllocationId"], qa070GetAtt("ServerAddress", "AllocationId")) {
			t.Errorf("ServerAddressAssociation = %v", tpl.props("ServerAddressAssociation"))
		}
		if m, _ := s["MetadataOptions"].(map[string]any); m["HttpTokens"] != "required" {
			t.Errorf("MetadataOptions = %v", s["MetadataOptions"])
		}
		disks := qa070AsList(s["BlockDeviceMappings"])
		for _, d := range disks {
			ebs, _ := d.(map[string]any)["Ebs"].(map[string]any)
			if ebs["Encrypted"] != true || ebs["VolumeType"] != "gp3" {
				t.Errorf("disk %v", d)
			}
		}
		if !reflect.DeepEqual(s["InstanceType"], qa070Ref("ServerInstanceType")) || !reflect.DeepEqual(s["ImageId"], qa070Ref("ServerImageId")) {
			t.Errorf("InstanceType %v, ImageId %v", s["InstanceType"], s["ImageId"])
		}
	})
}

// AC-62: no secret is in the template; passwords are generated in Secrets
// Manager or kept by RDS, and the outputs name them only by ARN.
func TestAC62QA070NoSecretInTheTemplate(t *testing.T) {
	tpl := qa070Read(t)

	t.Run("AC-62/no key that holds a secret has a literal value", func(t *testing.T) {
		secretKey := regexp.MustCompile(`(?i)password$|secretstring$|token$|accesskey|secretkey|privatekey`)
		qa070Walk("", tpl.doc, func(path, key string, value any) {
			if !secretKey.MatchString(key) {
				return
			}
			if _, literal := value.(string); literal {
				t.Errorf("%s.%s = %q", path, key, value)
			}
		})
	})

	t.Run("AC-62/nothing in the template looks like a credential or a key", func(t *testing.T) {
		cred := regexp.MustCompile(`AKIA[0-9A-Z]{16}|ASIA[0-9A-Z]{16}|-----BEGIN|aws_secret_access_key|\{\{resolve:`)
		if m := cred.FindAllString(tpl.raw, -1); len(m) > 0 {
			t.Errorf("pilot.json holds %q", m)
		}
		long := regexp.MustCompile(`^[A-Za-z0-9+=_-]{32,}$`)
		for _, s := range qa070Strings(tpl.doc) {
			if long.MatchString(s) {
				t.Errorf("pilot.json holds the token-like string %q", s)
			}
		}
		for name, p := range tpl.parameters {
			if _, ok := p["Default"]; ok && regexp.MustCompile(`(?i)password|secret|token`).MatchString(name) {
				t.Errorf("parameter %s has a default", name)
			}
		}
		if _, ok := tpl.props("Server")["UserData"]; ok {
			t.Logf("Server has UserData: %v", tpl.props("Server")["UserData"])
		}
	})

	t.Run("AC-62/the two passwords are generated by Secrets Manager", func(t *testing.T) {
		if got := tpl.ofType("AWS::SecretsManager::Secret"); !slices.Equal(got, []string{"AppPassword", "OwnerPassword"}) {
			t.Errorf("secrets = %q, want AppPassword and OwnerPassword", got)
		}
		for _, n := range []string{"OwnerPassword", "AppPassword"} {
			p := tpl.props(n)
			if _, ok := p["SecretString"]; ok {
				t.Errorf("%s sets SecretString", n)
			}
			g, _ := p["GenerateSecretString"].(map[string]any)
			if l, _ := g["PasswordLength"].(float64); l < 32 {
				t.Errorf("%s's generated length = %v", n, g["PasswordLength"])
			}
		}
	})

	t.Run("AC-62/the outputs name secrets only by ARN", func(t *testing.T) {
		outs, _ := tpl.doc["Outputs"].(map[string]any)
		for name, o := range outs {
			om, _ := o.(map[string]any)
			v, _ := json.Marshal(om["Value"])
			if strings.Contains(string(v), "SecretString") || strings.Contains(string(v), "resolve:") {
				t.Errorf("output %s = %s carries a secret's value", name, v)
			}
			if _, ok := om["Export"]; ok {
				t.Logf("output %s is exported", name)
			}
		}
	})
}

// AC-60 and AC-62: the parameters default to the plan's recommendations, and
// the ones that must be the human's choice have no default.
func TestAC60QA070TheParametersHaveTheRecommendedDefaults(t *testing.T) {
	tpl := qa070Read(t)
	for name, want := range map[string]map[string]any{
		"ServerInstanceType":    {"Default": "t4g.small"},
		"DatabaseInstanceClass": {"Default": "db.t4g.micro"},
		"DatabaseStorageGiB":    {"Type": "Number", "Default": float64(20)},
		"DatabaseBackupDays":    {"Type": "Number", "Default": float64(14), "MinValue": float64(7), "MaxValue": float64(35)},
		"DumpRetentionDays":     {"Type": "Number", "Default": float64(35)},
		"ServerImageId":         {"Type": "AWS::EC2::Image::Id"},
	} {
		t.Run("AC-60/"+name, func(t *testing.T) {
			p, ok := tpl.parameters[name]
			if !ok {
				t.Fatalf("there is no parameter %s", name)
			}
			for k, v := range want {
				if !reflect.DeepEqual(p[k], v) {
					t.Errorf("%s = %#v, want %#v", k, p[k], v)
				}
			}
			// A pinned image ID, passed on every deploy, so CloudFormation
			// never re-resolves "latest" and replaces the server (VEIN-070,
			// Feedback, Round 1).
			if _, ok := p["Default"]; ok && name == "ServerImageId" {
				t.Errorf("ServerImageId has a default, %v; want none", p["Default"])
			}
			if d, ok := p["Default"].(float64); ok {
				if lo, ok := p["MinValue"].(float64); ok && d < lo {
					t.Errorf("Default %v is below MinValue %v", d, lo)
				}
				if hi, ok := p["MaxValue"].(float64); ok && d > hi {
					t.Errorf("Default %v is above MaxValue %v", d, hi)
				}
			}
		})
	}

	t.Run("AC-60/DatabaseEngineVersion defaults to a PostgreSQL 17 version its pattern accepts", func(t *testing.T) {
		p := tpl.parameters["DatabaseEngineVersion"]
		pat, _ := p["AllowedPattern"].(string)
		def, _ := p["Default"].(string)
		re, err := regexp.Compile(pat)
		if err != nil || !re.MatchString(def) || !strings.HasPrefix(def, "17.") || re.MatchString("16.4") || re.MatchString("18.0") {
			t.Errorf("DatabaseEngineVersion: Default %q, AllowedPattern %q (%v)", def, pat, err)
		}
	})

	t.Run("AC-60/the VPC and subnets are the human's choice, with no default", func(t *testing.T) {
		for _, name := range []string{"VpcId", "ServerSubnetId", "DatabaseSubnetIds"} {
			p, ok := tpl.parameters[name]
			if !ok {
				t.Errorf("there is no parameter %s", name)
				continue
			}
			if _, ok := p["Default"]; ok {
				t.Errorf("%s has a default, %v", name, p["Default"])
			}
		}
	})

	t.Run("AC-60/every Ref and GetAtt names a parameter, a resource or a pseudo parameter", func(t *testing.T) {
		known := func(n string) bool {
			_, p := tpl.parameters[n]
			_, r := tpl.resources[n]
			return p || r || strings.HasPrefix(n, "AWS::")
		}
		qa070Walk("", tpl.doc, func(path, key string, value any) {
			switch key {
			case "Ref":
				if n, _ := value.(string); !known(n) {
					t.Errorf("%s: Ref %q names nothing", path, n)
				}
			case "Fn::GetAtt":
				l, _ := value.([]any)
				if len(l) != 2 {
					t.Errorf("%s: Fn::GetAtt %v", path, value)
					return
				}
				if _, ok := tpl.resources[fmt.Sprint(l[0])]; !ok {
					t.Errorf("%s: Fn::GetAtt names no resource %v", path, l[0])
				}
			case "Fn::Sub":
				s, _ := value.(string)
				for _, m := range regexp.MustCompile(`\$\{([^}.!]+)`).FindAllStringSubmatch(s, -1) {
					if !known(m[1]) {
						t.Errorf("%s: Fn::Sub names %q", path, m[1])
					}
				}
			}
		})
		for name := range tpl.parameters {
			if !strings.Contains(tpl.raw, `"Ref": "`+name+`"`) {
				t.Errorf("parameter %s is never used", name)
			}
		}
	})
}
