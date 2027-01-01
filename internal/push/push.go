// Package push delivers empty Web Push signals. All details stay behind the
// authenticated inbox. VAPID signs the provider-specific request (RFC 8292).
package push

import (
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/sha256"
	"crypto/x509"
	"database/sql"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"net/http"
	"net/url"
	"os"
	"strings"
	"time"
)

type Sender struct {
	key     *ecdsa.PrivateKey
	subject string
	client  *http.Client
	Public  string
}

var encode = base64.RawURLEncoding.EncodeToString

// Open creates the server key once. Use a non-public directory beside the DB.
func Open(file, contact string) (*Sender, error) {
	u, err := url.Parse(contact)
	if err != nil || !(u.Scheme == "mailto" && strings.Contains(u.Opaque, "@") || u.Scheme == "https" && u.Hostname() != "") {
		return nil, errors.New("WEB_PUSH_CONTACT must be a mailto: or HTTPS URL")
	}
	raw, err := os.ReadFile(file)
	if errors.Is(err, os.ErrNotExist) {
		key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
		if err != nil {
			return nil, err
		}
		raw, err = x509.MarshalECPrivateKey(key)
		if err != nil {
			return nil, err
		}
		f, err := os.OpenFile(file, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
		if err != nil {
			return nil, err
		}
		_, err = f.Write(raw)
		closeErr := f.Close()
		if err != nil || closeErr != nil {
			return nil, errors.Join(err, closeErr)
		}
	} else if err != nil {
		return nil, err
	}
	key, err := x509.ParseECPrivateKey(raw)
	if err != nil || key.Curve != elliptic.P256() {
		return nil, errors.New("invalid Web Push signing key")
	}
	pub, err := key.PublicKey.ECDH()
	if err != nil {
		return nil, err
	}
	client := &http.Client{Timeout: 8 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error {
		return http.ErrUseLastResponse
	}}
	return &Sender{key: key, subject: contact, client: client, Public: encode(pub.Bytes())}, nil
}

func ValidEndpoint(raw string) bool {
	u, err := url.Parse(raw)
	if err != nil || len(raw) > 2048 || u.Scheme != "https" || u.User != nil ||
		u.Fragment != "" || u.RawQuery != "" || len(u.Path) < 12 {
		return false
	}
	switch u.Host {
	case "fcm.googleapis.com":
		return strings.HasPrefix(u.Path, "/fcm/send/") || strings.HasPrefix(u.Path, "/wp/")
	case "updates.push.services.mozilla.com", "push.services.mozilla.com":
		return strings.HasPrefix(u.Path, "/wpush/")
	case "web.push.apple.com":
		return true
	}
	return false
}

func (s *Sender) send(ctx context.Context, endpoint string) int {
	if !ValidEndpoint(endpoint) {
		return http.StatusGone
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, endpoint, nil)
	if err != nil {
		return http.StatusGone
	}
	claims, _ := json.Marshal(map[string]any{
		"aud": "https://" + req.URL.Host,
		"exp": time.Now().Add(time.Hour).Unix(),
		"sub": s.subject,
	})
	token := encode([]byte(`{"typ":"JWT","alg":"ES256"}`)) + "." + encode(claims)
	hash := sha256.Sum256([]byte(token))
	r, t, err := ecdsa.Sign(rand.Reader, s.key, hash[:])
	if err != nil {
		return 0
	}
	var signature [64]byte
	r.FillBytes(signature[:32])
	t.FillBytes(signature[32:])
	req.Header.Set("Authorization", fmt.Sprintf("vapid t=%s.%s, k=%s", token, encode(signature[:]), s.Public))
	req.Header.Set("TTL", "3600")
	req.Header.Set("Topic", "komodos-inbox")
	res, err := s.client.Do(req)
	if err != nil {
		return 0
	}
	res.Body.Close()
	return res.StatusCode
}

func (s *Sender) Run(ctx context.Context, db *sql.DB) {
	ticker := time.NewTicker(20 * time.Second)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			if err := s.flush(ctx, db); err != nil && ctx.Err() == nil {
				log.Printf("push: database error: %v", err)
			}
		}
	}
}

// Use a half-open time window so events arriving during sends are picked up
// next time. One wake-up covers all due events, including the daily digest.
func (s *Sender) flush(ctx context.Context, db *sql.DB) error {
	rows, err := db.QueryContext(ctx, `
		SELECT d.endpoint,d.user_id,datetime('now') FROM push_devices d
		JOIN users u ON u.id=d.user_id AND u.is_active=1
		WHERE d.retry_at<=datetime('now') AND EXISTS (
		  SELECT 1 FROM notifications n WHERE n.user_id=d.user_id AND n.read_at IS NULL
		    AND n.deliver_at>=d.checked_until AND n.deliver_at<datetime('now'))
		ORDER BY d.retry_at LIMIT 100`)
	if err != nil {
		return err
	}
	type delivery struct {
		endpoint, until string
		user            int64
	}
	var batch []delivery
	for rows.Next() {
		var d delivery
		if err := rows.Scan(&d.endpoint, &d.user, &d.until); err != nil {
			rows.Close()
			return err
		}
		batch = append(batch, d)
	}
	if err := rows.Err(); err != nil {
		return err
	}
	// SQLite has one connection. Do not hold it while waiting on a provider.
	for _, d := range batch {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		status := s.send(ctx, d.endpoint)
		switch {
		case status == 404 || status == 410:
			_, err = db.ExecContext(ctx, "DELETE FROM push_devices WHERE endpoint=? AND user_id=?", d.endpoint, d.user)
		case status >= 200 && status < 300:
			_, err = db.ExecContext(ctx, `UPDATE push_devices SET checked_until=?,failures=0,
				retry_at=datetime('now') WHERE endpoint=? AND user_id=?`, d.until, d.endpoint, d.user)
		default:
			_, err = db.ExecContext(ctx, `UPDATE push_devices SET failures=failures+1,
				retry_at=datetime('now','+' || min(60,1 << min(failures,6)) || ' minutes')
				WHERE endpoint=? AND user_id=?`, d.endpoint, d.user)
		}
		if err != nil {
			return err
		}
	}
	return nil
}
