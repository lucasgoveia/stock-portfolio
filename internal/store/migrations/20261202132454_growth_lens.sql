-- Disable the enforcement of foreign-keys constraints
PRAGMA foreign_keys = off;
-- Create "new_assets" table
CREATE TABLE `new_assets` (
  `id` integer NULL PRIMARY KEY AUTOINCREMENT,
  `ticker` text NOT NULL,
  `name` text NOT NULL DEFAULT '',
  `market` text NOT NULL,
  `currency` text NOT NULL,
  `kind` text NOT NULL,
  `sleeve` text NOT NULL,
  `status` text NOT NULL DEFAULT 'watchlist',
  `benchmark` text NOT NULL,
  `cnpj` text NOT NULL DEFAULT '',
  `cik` text NOT NULL DEFAULT '',
  `underlying_asset_id` integer NULL,
  `bdr_ratio` text NOT NULL DEFAULT '',
  `premium` integer NOT NULL DEFAULT 0,
  `created_at` text NOT NULL DEFAULT (strftime('%Y-%m-%dT%H:%M:%SZ', 'now')),
  `updated_at` text NOT NULL DEFAULT (strftime('%Y-%m-%dT%H:%M:%SZ', 'now')),
  CONSTRAINT `0` FOREIGN KEY (`underlying_asset_id`) REFERENCES `assets` (`id`) ON UPDATE NO ACTION ON DELETE NO ACTION,
  CHECK (market IN ('B3', 'US')),
  CHECK (currency IN ('BRL', 'USD')),
  CHECK (kind IN ('stock', 'bdr', 'etf')),
  CHECK (sleeve IN ('core', 'tactical')),
  CHECK (status IN ('watchlist', 'holding', 'exited')),
  CHECK (benchmark IN ('IBOV', 'SP500')),
  CHECK (premium IN (0, 1))
);
-- Copy rows from old table "assets" to new temporary table "new_assets"
INSERT INTO `new_assets` (`id`, `ticker`, `name`, `market`, `currency`, `kind`, `sleeve`, `status`, `benchmark`, `cnpj`, `cik`, `underlying_asset_id`, `bdr_ratio`, `created_at`, `updated_at`) SELECT `id`, `ticker`, `name`, `market`, `currency`, `kind`, `sleeve`, `status`, `benchmark`, `cnpj`, `cik`, `underlying_asset_id`, `bdr_ratio`, `created_at`, `updated_at` FROM `assets`;
-- Drop "assets" table after copying rows
DROP TABLE `assets`;
-- Rename temporary table "new_assets" to "assets"
ALTER TABLE `new_assets` RENAME TO `assets`;
-- Create index "assets_market_ticker" to table: "assets"
CREATE UNIQUE INDEX `assets_market_ticker` ON `assets` (`market`, `ticker`);
-- Create "lens_inputs" table
CREATE TABLE `lens_inputs` (
  `id` integer NULL PRIMARY KEY AUTOINCREMENT,
  `asset_id` integer NOT NULL,
  `version` integer NOT NULL,
  `status` text NOT NULL DEFAULT 'draft',
  `inputs` text NOT NULL,
  `created_at` text NOT NULL,
  `approved_at` text NOT NULL DEFAULT '',
  CONSTRAINT `0` FOREIGN KEY (`asset_id`) REFERENCES `assets` (`id`) ON UPDATE NO ACTION ON DELETE CASCADE,
  CHECK (status IN ('draft', 'approved', 'discarded'))
);
-- Create index "lens_inputs_asset_id_version" to table: "lens_inputs"
CREATE UNIQUE INDEX `lens_inputs_asset_id_version` ON `lens_inputs` (`asset_id`, `version`);
-- Create index "lens_inputs_asset" to table: "lens_inputs"
CREATE INDEX `lens_inputs_asset` ON `lens_inputs` (`asset_id`, `status`, `id`);
-- Create "lens_results" table
CREATE TABLE `lens_results` (
  `id` integer NULL PRIMARY KEY AUTOINCREMENT,
  `asset_id` integer NOT NULL,
  `inputs_id` integer NULL,
  `evaluated_at` text NOT NULL,
  `status` text NOT NULL,
  `verdict` text NOT NULL DEFAULT '',
  `result` text NOT NULL,
  CONSTRAINT `0` FOREIGN KEY (`inputs_id`) REFERENCES `lens_inputs` (`id`) ON UPDATE NO ACTION ON DELETE NO ACTION,
  CONSTRAINT `1` FOREIGN KEY (`asset_id`) REFERENCES `assets` (`id`) ON UPDATE NO ACTION ON DELETE CASCADE,
  CHECK (status IN ('evaluated', 'not_evaluated'))
);
-- Create index "lens_results_asset" to table: "lens_results"
CREATE INDEX `lens_results_asset` ON `lens_results` (`asset_id`, `id`);
-- Enable back the enforcement of foreign-keys constraints
PRAGMA foreign_keys = on;
