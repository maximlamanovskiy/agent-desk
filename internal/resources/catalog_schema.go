package resources

const Schema = `CREATE TABLE IF NOT EXISTS resources(
 name TEXT PRIMARY KEY, description TEXT NOT NULL, capacity INTEGER NOT NULL CHECK(capacity>0),
 revision INTEGER NOT NULL DEFAULT (random() & 9007199254740991))`
