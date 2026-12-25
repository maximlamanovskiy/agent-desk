package resources

const ClaimIndex = "CREATE INDEX IF NOT EXISTS resource_order ON resource_claims(name,kind,seq)"
