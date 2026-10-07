package infrastructure

import (
	"context"

	"github.com/HappyLadySauceM/Knowledge-Core/internal/identity/domain"
	"github.com/HappyLadySauceM/Knowledge-Core/pkg/security/cryptoutil"
)

// Passwords bounds CPU-intensive Argon2 work and rejects overload without queuing.
// Passwords 限制 Argon2 运算并发，过载时拒绝而不排队。
type Passwords struct{ slots chan struct{} }

func NewPasswords() *Passwords { return &Passwords{slots: make(chan struct{}, 4)} }
func (p *Passwords) acquire(ctx context.Context) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	select {
	case p.slots <- struct{}{}:
		return nil
	default:
		return domain.ErrUnavailable
	}
}
func (p *Passwords) Hash(ctx context.Context, value string) (string, error) {
	if err := p.acquire(ctx); err != nil {
		return "", err
	}
	defer func() { <-p.slots }()
	return cryptoutil.HashPassword(value)
}
func (p *Passwords) Verify(ctx context.Context, encoded, value string) (bool, error) {
	if err := p.acquire(ctx); err != nil {
		return false, err
	}
	defer func() { <-p.slots }()
	if encoded == "" {
		encoded = cryptoutil.DummyPasswordHash()
	}
	tooLong := len(value) > domain.MaxPasswordBytes
	if tooLong {
		value = ""
	}
	ok, err := cryptoutil.VerifyPassword(encoded, value)
	return ok && !tooLong, err
}
