package db_test

import (
	"crypto/sha256"
	"encoding/hex"
	"io/fs"
	"path"
	"testing"

	"github.com/ChanatpakornS/Vein/src/server/internal/db"
)

// migrationPins holds the SHA-256 of every embedded migration. Migrate never
// runs or checks a file it has applied, so an edit to an applied file reaches
// only the databases that have not applied it yet and leaves them different
// from the rest with no error. A new migration adds its pin here, from
// `shasum -a 256 internal/db/migrations/<file>`; a pin never changes.
var migrationPins = map[string]string{
	"0001_tenancy.sql":               "20badd057a4d826fbead5fb6b923b6e8928c68908316f3007a1ebd2fe281a5d6",
	"0002_units.sql":                 "c1d9608a4db0282ac2607a7c40ea70a61b6d90f051e1f9b08d55f18aa00e108c",
	"0003_tracks.sql":                "0315328bec90fd781e281328be9687f6b474a8f70b2eaec0979188adcdb7d085",
	"0004_people.sql":                "bc6d6f82ae7452fd5a68038898ad078e6bc1e0b32135515ed1264077bf92fc65",
	"0005_harden_tenancy.sql":        "131838edcd5bdd2bbb047dc9b4b812d36fdc1093e7e8e94395c75a5423aac7ae",
	"0006_org_slugs.sql":             "b7d321a4c4b88c6f89a61a0d4c50b7b89801b66449e20cab0edb6ccd7a42e801",
	"0007_auth.sql":                  "f8973ad5b25601c621fa939f691ce1ab691e1ad67680ddf22e5fcf65312752c4",
	"0008_audit.sql":                 "c88b5033a42aac499be4f2968c47cb1441f2ee17fe2560d28886e86dc638fd85",
	"0009_rbac.sql":                  "f1eb0722940d21b77aa2d3ddf66963791333314b7879574ca94348f67dbb6d73",
	"0010_line.sql":                  "67ed21dbf2418a2b4884d84aa78c0dd53b544a09305e3d921349823ba846bc84",
	"0011_staff_id_case.sql":         "6607f5c027dafbafd03b7533ddfbaa88d05508cb92f65dbf4e91a41206eb5812",
	"0012_shift_types.sql":           "573f0b5d4ebdca2d7b3a42b73434205509352ee8dc4c405ebb2e865a801510e3",
	"0013_settings.sql":              "6232d6f53d191326f94378134aae7c6bb12bfe4520f35b71f5d34cf9123d15cb",
	"0014_setup_steps.sql":           "90633fb3b16d3989ba9aa1c65c7c28bbb689e4187805d29a6a6f9c6bc1c4cb21",
	"0015_rosters.sql":               "a9cf457916a8cd9438ed56e486098e04a4919eb1298eee361cf8512b239bba2a",
	"0016_notifications.sql":         "09e37d57773d63fb5c4e3b3c73830efc68bbf32452bcbb1f062e5bfed5883c8d",
	"0017_audit_targets.sql":         "604bebd3ee5c53866c93862d0ec59561ff9d783a8b5904bace6d2a6a387d5be7",
	"0018_rule_settings.sql":         "99c201980f2c4cebc080283623ca4258ecc9bef6da370acd02f56d326ddc144d",
	"0019_trading.sql":               "a3ed0f12cfc3cd2c97f5e0cc2739c31772c61c1c48e328669c879b88cd810b14",
	"0020_trade_sweep.sql":           "1d5eb6708e82c75ba7c72d00ddf15e5327225390361396540e51ac3e94a0365d",
	"0021_notice_delivery.sql":       "1d6caf0e09c58ca73dbab73112e68cbb036c53debc51c80b440d97d988fef506",
	"0022_pdpa.sql":                  "429ead27d4c500bd61188bb999bcc747ac92fd28593b462333208507ce67e0ba",
	"0023_keep_traded_shifts.sql":    "8bf090c44a4e5c300bb2e14f739a9c8f6861aa7ac2ee590628094b780a463c66",
	"0024_roster_change_notices.sql": "905248ce8c81d4ea3ed8ef662e7aaabaa49a4a7b7e3b79f76ac4ba3ca5f86e29",
	"0025_erase_audit_reasons.sql":   "cf7507ce8e9ce644ae30d289936de999f444f0fa7518097df180006e7f15f910",
	"0026_check_time_zones.sql":      "f76c40b9c401f9f76b2d15432daba0ff63c5b1da9b84eba18cd7c5b7bb461148",
	"0027_digest_zone_warning.sql":   "0afe2a15bcbed447359c3f12c33946dbe2f6a3fbe477edd1f7d95d22bf89f9e9",
	"0028_expired_sign_ins.sql":      "e4a8c57027408dd1fc4e002793f0e3136aeb747cc6380582a1fd9347d1b7c5ea",
}

func TestEmbeddedMigrationsMatchTheirPins(t *testing.T) {
	names, err := fs.Glob(db.Migrations, "migrations/*.sql")
	if err != nil {
		t.Fatal(err)
	}
	seen := map[string]bool{}
	for _, name := range names {
		file := path.Base(name)
		seen[file] = true
		body, err := fs.ReadFile(db.Migrations, name)
		if err != nil {
			t.Fatal(err)
		}
		sum := sha256.Sum256(body)
		got := hex.EncodeToString(sum[:])
		want, pinned := migrationPins[file]
		switch {
		case !pinned:
			t.Errorf("%s has no pin; add %q to migrationPins", file, got)
		case got != want:
			t.Errorf("%s has SHA-256 %s, pinned %s: an applied migration must never change; put the change in a new file", file, got, want)
		}
	}
	for file := range migrationPins {
		if !seen[file] {
			t.Errorf("migrationPins lists %s, which is not embedded; a migration is never removed", file)
		}
	}
}
