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

// CreateAction creates an action with no deploy tag.
func (a ActionType) CreateAction(migration *domains.Migration) *Action {
	return &Action{
		Type:      a,
		Tag:       "",
		Migration: migration,
	}
}

// CreateActionWithTag creates an action with a deploy tag.
func (a ActionType) CreateActionWithTag(tag string, migration *domains.Migration) *Action {
	return &Action{
		Type:      a,
		Tag:       tag,
		Migration: migration,
	}
}

// Action represents a single reconciliation action
type Action struct {
	Type      ActionType
	Tag       string // deploy tag (set at apply time, not from changelog)
	Migration *domains.Migration
}

// String returns human-readable description of action
func (a *Action) String() string {
	name := a.Migration.Name
	if a.Tag != "" {
		name = fmt.Sprintf("%s (tag: %s)", a.Migration.Name, a.Tag)
	}

	switch a.Type {
	case ActionTypeAddToChangelog:
		return fmt.Sprintf("[+] Add %s to changelog", name)
	case ActionTypeUpdateChangelog:
		return fmt.Sprintf("[~] Update hash for %s in changelog", name)
	case ActionTypeApplyMigration:
		return fmt.Sprintf("[>] Apply migration %s", name)
	case ActionTypeRollbackMigration:
		return fmt.Sprintf("[<] Rollback migration %s", name)
	default:
		return fmt.Sprintf("[?] Unknown action for %s", name)
	}
}
