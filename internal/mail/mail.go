// Package mail sends outbound email (verification links, password resets) -- a pluggable Mailer
// so the rest of the app never depends on which transport is behind it. It carries no business or
// Runtime Metadata concerns and never touches the database or the renderer: it sends bytes to an
// address it's given, nothing more.
package mail

import (
	"context"
	"crypto/tls"
	"fmt"
	"log"
	"net"
	"net/mail"
	"net/smtp"
	"strings"
	"time"

	"menata.app/internal/config"
)

// Mailer sends one email. Implementations must not block indefinitely -- callers in a request path
// expect this to return promptly.
type Mailer interface {
	Send(ctx context.Context, to, subject, body string) error
}

// NewMailerFromConfig returns an SMTPMailer if cfg declares a real SMTP host, else a LogMailer.
// Never guesses at credentials that were never supplied.
func NewMailerFromConfig(cfg config.Config) Mailer {
	if cfg.SMTPHost == "" {
		return LogMailer{}
	}
	return SMTPMailer{
		Host:     cfg.SMTPHost,
		Port:     cfg.SMTPPort,
		Username: cfg.SMTPUsername,
		Password: cfg.SMTPPassword,
		From:     cfg.SMTPFrom,
	}
}

// SMTPMailer sends real email -- stdlib only (007 §4.10's single-binary posture), no SDK, no
// external service dependency beyond the SMTP relay itself. Port 465 is dialed with implicit TLS
// from the first byte (the historical SMTPS convention, still what most real mailbox providers'
// own "outgoing server" settings list -- e.g. Hostinger's own smtp.hostinger.com:465/SSL); any
// other port starts in plaintext and upgrades with STARTTLS when the relay offers it (port 587's
// own convention). These are two different handshakes, not one mechanism with two port numbers.
//
// Both run over one connection that belongs to the caller's ctx: dialled with it, held to its deadline
// (SendTimeout when ctx has none) and closed the moment it is cancelled, so a relay that accepts the
// connection and then says nothing cannot hold a sender for longer than that. net/smtp.SendMail could
// not promise this (it dials without a deadline), which is why it is no longer used.
type SMTPMailer struct {
	Host, Port, Username, Password, From string
}

// validateNoCRLF rejects a value that could inject an extra header line into the raw RFC 5322
// message this package builds by hand (CWE-93, email/header injection -- a CodeQL go/email-
// injection finding caught this after the 2026-09-19 security audit's own "mail header injection
// diblokir oleh validasi net/smtp stdlib" claim turned out to only be true for the SendMail path
// below, not sendImplicitTLS, which calls client.Mail/client.Rcpt directly with no validation of
// its own). Checked here, once, for to/subject/from before msg is built or either path is chosen,
// rather than in each path separately or upstream at the form-input boundary (email/subject can
// originate from user-submitted registration/invite forms, which normalizeEmail's own
// TrimSpace+ToLower does not reject CR/LF in the middle of) -- this is the one place every send
// actually reaches the wire, so it's the correct enforcement point regardless of transport.
func validateNoCRLF(value, field string) error {
	if strings.ContainsAny(value, "\r\n") {
		return fmt.Errorf("mail %s must not contain a line break", field)
	}
	return nil
}

// SendTimeout bounds one delivery when the caller's ctx carries no deadline of its own.
const SendTimeout = 30 * time.Second

func (m SMTPMailer) Send(ctx context.Context, to, subject, body string) error {
	if err := validateNoCRLF(to, "to"); err != nil {
		return err
	}
	if err := validateNoCRLF(subject, "subject"); err != nil {
		return err
	}
	if err := validateNoCRLF(m.From, "from"); err != nil {
		return err
	}

	// From may be a bare address or "Display Name <address>": the header carries the whole value, the
	// SMTP envelope only the address.
	from, err := mail.ParseAddress(m.From)
	if err != nil {
		return fmt.Errorf("mail from %q: %w", m.From, err)
	}

	if _, ok := ctx.Deadline(); !ok {
		var cancel context.CancelFunc
		ctx, cancel = context.WithTimeout(ctx, SendTimeout)
		defer cancel()
	}
	msg := []byte(fmt.Sprintf("From: %s\r\nTo: %s\r\nSubject: %s\r\nContent-Type: text/plain; charset=UTF-8\r\n\r\n%s",
		from.String(), to, subject, body))
	if err := m.deliver(ctx, from.Address, to, msg); err != nil {
		return fmt.Errorf("send email to %s: %w", to, err)
	}
	return nil
}

// deliver speaks one SMTP session over a connection tied to ctx (see SMTPMailer).
func (m SMTPMailer) deliver(ctx context.Context, from, to string, msg []byte) error {
	addr := net.JoinHostPort(m.Host, m.Port)
	implicitTLS := m.Port == "465"

	var dialer net.Dialer
	conn, err := dialer.DialContext(ctx, "tcp", addr)
	if err != nil {
		return fmt.Errorf("dial: %w", err)
	}
	defer func() { _ = conn.Close() }()
	if dl, ok := ctx.Deadline(); ok {
		_ = conn.SetDeadline(dl)
	}
	// A cancelled ctx closes the connection, which fails whatever read or write is waiting on it.
	defer context.AfterFunc(ctx, func() { _ = conn.Close() })()

	if implicitTLS {
		tlsConn := tls.Client(conn, &tls.Config{ServerName: m.Host})
		if err := tlsConn.HandshakeContext(ctx); err != nil {
			return fmt.Errorf("tls handshake: %w", err)
		}
		conn = tlsConn
	}
	client, err := smtp.NewClient(conn, m.Host)
	if err != nil {
		return fmt.Errorf("smtp client: %w", err)
	}
	defer func() { _ = client.Close() }()

	if !implicitTLS {
		if ok, _ := client.Extension("STARTTLS"); ok {
			if err := client.StartTLS(&tls.Config{ServerName: m.Host}); err != nil {
				return fmt.Errorf("starttls: %w", err)
			}
		}
	}
	if ok, _ := client.Extension("AUTH"); !ok && !implicitTLS {
		return fmt.Errorf("smtp: server doesn't support AUTH")
	}
	if err := client.Auth(smtp.PlainAuth("", m.Username, m.Password, m.Host)); err != nil {
		return fmt.Errorf("auth: %w", err)
	}
	if err := client.Mail(from); err != nil {
		return fmt.Errorf("mail from: %w", err)
	}
	if err := client.Rcpt(to); err != nil {
		return fmt.Errorf("rcpt to: %w", err)
	}
	w, err := client.Data()
	if err != nil {
		return fmt.Errorf("data: %w", err)
	}
	if _, err := w.Write(msg); err != nil {
		return fmt.Errorf("write message: %w", err)
	}
	if err := w.Close(); err != nil {
		return fmt.Errorf("close message writer: %w", err)
	}
	return client.Quit()
}

// LogMailer writes the email to the server log instead of sending it. Not a placeholder to delete
// once real SMTP exists: it is what keeps every email-driven flow testable without real SMTP
// configured, and a real fallback if SMTP is ever misconfigured in production -- a verification or
// reset email that can't be sent should be visible somewhere, never silently dropped.
type LogMailer struct{}

func (LogMailer) Send(_ context.Context, to, subject, body string) error {
	log.Printf("[mail] to=%s subject=%q\n%s", to, subject, body)
	return nil
}
