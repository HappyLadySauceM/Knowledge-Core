package domain

import "time"

type DeliveryState string

const (
	Pending DeliveryState = "pending"
	Sending DeliveryState = "sending"
	Sent    DeliveryState = "sent"
	Failed  DeliveryState = "failed"
)

type DeliverySnapshot struct {
	ID                     string
	State                  DeliveryState
	Attempts               int
	AvailableAt, ExpiresAt time.Time
	LockedUntil            *time.Time
}

// EmailDelivery protects state, expiry and attempt-generation transitions.
// EmailDelivery 保护投递状态、有效期和尝试代次变化。
type EmailDelivery struct{ state DeliverySnapshot }

// NewDelivery creates the initial pending state without accepting an attempt or lease from callers.
// NewDelivery 创建初始待发送状态，不接受调用方指定尝试次数或租约。
func NewDelivery(id string, available, expires time.Time) (EmailDelivery, error) {
	if !expires.After(available) {
		return EmailDelivery{}, ErrInvalidEmailCommand
	}
	return RestoreDelivery(DeliverySnapshot{ID: id, State: Pending, AvailableAt: available, ExpiresAt: expires})
}

func RestoreDelivery(v DeliverySnapshot) (EmailDelivery, error) {
	if v.ID == "" || v.Attempts < 0 || v.Attempts > MaxDeliveryAttempts || v.AvailableAt.IsZero() || v.ExpiresAt.IsZero() || (v.State != Pending && v.State != Sending && v.State != Sent && v.State != Failed) || (v.State == Sending && v.LockedUntil == nil) {
		return EmailDelivery{}, ErrInvalidEmailCommand
	}
	if v.LockedUntil != nil {
		n := *v.LockedUntil
		v.LockedUntil = &n
	}
	return EmailDelivery{state: v}, nil
}
func (d EmailDelivery) Snapshot() DeliverySnapshot {
	v := d.state
	if v.LockedUntil != nil {
		n := *v.LockedUntil
		v.LockedUntil = &n
	}
	return v
}
func (d *EmailDelivery) Claim(now time.Time, lease time.Duration) error {
	v := d.state
	if lease <= 0 || v.Attempts >= MaxDeliveryAttempts || !now.Before(v.ExpiresAt) || (v.State != Pending && v.State != Sending) || (v.State == Pending && now.Before(v.AvailableAt)) || (v.State == Sending && now.Before(*v.LockedUntil)) {
		return ErrLeaseLost
	}
	until := now.Add(lease)
	d.state.State = Sending
	d.state.Attempts++
	d.state.LockedUntil = &until
	return nil
}
func (d EmailDelivery) owns(attempt int, now time.Time) bool {
	return d.state.State == Sending && d.state.Attempts == attempt && d.state.LockedUntil != nil && now.Before(*d.state.LockedUntil)
}
func (d *EmailDelivery) Complete(attempt int, now time.Time) error {
	if !d.owns(attempt, now) {
		return ErrLeaseLost
	}
	d.state.State = Sent
	d.state.LockedUntil = nil
	return nil
}
func (d *EmailDelivery) Retry(attempt int, now time.Time, delay time.Duration) error {
	if delay <= 0 || !d.owns(attempt, now) {
		return ErrLeaseLost
	}
	d.state.LockedUntil = nil
	if d.state.Attempts >= MaxDeliveryAttempts || !now.Add(delay).Before(d.state.ExpiresAt) {
		d.state.State = Failed
	} else {
		d.state.State = Pending
		d.state.AvailableAt = now.Add(delay)
	}
	return nil
}

// CanExpire reports whether cleanup may discard the payload without interrupting a live lease.
// CanExpire 判断清理任务能否在不打断有效租约的情况下移除邮件载荷。
func (d EmailDelivery) CanExpire(now time.Time) bool {
	v := d.state
	expired := v.State == Pending && (!now.Before(v.ExpiresAt) || v.Attempts >= MaxDeliveryAttempts)
	exhausted := v.State == Sending && v.LockedUntil != nil && !now.Before(*v.LockedUntil) && (!now.Before(v.ExpiresAt) || v.Attempts >= MaxDeliveryAttempts)
	return expired || exhausted
}

func (d *EmailDelivery) Expire(now time.Time) error {
	if !d.CanExpire(now) {
		return ErrLeaseLost
	}
	d.state.State = Failed
	d.state.LockedUntil = nil
	return nil
}
