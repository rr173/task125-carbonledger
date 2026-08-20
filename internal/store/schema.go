package store

// schemaSQL is the idempotent DDL applied on Open. All tables are CREATEd IF
// NOT EXISTS so reopening an existing database (the recovery path) preserves
// persisted state. The schema spans the core allowance ledger plus the
// auxiliary registries: emission-factor library, offset-credit registry,
// third-party verifiers, audit log, and net-zero targets.
const schemaSQL = `
CREATE TABLE IF NOT EXISTS meta (
	key   TEXT PRIMARY KEY,
	value TEXT NOT NULL
);

CREATE TABLE IF NOT EXISTS facilities (
	id                  INTEGER PRIMARY KEY AUTOINCREMENT,
	code                TEXT NOT NULL UNIQUE,
	name                TEXT NOT NULL,
	scheme              TEXT NOT NULL,
	sector              TEXT NOT NULL DEFAULT '',
	baseline_emission   INTEGER NOT NULL DEFAULT 0,
	alloc_method        TEXT NOT NULL,
	alloc_rate          INTEGER NOT NULL DEFAULT 100,
	bank_cap_pct        INTEGER NOT NULL DEFAULT 0,
	borrow_term         INTEGER NOT NULL DEFAULT 1,
	gwp_version         TEXT NOT NULL DEFAULT 'AR5',
	penalty_per_ton     INTEGER NOT NULL DEFAULT 0,
	penalty_floor       INTEGER NOT NULL DEFAULT 0,
	created_at          TEXT NOT NULL
);
CREATE INDEX IF NOT EXISTS idx_facilities_scheme ON facilities(scheme);

CREATE TABLE IF NOT EXISTS emission_sources (
	id              INTEGER PRIMARY KEY AUTOINCREMENT,
	facility_id     INTEGER NOT NULL,
	scope           INTEGER NOT NULL,
	gas             TEXT NOT NULL,
	activity_unit   TEXT NOT NULL DEFAULT '',
	emission_factor INTEGER NOT NULL,
	needs_gwp       INTEGER NOT NULL DEFAULT 0,
	gwp_version     TEXT NOT NULL DEFAULT '',
	created_at      TEXT NOT NULL,
	FOREIGN KEY (facility_id) REFERENCES facilities(id)
);
CREATE INDEX IF NOT EXISTS idx_sources_facility ON emission_sources(facility_id);

CREATE TABLE IF NOT EXISTS activity_records (
	id                INTEGER PRIMARY KEY AUTOINCREMENT,
	source_id         INTEGER NOT NULL,
	facility_id       INTEGER NOT NULL,
	year              INTEGER NOT NULL,
	activity_value    INTEGER NOT NULL,
	computed_emission INTEGER NOT NULL,
	recorded_at       TEXT NOT NULL,
	UNIQUE(source_id, year),
	FOREIGN KEY (source_id) REFERENCES emission_sources(id)
);
CREATE INDEX IF NOT EXISTS idx_activity_facility_year ON activity_records(facility_id, year);

CREATE TABLE IF NOT EXISTS emission_results (
	facility_id INTEGER NOT NULL,
	year        INTEGER NOT NULL,
	scope1      INTEGER NOT NULL DEFAULT 0,
	scope2      INTEGER NOT NULL DEFAULT 0,
	scope3      INTEGER NOT NULL DEFAULT 0,
	total_co2e  INTEGER NOT NULL DEFAULT 0,
	computed_at TEXT NOT NULL DEFAULT '',
	PRIMARY KEY (facility_id, year)
);

CREATE TABLE IF NOT EXISTS allowances (
	id          INTEGER PRIMARY KEY AUTOINCREMENT,
	facility_id INTEGER NOT NULL,
	year        INTEGER NOT NULL,
	origin      TEXT NOT NULL,
	quantity    INTEGER NOT NULL,
	status      TEXT NOT NULL,
	created_at  TEXT NOT NULL
);
CREATE INDEX IF NOT EXISTS idx_allowances_fac_year_status ON allowances(facility_id, year, status);
CREATE INDEX IF NOT EXISTS idx_allowances_fac_origin ON allowances(facility_id, origin);

-- A retired allowance can be consumed by reconciliation, banking, or a trade.
-- Keep that reason beside the allowance row so reopening a compliance year can
-- restore only the reconciliation consumption it is meant to undo.
CREATE TABLE IF NOT EXISTS allowance_retirements (
	allowance_id INTEGER PRIMARY KEY,
	reason       TEXT NOT NULL,
	quantity     INTEGER NOT NULL,
	created_at   TEXT NOT NULL,
	FOREIGN KEY (allowance_id) REFERENCES allowances(id)
);

CREATE TABLE IF NOT EXISTS ledger_entries (
	id          INTEGER PRIMARY KEY AUTOINCREMENT,
	facility_id INTEGER NOT NULL,
	year        INTEGER NOT NULL,
	direction   TEXT NOT NULL,
	kind        TEXT NOT NULL,
	quantity    INTEGER NOT NULL,
	ref_id      INTEGER NOT NULL DEFAULT 0,
	created_at  TEXT NOT NULL
);
CREATE INDEX IF NOT EXISTS idx_ledger_fac_year ON ledger_entries(facility_id, year);

CREATE TABLE IF NOT EXISTS trades (
	id                 INTEGER PRIMARY KEY AUTOINCREMENT,
	buyer_facility_id  INTEGER NOT NULL,
	seller_facility_id INTEGER NOT NULL,
	year               INTEGER NOT NULL,
	quantity           INTEGER NOT NULL,
	price              INTEGER NOT NULL,
	status             TEXT NOT NULL,
	created_at         TEXT NOT NULL,
	settled_at         TEXT NOT NULL DEFAULT ''
);
CREATE INDEX IF NOT EXISTS idx_trades_status ON trades(status);

CREATE TABLE IF NOT EXISTS compliance_years (
	year                INTEGER NOT NULL,
	facility_id         INTEGER NOT NULL,
	status              TEXT NOT NULL,
	available_allowance INTEGER NOT NULL DEFAULT 0,
	total_emission      INTEGER NOT NULL DEFAULT 0,
	shortfall          INTEGER NOT NULL DEFAULT 0,
	penalty            INTEGER NOT NULL DEFAULT 0,
	closed_at          TEXT NOT NULL DEFAULT '',
	PRIMARY KEY (year, facility_id)
);

CREATE TABLE IF NOT EXISTS borrow_obligations (
	id          INTEGER PRIMARY KEY AUTOINCREMENT,
	facility_id INTEGER NOT NULL,
	borrow_year INTEGER NOT NULL,
	due_year    INTEGER NOT NULL,
	quantity    INTEGER NOT NULL,
	repaid      INTEGER NOT NULL DEFAULT 0,
	status      TEXT NOT NULL,
	created_at  TEXT NOT NULL
);
CREATE INDEX IF NOT EXISTS idx_borrow_fac_status ON borrow_obligations(facility_id, status);
CREATE INDEX IF NOT EXISTS idx_borrow_fac_year ON borrow_obligations(facility_id, due_year);

CREATE TABLE IF NOT EXISTS gwp_table (
	gas        TEXT NOT NULL,
	gwp_version TEXT NOT NULL,
	value      INTEGER NOT NULL,
	PRIMARY KEY (gas, gwp_version)
);

CREATE TABLE IF NOT EXISTS ef_entries (
	id             INTEGER PRIMARY KEY AUTOINCREMENT,
	name           TEXT NOT NULL,
	fuel           TEXT NOT NULL DEFAULT '',
	activity_unit  TEXT NOT NULL DEFAULT '',
	emission_factor INTEGER NOT NULL,
	gas            TEXT NOT NULL DEFAULT 'co2',
	gwp_version    TEXT NOT NULL DEFAULT '',
	version        TEXT NOT NULL DEFAULT '',
	scope          INTEGER NOT NULL DEFAULT 1,
	superseded     INTEGER NOT NULL DEFAULT 0,
	created_at     TEXT NOT NULL,
	UNIQUE(name, version)
);
CREATE INDEX IF NOT EXISTS idx_ef_name ON ef_entries(name);
CREATE INDEX IF NOT EXISTS idx_ef_fuel ON ef_entries(fuel);

CREATE TABLE IF NOT EXISTS offset_projects (
	id            INTEGER PRIMARY KEY AUTOINCREMENT,
	registry_code TEXT NOT NULL UNIQUE,
	name          TEXT NOT NULL,
	methodology   TEXT NOT NULL DEFAULT '',
	country       TEXT NOT NULL DEFAULT '',
	vintage_year  INTEGER NOT NULL,
	total_issued  INTEGER NOT NULL DEFAULT 0,
	status        TEXT NOT NULL DEFAULT 'registered',
	created_at    TEXT NOT NULL
);
CREATE INDEX IF NOT EXISTS idx_offset_projects_status ON offset_projects(status);

CREATE TABLE IF NOT EXISTS offset_credits (
	id          INTEGER PRIMARY KEY AUTOINCREMENT,
	project_id  INTEGER NOT NULL,
	vintage_year INTEGER NOT NULL,
	quantity    INTEGER NOT NULL,
	retired     INTEGER NOT NULL DEFAULT 0,
	available   INTEGER NOT NULL,
	created_at  TEXT NOT NULL,
	FOREIGN KEY (project_id) REFERENCES offset_projects(id)
);
CREATE INDEX IF NOT EXISTS idx_offset_credits_project ON offset_credits(project_id);

CREATE TABLE IF NOT EXISTS offset_retirements (
	id          INTEGER PRIMARY KEY AUTOINCREMENT,
	credit_id   INTEGER NOT NULL,
	facility_id INTEGER NOT NULL,
	year        INTEGER NOT NULL,
	quantity    INTEGER NOT NULL,
	note        TEXT NOT NULL DEFAULT '',
	created_at  TEXT NOT NULL,
	FOREIGN KEY (credit_id) REFERENCES offset_credits(id)
);
CREATE INDEX IF NOT EXISTS idx_offset_ret_fac_year ON offset_retirements(facility_id, year);

CREATE TABLE IF NOT EXISTS verifiers (
	id           INTEGER PRIMARY KEY AUTOINCREMENT,
	code         TEXT NOT NULL UNIQUE,
	name         TEXT NOT NULL,
	accreditation TEXT NOT NULL DEFAULT '',
	active       INTEGER NOT NULL DEFAULT 1,
	created_at   TEXT NOT NULL
);

CREATE TABLE IF NOT EXISTS verification_statements (
	id          INTEGER PRIMARY KEY AUTOINCREMENT,
	facility_id INTEGER NOT NULL,
	year        INTEGER NOT NULL,
	verifier_id INTEGER NOT NULL,
	status      TEXT NOT NULL DEFAULT 'pending',
	opinion     TEXT NOT NULL DEFAULT '',
	note        TEXT NOT NULL DEFAULT '',
	created_at  TEXT NOT NULL,
	UNIQUE(facility_id, year)
);

CREATE TABLE IF NOT EXISTS audit_events (
	id          INTEGER PRIMARY KEY AUTOINCREMENT,
	facility_id INTEGER NOT NULL,
	year        INTEGER NOT NULL DEFAULT 0,
	actor       TEXT NOT NULL,
	kind        TEXT NOT NULL,
	detail      TEXT NOT NULL DEFAULT '',
	created_at  TEXT NOT NULL
);
CREATE INDEX IF NOT EXISTS idx_audit_fac_year ON audit_events(facility_id, year);

CREATE TABLE IF NOT EXISTS netzero_targets (
	id           INTEGER PRIMARY KEY AUTOINCREMENT,
	facility_id  INTEGER NOT NULL,
	base_year    INTEGER NOT NULL,
	base_emission INTEGER NOT NULL,
	target_year  INTEGER NOT NULL,
	target_emission INTEGER NOT NULL DEFAULT 0,
	linear_annual_reduction INTEGER NOT NULL DEFAULT 0,
	created_at   TEXT NOT NULL,
	UNIQUE(facility_id)
);
`

// Meta keys.
const (
	MetaKeySchemaVersion = "schema_version"
)
