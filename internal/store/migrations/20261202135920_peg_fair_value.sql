-- Disable the enforcement of foreign-keys constraints
PRAGMA foreign_keys = off;
-- Create "new_fair_values" table
CREATE TABLE `new_fair_values` (
  `id` integer NULL PRIMARY KEY AUTOINCREMENT,
  `asset_id` integer NOT NULL,
  `method` text NOT NULL,
  `value_per_share` text NOT NULL,
  `currency` text NOT NULL,
  `as_of` text NOT NULL,
  `inputs` text NOT NULL DEFAULT '{}',
  `sources` text NOT NULL DEFAULT '[]',
  `note` text NOT NULL DEFAULT '',
  `created_at` text NOT NULL,
  CONSTRAINT `0` FOREIGN KEY (`asset_id`) REFERENCES `assets` (`id`) ON UPDATE NO ACTION ON DELETE CASCADE,
  CHECK (method IN ('scenario_dcf', 'bazin', 'graham', 'manual', 'target_price', 'peg')),
  CHECK (currency IN ('BRL', 'USD'))
);
-- Copy rows from old table "fair_values" to new temporary table "new_fair_values"
INSERT INTO `new_fair_values` (`id`, `asset_id`, `method`, `value_per_share`, `currency`, `as_of`, `inputs`, `sources`, `note`, `created_at`) SELECT `id`, `asset_id`, `method`, `value_per_share`, `currency`, `as_of`, `inputs`, `sources`, `note`, `created_at` FROM `fair_values`;
-- Drop "fair_values" table after copying rows
DROP TABLE `fair_values`;
-- Rename temporary table "new_fair_values" to "fair_values"
ALTER TABLE `new_fair_values` RENAME TO `fair_values`;
-- Create index "fair_values_asset" to table: "fair_values"
CREATE INDEX `fair_values_asset` ON `fair_values` (`asset_id`, `as_of`, `id`);
-- Enable back the enforcement of foreign-keys constraints
PRAGMA foreign_keys = on;
