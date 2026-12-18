package questions

const Schema = `
CREATE TABLE IF NOT EXISTS q_topics(
 id TEXT PRIMARY KEY, owner TEXT NOT NULL, topic_key TEXT,
 title TEXT NOT NULL, context TEXT NOT NULL, archived INTEGER NOT NULL DEFAULT 0,
 revision INTEGER NOT NULL DEFAULT 0, UNIQUE(owner,topic_key));
CREATE TABLE IF NOT EXISTS q_questions(
 id TEXT PRIMARY KEY, topic_id TEXT NOT NULL, owner TEXT NOT NULL, question_key TEXT,
 original_author TEXT NOT NULL DEFAULT '', original_context TEXT NOT NULL DEFAULT '',
 text TEXT NOT NULL, impact TEXT NOT NULL, options TEXT NOT NULL, recommended TEXT NOT NULL,
 status TEXT NOT NULL DEFAULT 'open', waiting TEXT NOT NULL DEFAULT 'user',
 revision INTEGER NOT NULL DEFAULT 1, conflict INTEGER NOT NULL DEFAULT 0,
 draft TEXT NOT NULL DEFAULT '', draft_revision INTEGER NOT NULL DEFAULT 0,
 UNIQUE(owner,question_key));
CREATE INDEX IF NOT EXISTS q_topic ON q_questions(topic_id);
CREATE TABLE IF NOT EXISTS q_messages(
 seq INTEGER PRIMARY KEY AUTOINCREMENT, id TEXT UNIQUE NOT NULL, question_id TEXT NOT NULL,
 author TEXT NOT NULL, text TEXT NOT NULL, channel TEXT NOT NULL, delivery TEXT NOT NULL,
 created TEXT NOT NULL DEFAULT (strftime('%Y-%m-%dT%H:%M:%fZ','now')));
CREATE INDEX IF NOT EXISTS q_history ON q_messages(question_id,seq);
CREATE TABLE IF NOT EXISTS q_decisions(
 question_id TEXT NOT NULL, version INTEGER NOT NULL, previous INTEGER,
 message_id TEXT NOT NULL, author TEXT NOT NULL, channel TEXT NOT NULL,
 decision TEXT NOT NULL, limitations TEXT NOT NULL, PRIMARY KEY(question_id,version));
`
