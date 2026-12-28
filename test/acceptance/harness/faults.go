//go:build acceptance

package harness

import (
	"fmt"

	"gorm.io/gorm"
)

const FaultsTable = "acceptance_faults"

func installFaults(db *gorm.DB) error {
	statements := []string{
		`CREATE TABLE IF NOT EXISTS acceptance_faults (user_id varchar NOT NULL, description varchar NOT NULL)`,
		`CREATE OR REPLACE FUNCTION acceptance_fail_on_fault() RETURNS trigger LANGUAGE plpgsql AS $$
		BEGIN
			IF EXISTS (SELECT 1 FROM acceptance_faults f WHERE f.user_id = NEW.user_id AND f.description = NEW.description) THEN
				RAISE EXCEPTION 'acceptance fault while saving %', NEW.description;
			END IF;
			RETURN NEW;
		END $$`,
		`DROP TRIGGER IF EXISTS acceptance_fault ON movements`,
		`CREATE TRIGGER acceptance_fault BEFORE INSERT ON movements FOR EACH ROW EXECUTE FUNCTION acceptance_fail_on_fault()`,
	}
	for _, statement := range statements {
		if err := db.Exec(statement).Error; err != nil {
			return fmt.Errorf("installing database faults: %w", err)
		}
	}
	return nil
}

func removeFaults(db *gorm.DB) {
	db.Exec(`DROP TRIGGER IF EXISTS acceptance_fault ON movements`)
	db.Exec(`DROP FUNCTION IF EXISTS acceptance_fail_on_fault()`)
	db.Exec(`DROP TABLE IF EXISTS acceptance_faults`)
}
