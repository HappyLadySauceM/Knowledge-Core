package application

import "github.com/HappyLadySauceM/Knowledge-Core/internal/execution/domain"

func completed(t domain.Task, ops []Operation) bool {
	d := t.Snapshot().Delegation
	targets := d.Targets
	action := d.Action
	if d.Kind == "document" {
		if d.Mode == "publish" {
			action = "publish"
		} else if d.Mode == "proposal" {
			action = "proposal"
		}
		if len(targets) == 0 {
			for _, op := range ops {
				if op.Action == "create" && op.TargetKind == "document" {
					targets = []string{op.TargetID}
					break
				}
			}
			if len(targets) == 0 {
				return false
			}
			if d.Mode != "publish" {
				action = "create"
			}
		}
	} else if action == "generate" {
		for _, op := range ops {
			if op.TargetKind == "attachment" && op.Action == "generate" {
				return true
			}
		}
		return false
	}
	for _, target := range targets {
		found := false
		for _, op := range ops {
			if op.TargetID == target && op.TargetKind == d.Kind && op.Action == action {
				found = true
				break
			}
		}
		if !found {
			return false
		}
	}
	return len(targets) > 0
}
