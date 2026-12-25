package sessions

const GenerationIndex = "CREATE INDEX IF NOT EXISTS session_generation ON desk_connections(thread,generation)"
