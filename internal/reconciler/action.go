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

func (a ActionType) CreateAction(migration *domains.Migration) *Action {
	return &Action{
		Type:      a,
		Migration: migration,
	}
}

// Action represents a single reconciliation action
type Action struct {
	Type      ActionType
	Migration *domains.Migration
}

// String returns human-readable description of action
func (a *Action) String() string {
	switch a.Type {
	case ActionTypeAddToChangelog:
		return fmt.Sprintf("[+] Add %s to changelog", a.Migration.Name)
	case ActionTypeUpdateChangelog:
		return fmt.Sprintf("[~] Update hash for %s in changelog", a.Migration.Name)
	case ActionTypeApplyMigration:
		return fmt.Sprintf("[>] Apply migration %s", a.Migration.Name)
	case ActionTypeRollbackMigration:
		return fmt.Sprintf("[<] Rollback migration %s", a.Migration.Name)
	default:
		return fmt.Sprintf("[?] Unknown action for %s", a.Migration.Name)
	}
}
