package infrastructure

import (
	"context"
	"encoding/json"
	"errors"
	"github.com/HappyLadySauceM/Knowledge-Core/internal/notification/contracts"
	"github.com/HappyLadySauceM/Knowledge-Core/pkg/mail"
	"github.com/HappyLadySauceM/Knowledge-Core/pkg/security/cryptoutil"
	"gorm.io/gorm"
	"time"
)

type MailManager struct {
	DB      *gorm.DB
	Initial contracts.MailSettings
	Key     []byte
	Timeout time.Duration
	Relay   bool
	Tracer  mail.Tracer
}
type mailRow struct {
	ID      int
	Body    string
	Version int64
}

func (mailRow) TableName() string { return "notification_settings" }

var errMail = errors.New("invalid or unavailable mail configuration")

func (m *MailManager) read(ctx context.Context) (contracts.MailSettings, error) {
	var row mailRow
	var v contracts.MailSettings
	e := m.DB.WithContext(ctx).First(&row, 1).Error
	if e == gorm.ErrRecordNotFound {
		v = m.Initial
	} else if e != nil {
		return v, e
	} else {
		if len(m.Key) != 32 {
			return v, errMail
		}
		raw, e := cryptoutil.NewCrypto(m.Key).Open(row.Body)
		if e != nil {
			return v, e
		}
		if e = json.Unmarshal([]byte(raw), &v); e != nil {
			return v, e
		}
		v.Version = row.Version
	}
	v.Ready = len(m.Key) == 32
	v.HasPassword = v.Password != ""
	return v, nil
}
func (m *MailManager) Settings(ctx context.Context) (contracts.MailSettings, error) {
	v, e := m.read(ctx)
	v.Password = ""
	return v, e
}
func (m *MailManager) Enabled(ctx context.Context) bool {
	v, e := m.read(ctx)
	return e == nil && v.Enabled
}
func (m *MailManager) transport(v contracts.MailSettings) (*mail.SMTPTransport, error) {
	return mail.NewSMTPTransport(mail.SMTPOptions{Tracer: m.Tracer, Timeout: m.Timeout, Host: v.Host, Port: v.Port, ImplicitTLS: v.ImplicitTLS, Username: v.Username, Password: v.Password, From: v.From, SenderName: v.Name, AllowUnauthenticated: m.Relay && v.Host == m.Initial.Host && v.Username == ""})
}
func (m *MailManager) merge(ctx context.Context, v contracts.MailSettings) (contracts.MailSettings, error) {
	old, e := m.read(ctx)
	if e != nil || v.Version != old.Version {
		return v, errMail
	}
	if v.Password == "" && old.Host == v.Host && old.Username == v.Username && old.Port == v.Port {
		v.Password = old.Password
	}
	if !v.Enabled {
		v.Verify = false
		v.Recovery = false
		v.Alerts = false
	}
	return v, nil
}
func (m *MailManager) Save(ctx context.Context, in contracts.MailSettings) error {
	v, e := m.merge(ctx, in)
	if e != nil || len(m.Key) != 32 {
		return errMail
	}
	if v.Enabled {
		if _, e = m.transport(v); e != nil {
			return errMail
		}
	}
	b, e := json.Marshal(v)
	if e != nil {
		return e
	}
	enc, e := cryptoutil.NewCrypto(m.Key).Seal(string(b))
	if e != nil {
		return e
	}
	row := mailRow{1, enc, v.Version + 1}
	q := m.DB.WithContext(ctx)
	if v.Version == 0 {
		return q.Create(&row).Error
	}
	r := q.Where("version=?", v.Version).Updates(&row)
	if r.RowsAffected != 1 {
		return errMail
	}
	return r.Error
}
func (m *MailManager) Test(ctx context.Context, v contracts.MailSettings, to string) error {
	v, e := m.merge(ctx, v)
	if e != nil {
		return e
	}
	t, e := m.transport(v)
	if e != nil {
		return e
	}
	return t.Send(ctx, to, "KnowledgeCore SMTP test", "这是一封站点邮件配置测试邮件。")
}
func (m *MailManager) Send(ctx context.Context, to, subject, body string) error {
	v, e := m.read(ctx)
	if e != nil || !v.Enabled {
		return errMail
	}
	t, e := m.transport(v)
	if e != nil {
		return e
	}
	return t.Send(ctx, to, subject, body)
}

// CheckAccessKeyCreation prevents replacing a missing key while dependent ciphertext remains.
// CheckAccessKeyCreation 在仍有依赖旧密钥的密文时阻止生成替代密钥。
func (s *Store) CheckAccessKeyCreation(ctx context.Context, derivedPayload bool) error {
	db := s.db.WithContext(ctx)
	var count int64
	if err := db.Model(&mailRow{}).Count(&count).Error; err != nil {
		return errors.New("cannot check SMTP settings before generating access key")
	}
	if count != 0 {
		return errors.New("restore original access encryption key for SMTP settings")
	}
	if derivedPayload {
		return s.CheckQueuedKey(ctx, nil)
	}
	return nil
}

// CheckQueuedKey authenticates every retained payload without claiming or changing any delivery.
// CheckQueuedKey 逐条验证仍须保留的邮件载荷，不认领或更改任何投递。
func (s *Store) CheckQueuedKey(ctx context.Context, key []byte) error {
	db := s.db.WithContext(ctx)
	unavailable := errors.New("cannot check encrypted email queue")
	now, err := databaseNow(db)
	if err != nil {
		return unavailable
	}
	rows, err := db.Model(&outboxRow{}).
		Select("id, state, attempts, available_at, expires_at, locked_until, ciphertext").
		Where("state IN ?", []string{"pending", "sending"}).Rows()
	if err != nil {
		return unavailable
	}
	defer rows.Close()
	box := cryptoutil.NewCrypto(key)
	for rows.Next() {
		var row outboxRow
		if err := rows.Scan(&row.ID, &row.State, &row.Attempts, &row.AvailableAt, &row.ExpiresAt, &row.LockedUntil, &row.Ciphertext); err != nil {
			return unavailable
		}
		delivery, err := restoreDelivery(row)
		if err != nil {
			return unavailable
		}
		if delivery.CanExpire(now) {
			continue
		}
		if len(key) != 32 {
			return errors.New("restore original access or notification encryption key for queued email")
		}
		if _, err := box.Open(row.Ciphertext); err != nil {
			return errors.New("cannot authenticate queued email: check original encryption keys and queue integrity")
		}
	}
	if rows.Err() != nil {
		return unavailable
	}
	return nil
}
