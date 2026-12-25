package resources

const JobsSchema = `CREATE TABLE IF NOT EXISTS resource_jobs(
 job TEXT PRIMARY KEY, owner TEXT NOT NULL, started INTEGER NOT NULL DEFAULT(unixepoch()))`
