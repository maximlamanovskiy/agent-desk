package questions

const BlockingSchema = `CREATE TABLE IF NOT EXISTS q_blocked(
 question_id TEXT PRIMARY KEY, asked REAL NOT NULL DEFAULT(unixepoch('now','subsec')));`
