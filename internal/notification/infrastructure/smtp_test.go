package infrastructure

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"io"
	"net"
	"strings"
	"testing"
	"time"
)

func TestSMTPTransportRequiresSTARTTLS(t *testing.T) {
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer listener.Close()
	serverDone := make(chan error, 1)
	go func() {
		connection, err := listener.Accept()
		if err != nil {
			serverDone <- err
			return
		}
		defer connection.Close()
		_ = connection.SetDeadline(time.Now().Add(2 * time.Second))
		reader := bufio.NewReader(connection)
		if _, err := connection.Write([]byte("220 localhost ESMTP\r\n")); err != nil {
			serverDone <- err
			return
		}
		command, err := reader.ReadString('\n')
		if err != nil {
			serverDone <- err
			return
		}
		if !strings.HasPrefix(strings.ToUpper(command), "EHLO ") {
			serverDone <- errors.New("SMTP client did not send EHLO")
			return
		}
		_, err = connection.Write([]byte("250-localhost\r\n250 SIZE 1024\r\n"))
		serverDone <- err
	}()

	_, portText, err := net.SplitHostPort(listener.Addr().String())
	if err != nil {
		t.Fatal(err)
	}
	var port int
	if _, err := fmt.Sscanf(portText, "%d", &port); err != nil {
		t.Fatal(err)
	}
	transport := newTestUnauthenticatedTransport(t, "127.0.0.1", port)
	err = transport.Send(context.Background(), "user@example.com", "Subject", "Body")
	if err == nil || !strings.Contains(err.Error(), "STARTTLS") {
		t.Fatalf("SMTP send error = %v, want STARTTLS requirement", err)
	}
	if serverErr := <-serverDone; serverErr != nil {
		t.Fatalf("SMTP test server failed: %v", serverErr)
	}
}

func TestSMTPTransportRejectsHeaderInjection(t *testing.T) {
	transport := newTestUnauthenticatedTransport(t, "127.0.0.1", 1)
	err := transport.Send(context.Background(), "user@example.com", "Subject\r\nBcc: victim@example.com", "Body")
	if err == nil || !strings.Contains(err.Error(), "invalid email message") {
		t.Fatalf("SMTP send error = %v, want invalid message error", err)
	}
}

func TestSMTPTransportHonorsContextDeadline(t *testing.T) {
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer listener.Close()
	serverDone := make(chan error, 1)
	go func() {
		connection, err := listener.Accept()
		if err != nil {
			serverDone <- err
			return
		}
		defer connection.Close()
		reader := bufio.NewReader(connection)
		if _, err := connection.Write([]byte("220 localhost ESMTP\r\n")); err != nil {
			serverDone <- err
			return
		}
		if _, err := reader.ReadString('\n'); err != nil {
			serverDone <- err
			return
		}
		// Keep the SMTP handshake open, then observe the connection close after the client deadline.
		// 暂停 SMTP 握手响应，并确认客户端期限到达后连接会关闭。
		if _, err := reader.ReadString('\n'); err == nil {
			serverDone <- errors.New("SMTP client did not close after its deadline")
			return
		}
		serverDone <- nil
	}()

	_, portText, err := net.SplitHostPort(listener.Addr().String())
	if err != nil {
		t.Fatal(err)
	}
	var port int
	if _, err := fmt.Sscanf(portText, "%d", &port); err != nil {
		t.Fatal(err)
	}
	transport := newTestUnauthenticatedTransport(t, "127.0.0.1", port)
	ctx, cancel := context.WithTimeout(context.Background(), 50*time.Millisecond)
	defer cancel()
	startedAt := time.Now()
	err = transport.Send(ctx, "user@example.com", "Subject", "Body")
	if err == nil || time.Since(startedAt) > time.Second {
		t.Fatalf("SMTP send error = %v, elapsed = %s; want prompt deadline failure", err, time.Since(startedAt))
	}
	if serverErr := <-serverDone; serverErr != nil {
		t.Fatalf("SMTP timeout test server failed: %v", serverErr)
	}
}

func TestSMTPTransportRequiresExplicitAuthenticationMode(t *testing.T) {
	base := SMTPOptions{Host: "smtp.example.com", Port: 587, From: "noreply@example.com", Timeout: time.Second}
	if _, err := NewSMTPTransport(base); err == nil {
		t.Fatal("SMTP without credentials or explicit unauthenticated mode was accepted")
	}
	base.Username, base.Password = "smtp-user", "smtp-password"
	if _, err := NewSMTPTransport(base); err != nil {
		t.Fatalf("authenticated SMTP options were rejected: %v", err)
	}
	base.AllowUnauthenticated = true
	if _, err := NewSMTPTransport(base); err == nil {
		t.Fatal("unauthenticated mode with credentials was accepted")
	}
	base.Username, base.Password = "", ""
	if _, err := NewSMTPTransport(base); err != nil {
		t.Fatalf("explicit unauthenticated relay was rejected: %v", err)
	}
}

func TestSMTPMessageNormalizationAndDataAcceptanceBoundary(t *testing.T) {
	if got, want := normalizeCRLF("one\r\ntwo\rthree\nfour"), "one\r\ntwo\r\nthree\r\nfour"; got != want {
		t.Fatalf("normalized message = %q, want %q", got, want)
	}
	writer := &closeWriter{closeErr: errors.New("DATA rejected")}
	if err := finishAcceptedSMTPData(writer, func() error { return nil }); err == nil {
		t.Fatal("failed SMTP DATA acknowledgement was treated as success")
	}
	writer = &closeWriter{}
	if err := finishAcceptedSMTPData(writer, func() error { return errors.New("QUIT response lost") }); err != nil {
		t.Fatalf("successful SMTP DATA was treated as failure when QUIT failed: %v", err)
	}
}

type closeWriter struct{ closeErr error }

func (*closeWriter) Write(value []byte) (int, error) { return len(value), nil }
func (w *closeWriter) Close() error                  { return w.closeErr }

var _ io.WriteCloser = (*closeWriter)(nil)

func newTestUnauthenticatedTransport(t *testing.T, host string, port int) *SMTPTransport {
	t.Helper()
	transport, err := NewSMTPTransport(SMTPOptions{Host: host, Port: port, From: "noreply@example.com", AllowUnauthenticated: true, Timeout: time.Second})
	if err != nil {
		t.Fatal(err)
	}
	return transport
}
