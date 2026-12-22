package storage

import (
	"agent-desk/internal/contract"
	"context"
	"database/sql"
)

const LanguageSchema = `CREATE TABLE IF NOT EXISTS panel_preferences(id INTEGER PRIMARY KEY CHECK(id=1),language TEXT NOT NULL)`

func Language(ctx context.Context, db *sql.DB) (string, error) {
	var lang string
	err := db.QueryRowContext(ctx, "SELECT language FROM panel_preferences WHERE id=1").Scan(&lang)
	if err == sql.ErrNoRows {
		return "en", nil
	}
	return lang, err
}

func setLanguage(ctx context.Context, tx *sql.Tx, lang string) (contract.Result, error) {
	if lang != "en" && lang != "ru" {
		return nil, contract.Fail("invalid_language")
	}
	_, err := tx.ExecContext(ctx, `INSERT INTO panel_preferences(id,language) VALUES(1,?)
 ON CONFLICT(id) DO UPDATE SET language=excluded.language`, lang)
	if err != nil {
		return nil, err
	}
	return contract.Result{"language": lang}, nil
}
