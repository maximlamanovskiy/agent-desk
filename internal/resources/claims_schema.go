package resources

const ClaimsSchema = `CREATE TABLE IF NOT EXISTS resource_claims(
 seq INTEGER PRIMARY KEY, id TEXT UNIQUE NOT NULL, name TEXT NOT NULL,
 owner TEXT NOT NULL, generation INTEGER NOT NULL, kind TEXT NOT NULL, reason TEXT NOT NULL,
 started INTEGER NOT NULL DEFAULT(unixepoch()))`
