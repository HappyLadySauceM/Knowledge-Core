// Package mail provides a bounded TLS SMTP transport.
// Package mail 提供有界且强制 TLS 的 SMTP 传输。
package mail

import (
	"context"
	"crypto/tls"
	"errors"
	"fmt"
	"io"
	"net"
	"net/mail"
	"net/smtp"
	"strconv"
	"strings"
	"time"
)

// SMTPOptions defines the SMTP endpoint, authentication mode, sender, and network deadline.
// SMTPOptions 定义 SMTP 地址、认证模式、发件人和网络截止时间。
type SMTPOptions struct {
	ImplicitTLS          bool
	SenderName           string
	Host                 string
	Port                 int
	Username             string
	Password             string
	From                 string
	AllowUnauthenticated bool
	Tracer               Tracer
	Timeout              time.Duration
}

// Tracer instruments sends without exposing telemetry SDK types.
// Tracer 观测发送过程，不暴露遥测 SDK 类型。
type Tracer interface {
	Start(context.Context, string) (context.Context, func(error))
}

// SMTPTransport sends plain-text messages over TLS-upgraded SMTP connections.
// SMTPTransport 通过升级为 TLS 的 SMTP 连接发送纯文本邮件。
type SMTPTransport struct {
	options SMTPOptions
	tracer  Tracer
}

// NewSMTPTransport validates the selected authentication mode and creates a TLS sender.
// NewSMTPTransport 校验指定的认证模式，并创建强制使用 TLS 的邮件发送器。
func NewSMTPTransport(options SMTPOptions) (*SMTPTransport, error) {
	if strings.ContainsAny(options.SenderName, "\r\n") || strings.TrimSpace(options.Host) == "" || strings.ContainsAny(options.Host, "\r\n \t") || options.Port < 1 || options.Port > 65535 || options.Timeout <= 0 {
		return nil, errors.New("invalid SMTP endpoint or timeout")
	}
	from, err := mail.ParseAddress(options.From)
	if err != nil || from.Address != options.From {
		return nil, errors.New("invalid SMTP sender address")
	}
	if options.AllowUnauthenticated {
		if options.Username != "" || options.Password != "" {
			return nil, errors.New("unauthenticated SMTP mode cannot include credentials")
		}
	} else if options.Username == "" || options.Password == "" {
		return nil, errors.New("SMTP username and password are required unless unauthenticated relay is explicitly enabled")
	}
	return &SMTPTransport{options: options, tracer: options.Tracer}, nil
}

// Send delivers one plain-text email and rejects invalid addresses or header injection.
// Send 发送一封纯文本邮件，并拒绝非法地址和邮件头注入。
func (m *SMTPTransport) Send(ctx context.Context, to, subject, body string) (retErr error) {
	if m == nil || ctx == nil || strings.ContainsAny(subject, "\r\n") {
		return errors.New("invalid email message")
	}
	if m.tracer != nil {
		var end func(error)
		ctx, end = m.tracer.Start(ctx, "send")
		defer func() { end(retErr) }()
	}
	toAddress, err := mail.ParseAddress(to)
	if err != nil || toAddress.Address != to {
		return errors.New("invalid mail recipient")
	}
	fromAddress, err := mail.ParseAddress(m.options.From)
	if err != nil {
		return errors.New("invalid mail sender")
	}
	deadline := time.Now().Add(m.options.Timeout)
	if d, ok := ctx.Deadline(); ok && d.Before(deadline) {
		deadline = d
	}
	conn, err := (&net.Dialer{Timeout: m.options.Timeout}).DialContext(ctx, "tcp", net.JoinHostPort(m.options.Host, strconv.Itoa(m.options.Port)))
	if err != nil {
		return fmt.Errorf("connect to SMTP server: %w", err)
	}
	defer conn.Close()
	if err := conn.SetDeadline(deadline); err != nil {
		return err
	}
	done := make(chan struct{})
	go func() {
		select {
		case <-ctx.Done():
			_ = conn.SetDeadline(time.Now())
		case <-done:
		}
	}()
	defer close(done)
	var channel net.Conn = conn
	if m.options.ImplicitTLS {
		channel = tls.Client(conn, &tls.Config{ServerName: m.options.Host, MinVersion: tls.VersionTLS12})
	}
	client, err := smtp.NewClient(channel, m.options.Host)
	if err != nil {
		return fmt.Errorf("start SMTP client: %w", err)
	}
	defer client.Close()
	if !m.options.ImplicitTLS {
		if ok, _ := client.Extension("STARTTLS"); !ok {
			return errors.New("SMTP server does not support STARTTLS")
		}
		if err := client.StartTLS(&tls.Config{ServerName: m.options.Host, MinVersion: tls.VersionTLS12}); err != nil {
			return fmt.Errorf("secure SMTP connection: %w", err)
		}
	}
	if !m.options.AllowUnauthenticated {
		if err := client.Auth(smtp.PlainAuth("", m.options.Username, m.options.Password, m.options.Host)); err != nil {
			return fmt.Errorf("authenticate SMTP client: %w", err)
		}
	}
	if err := client.Mail(fromAddress.Address); err != nil {
		return fmt.Errorf("set SMTP sender: %w", err)
	}
	if err := client.Rcpt(toAddress.Address); err != nil {
		return fmt.Errorf("set SMTP recipient: %w", err)
	}
	writer, err := client.Data()
	if err != nil {
		return fmt.Errorf("start SMTP message: %w", err)
	}
	fromAddress.Name = m.options.SenderName
	message := []byte("From: " + fromAddress.String() + "\r\nTo: " + toAddress.String() + "\r\nSubject: " + subject + "\r\nMIME-Version: 1.0\r\nContent-Type: text/plain; charset=UTF-8\r\n\r\n" + normalizeCRLF(body))
	if _, err = writer.Write(message); err != nil {
		return fmt.Errorf("write SMTP message: %w", errors.Join(err, writer.Close()))
	}
	if err := finishAcceptedSMTPData(writer, client.Quit); err != nil {
		return fmt.Errorf("finish SMTP message: %w", err)
	}
	return nil
}

func normalizeCRLF(value string) string {
	value = strings.ReplaceAll(value, "\r\n", "\n")
	value = strings.ReplaceAll(value, "\r", "\n")
	return strings.ReplaceAll(value, "\n", "\r\n")
}

func finishAcceptedSMTPData(writer io.WriteCloser, quit func() error) error {
	if err := writer.Close(); err != nil {
		return err
	}
	// DATA has been accepted; a QUIT failure must not cause duplicate delivery.
	// DATA 已被接受；QUIT 失败不得触发重复投递。
	_ = quit()
	return nil
}
