-- Growth-quality lens (issue #71). Analyst-sourced inputs are versioned per
-- asset: a draft is never used until the investor approves it.
CREATE TABLE lens_inputs (
    id         INTEGER PRIMARY KEY AUTOINCREMENT,
    asset_id   INTEGER NOT NULL REFERENCES assets (id) ON DELETE CASCADE,
    version    INTEGER NOT NULL,
    status     TEXT    NOT NULL DEFAULT 'draft' CHECK (status IN ('draft', 'approved', 'discarded')),
    -- JSON: engine.AnalystInputs, every number carrying its source.
    inputs     TEXT    NOT NULL,
    created_at TEXT    NOT NULL,
    approved_at TEXT   NOT NULL DEFAULT '',
    UNIQUE (asset_id, version)
);
CREATE INDEX lens_inputs_asset ON lens_inputs (asset_id, status, id);

-- One row per evaluation, kept for history.
CREATE TABLE lens_results (
    id           INTEGER PRIMARY KEY AUTOINCREMENT,
    asset_id     INTEGER NOT NULL REFERENCES assets (id) ON DELETE CASCADE,
    inputs_id    INTEGER REFERENCES lens_inputs (id),
    evaluated_at TEXT    NOT NULL,
    status       TEXT    NOT NULL CHECK (status IN ('evaluated', 'not_evaluated')),
    verdict      TEXT    NOT NULL DEFAULT '',
    -- JSON: engine.LensResult.
    result       TEXT    NOT NULL
);
CREATE INDEX lens_results_asset ON lens_results (asset_id, id);
