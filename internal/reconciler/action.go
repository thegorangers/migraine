package reconciler

import (
	"fmt"

	"github.com/thegorangers/migraine/internal/domains"
)

// ActionType defines the type of reconciliation action
type ActionType string

const (
	ActionTypeAddToChangelog    ActionType = "add_to_changelog"
	ActionTypeUpdateChangelog   ActionType = "update_changelog"
	ActionTypeApplyMigration    ActionType = "apply_migration"
	ActionTypeRollbackMigration ActionType = "rollback_migration"
)

func (a ActionType) CreateAction(tag string, migration *domains.Migration) *Action {
	return &Action{
		Type:      a,
		Tag:       tag,
		Migration: migration,
	}
}

// Action represents a single reconciliation action
type Action struct {
	Type      ActionType
	Tag       string // change-set tag (e.g., v1.0.0)
	Migration *domains.Migration
}

// String returns human-readable description of action
func (a *Action) String() string {
	switch a.Type {
	case ActionTypeAddToChangelog:
		return fmt.Sprintf("[+] Add %s/%s to changelog", a.Tag, a.Migration.Name)
	case ActionTypeUpdateChangelog:
		return fmt.Sprintf("[~] Update hash for %s/%s in changelog", a.Tag, a.Migration.Name)
	case ActionTypeApplyMigration:
		return fmt.Sprintf("[↑] Apply migration %s/%s", a.Tag, a.Migration.Name)
	case ActionTypeRollbackMigration:
		return fmt.Sprintf("[↓] Rollback migration %s/%s", a.Tag, a.Migration.Name)
	default:
		return fmt.Sprintf("[?] Unknown action for %s/%s", a.Tag, a.Migration.Name)
	}
}
