package assembly

import (
	"context"
	collaboration "github.com/HappyLadySauceM/Knowledge-Core/internal/collaboration/application"
	contracts "github.com/HappyLadySauceM/Knowledge-Core/internal/collaboration/contracts"
)

type collaborationWindows struct{ ports collaboration.Transaction }

func (p collaborationWindows) CaptureWindow(ctx context.Context, r contracts.WindowRequest) (contracts.MessageWindow, error) {
	return collaboration.New(boundCollaborationWork{p.ports}).CaptureWindow(ctx, r)
}
func (p collaborationWindows) CheckWindow(ctx context.Context, w contracts.MessageWindow, actor string) error {
	return collaboration.New(boundCollaborationWork{p.ports}).CheckWindow(ctx, w, actor)
}
