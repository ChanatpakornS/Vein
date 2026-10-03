package db

// MigrateFS runs the migrator on the files under migrations/ in fsys instead
// of the embedded migrations, so tests can make a migration fail.
var MigrateFS = migrate

// MigrateLockID is the advisory lock key the migrator holds while it runs.
const MigrateLockID = migrateLockID

// Migrations is the embedded migration files Migrate applies.
var Migrations = migrations
