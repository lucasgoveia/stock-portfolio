-- name: NextLensInputsVersion :one
SELECT CAST(COALESCE(MAX(version), 0) + 1 AS INTEGER) FROM lens_inputs WHERE asset_id = ?;

-- name: CreateLensInputs :one
INSERT INTO lens_inputs (asset_id, version, status, inputs, created_at)
VALUES (?, ?, 'draft', ?, ?)
RETURNING *;

-- name: GetLensInputs :one
SELECT * FROM lens_inputs WHERE id = ?;

-- name: ListLensInputsByAsset :many
SELECT * FROM lens_inputs WHERE asset_id = ? ORDER BY id DESC;

-- name: LatestApprovedLensInputs :one
SELECT * FROM lens_inputs WHERE asset_id = ? AND status = 'approved' ORDER BY id DESC LIMIT 1;

-- name: SetLensInputsStatus :one
UPDATE lens_inputs SET status = ?, approved_at = ? WHERE id = ? RETURNING *;

-- name: CreateLensResult :one
INSERT INTO lens_results (asset_id, inputs_id, evaluated_at, status, verdict, result)
VALUES (?, ?, ?, ?, ?, ?)
RETURNING *;

-- name: ListLensResultsByAsset :many
SELECT * FROM lens_results WHERE asset_id = ? ORDER BY id DESC;
