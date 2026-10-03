package domain

import (
	"errors"
	"testing"
	"time"
)

func TestEmailCommandValidatesTrustedDeliveryShape(t *testing.T) {
	now := time.Now().UTC()
	valid := EmailCommand{Template: TemplateEmailVerification, Recipient: "user@example.com", Variables: map[string]string{"action_url": "https://app.example.com/verify?token=secret"}, AvailableAt: now, ExpiresAt: now.Add(time.Hour)}
	if err := valid.Validate(now); err != nil {
		t.Fatalf("valid email command rejected: %v", err)
	}
	invalid := valid
	invalid.Variables = map[string]string{"action_url": "http://attacker.example.com/token"}
	if err := invalid.Validate(now); !errors.Is(err, ErrInvalidEmailCommand) {
		t.Fatalf("unsafe action URL error = %v, want %v", err, ErrInvalidEmailCommand)
	}
	invalid = valid
	invalid.Recipient = "user@example.com\r\nBcc: victim@example.com"
	if err := invalid.Validate(now); !errors.Is(err, ErrInvalidEmailCommand) {
		t.Fatalf("recipient header injection error = %v, want %v", err, ErrInvalidEmailCommand)
	}
}

func TestEmailCommandRejectsCallerOwnedTemplateVariables(t *testing.T) {
	now := time.Now().UTC()
	base := EmailCommand{Template: TemplateEmailVerification, Recipient: "user@example.com", AvailableAt: now, ExpiresAt: now.Add(time.Hour)}
	for name, variables := range map[string]map[string]string{
		"caller supplied ttl": {
			"action_url": "https://app.example.com/verify?token=secret",
			"ttl":        "48 hours",
		},
		"unknown variable": {
			"action_url": "https://app.example.com/verify?token=secret",
			"custom":     "value",
		},
	} {
		t.Run(name, func(t *testing.T) {
			command := base
			command.Variables = variables
			if err := command.Validate(now); !errors.Is(err, ErrInvalidEmailCommand) {
				t.Fatalf("Validate() error = %v, want %v", err, ErrInvalidEmailCommand)
			}
		})
	}
}

func TestRetryDelayUsesBoundedBackoff(t *testing.T) {
	attempts := []int{0, 1, 2, 3, 4, 5, 6, 7}
	want := []time.Duration{30 * time.Second, 30 * time.Second, 2 * time.Minute, 5 * time.Minute, 10 * time.Minute, 15 * time.Minute, 15 * time.Minute, 15 * time.Minute}
	for i, attempt := range attempts {
		if got := RetryDelay(attempt); got != want[i] {
			t.Errorf("RetryDelay(%d) = %s, want %s", attempt, got, want[i])
		}
	}
	if MaxDeliveryAttempts != len(retryDelays)+1 {
		t.Fatalf("maximum attempts = %d, want initial send plus %d retries", MaxDeliveryAttempts, len(retryDelays))
	}
}
