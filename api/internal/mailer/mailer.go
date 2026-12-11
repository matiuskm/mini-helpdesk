// Package mailer mengirim email transaksional (reset password, dsb).
//
// Bila SMTP_HOST terisi, email dikirim lewat SMTP (STARTTLS di port 587, TLS langsung di 465).
// Bila kosong, email TIDAK dikirim: hanya dicatat ke log (setara MAIL_MAILER=log). Isi email
// (yang memuat token/tautan) hanya ikut dicatat di lingkungan non-produksi yang eksplisit
// (APP_ENV=local/development/testing); selain itu hanya penerima dan subjek.
package mailer

import (
	"context"
	"crypto/tls"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"mime"
	"mime/quotedprintable"
	"net"
	"net/smtp"
	"os"
	"strings"
	"time"
)

type Message struct {
	To, Subject, Text string
}

// Deliver adalah titik pengiriman; dapat diganti pada tes untuk menangkap email.
var Deliver = deliver

// SendAsync mengirim di goroutine terpisah (batas waktu 30 detik) supaya lambatnya SMTP tidak
// memengaruhi waktu respons endpoint publik. Kegagalan hanya dicatat.
func SendAsync(m Message) {
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
		defer cancel()
		if err := Deliver(ctx, m); err != nil {
			slog.Error("pengiriman email gagal", "subject", m.Subject, "error", err)
		}
	}()
}

func devEnv() bool {
	switch os.Getenv("APP_ENV") {
	case "local", "development", "dev", "testing":
		return true
	}
	return false
}

func deliver(ctx context.Context, m Message) error {
	if strings.ContainsAny(m.To, "\r\n") || strings.ContainsAny(m.Subject, "\r\n") {
		return errors.New("mailer: header tidak valid")
	}
	host := os.Getenv("SMTP_HOST")
	if host == "" {
		if devEnv() {
			slog.Info("mailer(log): email tidak dikirim (SMTP_HOST kosong)", "to", m.To, "subject", m.Subject, "body", m.Text)
		} else {
			slog.Info("mailer(log): email tidak dikirim (SMTP_HOST kosong)", "to", m.To, "subject", m.Subject)
		}
		return nil
	}
	return sendSMTP(ctx, host, m)
}

func sendSMTP(ctx context.Context, host string, m Message) error {
	port := os.Getenv("SMTP_PORT")
	if port == "" {
		port = "587"
	}
	from := os.Getenv("SMTP_FROM")
	if from == "" || strings.ContainsAny(from, "\r\n") {
		return errors.New("mailer: SMTP_FROM belum diatur")
	}
	addr := net.JoinHostPort(host, port)
	d := net.Dialer{Timeout: 10 * time.Second}
	var conn net.Conn
	var err error
	if port == "465" {
		conn, err = (&tls.Dialer{NetDialer: &d, Config: &tls.Config{ServerName: host, MinVersion: tls.VersionTLS12}}).DialContext(ctx, "tcp", addr)
	} else {
		conn, err = d.DialContext(ctx, "tcp", addr)
	}
	if err != nil {
		return err
	}
	_ = conn.SetDeadline(time.Now().Add(30 * time.Second))
	c, err := smtp.NewClient(conn, host)
	if err != nil {
		conn.Close()
		return err
	}
	defer c.Close()
	if port != "465" {
		// Wajib STARTTLS: kredensial & token tidak boleh lewat jaringan tanpa enkripsi.
		if ok, _ := c.Extension("STARTTLS"); !ok && host != "localhost" && host != "127.0.0.1" {
			return errors.New("mailer: server SMTP tidak mendukung STARTTLS")
		} else if ok {
			if err := c.StartTLS(&tls.Config{ServerName: host, MinVersion: tls.VersionTLS12}); err != nil {
				return err
			}
		}
	}
	if user := os.Getenv("SMTP_USER"); user != "" {
		if err := c.Auth(smtp.PlainAuth("", user, os.Getenv("SMTP_PASSWORD"), host)); err != nil {
			return err
		}
	}
	if err := c.Mail(from); err != nil {
		return err
	}
	if err := c.Rcpt(m.To); err != nil {
		return err
	}
	w, err := c.Data()
	if err != nil {
		return err
	}
	if _, err := io.WriteString(w, buildMIME(from, m)); err != nil {
		return err
	}
	if err := w.Close(); err != nil {
		return err
	}
	return c.Quit()
}

func buildMIME(from string, m Message) string {
	var b strings.Builder
	fmt.Fprintf(&b, "From: %s\r\nTo: %s\r\nSubject: %s\r\nDate: %s\r\nMIME-Version: 1.0\r\n", from, m.To,
		mime.QEncoding.Encode("utf-8", m.Subject), time.Now().Format(time.RFC1123Z))
	b.WriteString("Content-Type: text/plain; charset=utf-8\r\nContent-Transfer-Encoding: quoted-printable\r\n\r\n")
	q := quotedprintable.NewWriter(&b)
	_, _ = q.Write([]byte(m.Text))
	_ = q.Close()
	return b.String()
}
