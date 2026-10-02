package infrastructure

import (
	"context"
	"crypto/tls"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/mail"
	"net/smtp"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/HappyLadySauceM/Knowledge-Core/internal/identity/application"
)

type SMTPMailer struct {
	host                     string
	port                     int
	username, password, from string
	timeout                  time.Duration
}

// NewSMTPMailer creates a STARTTLS-only SMTP transport.
// NewSMTPMailer 创建强制使用 STARTTLS 的 SMTP 传输。
func NewSMTPMailer(host string, port int, username, password, from string) *SMTPMailer {
	return &SMTPMailer{host: host, port: port, username: username, password: password, from: from, timeout: 10 * time.Second}
}

// Send delivers one plain-text message over authenticated TLS with a bounded deadline.
// Send 通过带认证的 TLS 在有界期限内发送纯文本邮件。
func (m *SMTPMailer) Send(ctx context.Context, to, subject, body string) error {
	toAddress, err := mail.ParseAddress(to)
	if err != nil {
		return errors.New("invalid mail recipient")
	}
	fromAddress, err := mail.ParseAddress(m.from)
	if err != nil {
		return errors.New("invalid mail sender")
	}
	deadline := time.Now().Add(m.timeout)
	if d, ok := ctx.Deadline(); ok && d.Before(deadline) {
		deadline = d
	}
	conn, err := (&net.Dialer{Timeout: m.timeout}).DialContext(ctx, "tcp", net.JoinHostPort(m.host, strconv.Itoa(m.port)))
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
	client, err := smtp.NewClient(conn, m.host)
	if err != nil {
		return fmt.Errorf("start SMTP client: %w", err)
	}
	defer client.Close()
	if ok, _ := client.Extension("STARTTLS"); !ok {
		return errors.New("SMTP server does not support STARTTLS")
	}
	if err := client.StartTLS(&tls.Config{ServerName: m.host, MinVersion: tls.VersionTLS12}); err != nil {
		return fmt.Errorf("secure SMTP connection: %w", err)
	}
	if m.username != "" {
		if err := client.Auth(smtp.PlainAuth("", m.username, m.password, m.host)); err != nil {
			return fmt.Errorf("authenticate SMTP client: %w", err)
		}
	}
	if err := client.Mail(fromAddress.Address); err != nil {
		return fmt.Errorf("set SMTP sender: %w", err)
	}
	if err := client.Rcpt(toAddress.Address); err != nil {
		return fmt.Errorf("set SMTP recipient: %w", err)
	}
	w, err := client.Data()
	if err != nil {
		return fmt.Errorf("start SMTP message: %w", err)
	}
	message := []byte("From: " + fromAddress.String() + "\r\nTo: " + toAddress.String() + "\r\nSubject: " + subject + "\r\nMIME-Version: 1.0\r\nContent-Type: text/plain; charset=UTF-8\r\n\r\n" + strings.ReplaceAll(body, "\n", "\r\n"))
	if _, err = w.Write(message); err != nil {
		_ = w.Close()
		return fmt.Errorf("write SMTP message: %w", err)
	}
	if err = w.Close(); err != nil {
		return fmt.Errorf("finish SMTP message: %w", err)
	}
	return client.Quit()
}

type GitHubClient struct {
	clientID, secret, callback string
	http                       *http.Client
}

func NewGitHubClient(clientID, secret, callback string) *GitHubClient {
	return &GitHubClient{clientID: clientID, secret: secret, callback: callback, http: &http.Client{Timeout: 8 * time.Second}}
}
func (g *GitHubClient) AuthorizationURL(state, challenge string) (string, error) {
	if g.clientID == "" {
		return "", errors.New("GitHub login is not configured")
	}
	q := url.Values{"client_id": {g.clientID}, "redirect_uri": {g.callback}, "scope": {"read:user user:email"}, "state": {state}, "code_challenge": {challenge}, "code_challenge_method": {"S256"}}
	return "https://github.com/login/oauth/authorize?" + q.Encode(), nil
}
func (g *GitHubClient) Exchange(ctx context.Context, code, verifier, scope string) (application.GitHubProfile, error) {
	form := url.Values{"client_id": {g.clientID}, "client_secret": {g.secret}, "code": {code}, "redirect_uri": {g.callback}, "code_verifier": {verifier}}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, "https://github.com/login/oauth/access_token", strings.NewReader(form.Encode()))
	if err != nil {
		return application.GitHubProfile{}, err
	}
	req.Header.Set("Accept", "application/json")
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	var token struct {
		AccessToken string `json:"access_token"`
		Error       string `json:"error"`
	}
	if err := g.doJSON(req, &token); err != nil {
		return application.GitHubProfile{}, fmt.Errorf("request GitHub access token: %w", err)
	}
	if token.AccessToken == "" {
		return application.GitHubProfile{}, errors.New("GitHub authorization was declined")
	}
	req, err = http.NewRequestWithContext(ctx, http.MethodGet, "https://api.github.com/user", nil)
	if err != nil {
		return application.GitHubProfile{}, err
	}
	req.Header.Set("Authorization", "Bearer "+token.AccessToken)
	req.Header.Set("Accept", "application/vnd.github+json")
	var profile struct {
		ID    int64  `json:"id"`
		Name  string `json:"name"`
		Login string `json:"login"`
	}
	if err := g.doJSON(req, &profile); err != nil {
		return application.GitHubProfile{}, fmt.Errorf("read GitHub profile: %w", err)
	}
	if profile.ID <= 0 {
		return application.GitHubProfile{}, errors.New("GitHub returned an invalid stable account identifier")
	}
	req, err = http.NewRequestWithContext(ctx, http.MethodGet, "https://api.github.com/user/emails", nil)
	if err != nil {
		return application.GitHubProfile{}, err
	}
	req.Header.Set("Authorization", "Bearer "+token.AccessToken)
	req.Header.Set("Accept", "application/vnd.github+json")
	var emails []struct {
		Email    string `json:"email"`
		Primary  bool   `json:"primary"`
		Verified bool   `json:"verified"`
	}
	if err := g.doJSON(req, &emails); err != nil {
		return application.GitHubProfile{}, fmt.Errorf("read GitHub verified email: %w", err)
	}
	for _, email := range emails {
		if email.Primary && email.Verified {
			name := profile.Name
			if name == "" {
				name = profile.Login
			}
			return application.GitHubProfile{Subject: strconv.FormatInt(profile.ID, 10), Email: strings.ToLower(strings.TrimSpace(email.Email)), Name: name, EmailVerified: true}, nil
		}
	}
	name := profile.Name
	if name == "" {
		name = profile.Login
	}
	return application.GitHubProfile{Subject: strconv.FormatInt(profile.ID, 10), Name: name}, nil
}
func (g *GitHubClient) doJSON(req *http.Request, target any) error {
	resp, err := g.http.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return fmt.Errorf("GitHub returned HTTP %d", resp.StatusCode)
	}
	decoder := json.NewDecoder(io.LimitReader(resp.Body, 1<<20))
	return decoder.Decode(target)
}
