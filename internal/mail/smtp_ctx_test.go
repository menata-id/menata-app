package mail

import (
	"bufio"
	"context"
	"net"
	"strings"
	"testing"
	"time"
)

// relay starts a minimal SMTP server on 127.0.0.1 (a port that is not 465, so the STARTTLS path runs; it offers no
// STARTTLS, which a relay may do). behave gets each accepted connection. It returns the host and port to dial.
func relay(t *testing.T, behave func(net.Conn)) (host, port string) {
	t.Helper()
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = l.Close() })
	go func() {
		for {
			c, err := l.Accept()
			if err != nil {
				return
			}
			go func() { defer func() { _ = c.Close() }(); behave(c) }()
		}
	}()
	host, port, _ = net.SplitHostPort(l.Addr().String())
	return host, port
}

// speaksSMTP answers the conversation a delivery holds and reports the message body it was given.
func speaksSMTP(got chan<- string) func(net.Conn) {
	return func(c net.Conn) {
		r := bufio.NewReader(c)
		say := func(s string) { _, _ = c.Write([]byte(s + "\r\n")) }
		say("220 relay ready")
		for {
			line, err := r.ReadString('\n')
			if err != nil {
				return
			}
			switch cmd := strings.ToUpper(strings.TrimSpace(line)); {
			case strings.HasPrefix(cmd, "EHLO"):
				say("250-relay")
				say("250 AUTH PLAIN")
			case strings.HasPrefix(cmd, "AUTH"):
				say("235 ok")
			case strings.HasPrefix(cmd, "MAIL"), strings.HasPrefix(cmd, "RCPT"):
				say("250 ok")
			case cmd == "DATA":
				say("354 go on")
				var b strings.Builder
				for {
					l, err := r.ReadString('\n')
					if err != nil || l == ".\r\n" {
						break
					}
					b.WriteString(l)
				}
				got <- b.String()
				say("250 queued")
			case cmd == "QUIT":
				say("221 bye")
				return
			}
		}
	}
}

func TestSMTPMailerDeliversThroughARelay(t *testing.T) {
	got := make(chan string, 1)
	host, port := relay(t, speaksSMTP(got))
	m := SMTPMailer{Host: host, Port: port, Username: "u", Password: "p", From: "Menata <noreply@menata.test>"}
	if err := m.Send(context.Background(), "person@example.com", "Hello", "the body"); err != nil {
		t.Fatalf("Send: %v", err)
	}
	msg := <-got
	for _, want := range []string{"Subject: Hello", "To: person@example.com", "the body"} {
		if !strings.Contains(msg, want) {
			t.Errorf("relay received %q, want it to contain %q", msg, want)
		}
	}
}

// TestARelayThatNeverAnswersCannotHoldASender is the red case for the old Send, which ignored its ctx and dialled without a
// deadline: a relay that accepts the connection and goes quiet held the caller for as long as the relay liked.
func TestARelayThatNeverAnswersCannotHoldASender(t *testing.T) {
	silent := func(c net.Conn) { time.Sleep(10 * time.Second) }
	host, port := relay(t, silent)
	m := SMTPMailer{Host: host, Port: port, From: "noreply@menata.test"}

	ctx, cancel := context.WithTimeout(context.Background(), 300*time.Millisecond)
	defer cancel()
	start := time.Now()
	err := m.Send(ctx, "person@example.com", "Hello", "body")
	if err == nil {
		t.Fatal("Send to a silent relay returned nil")
	}
	if took := time.Since(start); took > 3*time.Second {
		t.Errorf("Send held the caller for %v, want it to give up near the 300ms deadline", took)
	}
}

func TestACancelledContextEndsASendAtOnce(t *testing.T) {
	silent := func(c net.Conn) { time.Sleep(10 * time.Second) }
	host, port := relay(t, silent)
	m := SMTPMailer{Host: host, Port: port, From: "noreply@menata.test"}

	ctx, cancel := context.WithCancel(context.Background())
	time.AfterFunc(200*time.Millisecond, cancel)
	start := time.Now()
	if err := m.Send(ctx, "person@example.com", "Hello", "body"); err == nil {
		t.Fatal("Send after cancel returned nil")
	}
	if took := time.Since(start); took > 3*time.Second {
		t.Errorf("Send outlived its cancelled ctx by %v", took)
	}
}
