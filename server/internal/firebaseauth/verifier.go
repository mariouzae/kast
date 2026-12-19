// Package firebaseauth verifies Firebase Auth ID tokens, so mobile-app users
// can call Kast as themselves. It follows Firebase's documented checks for
// third-party verification (RS256, Google's securetoken certificates, the
// project as audience and issuer, sub present, issued and auth times in the
// past), without pulling in the Firebase Admin SDK.
package firebaseauth

import (
	"context"
	"crypto/rsa"
	"crypto/x509"
	"encoding/json"
	"encoding/pem"
	"errors"
	"fmt"
	"net/http"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/golang-jwt/jwt/v5"
)

// DefaultCertsURL serves the X.509 certificates that sign Firebase ID tokens.
const DefaultCertsURL = "https://www.googleapis.com/robot/v1/metadata/x509/securetoken@system.gserviceaccount.com"

// ErrNotConfigured is returned by Verify when no Firebase project ID is set.
var ErrNotConfigured = errors.New("firebase project ID is not configured")

// Token is the verified identity carried by an ID token.
type Token struct {
	UID   string
	Email string
}

// Verifier checks ID tokens for one Firebase project. Safe for concurrent use.
type Verifier struct {
	projectID string
	certsURL  string
	client    *http.Client
	now       func() time.Time

	mu        sync.Mutex
	keys      map[string]*rsa.PublicKey
	expires   time.Time
	lastFetch time.Time
}

// Option customises a Verifier.
type Option func(*Verifier)

// WithCertsURL fetches signing certificates from url instead of Google (tests).
func WithCertsURL(url string) Option { return func(v *Verifier) { v.certsURL = url } }

// New returns a Verifier for projectID. An empty projectID yields a Verifier
// whose Verify always fails with ErrNotConfigured.
func New(projectID string, opts ...Option) *Verifier {
	v := &Verifier{
		projectID: strings.TrimSpace(projectID),
		certsURL:  DefaultCertsURL,
		client:    &http.Client{Timeout: 10 * time.Second},
		now:       time.Now,
	}
	for _, o := range opts {
		o(v)
	}
	return v
}

// Configured reports whether a project ID is set.
func (v *Verifier) Configured() bool { return v.projectID != "" }

type claims struct {
	jwt.RegisteredClaims
	Email    string `json:"email"`
	AuthTime int64  `json:"auth_time"`
}

// Verify validates tokenStr and returns the user it identifies.
func (v *Verifier) Verify(ctx context.Context, tokenStr string) (*Token, error) {
	if !v.Configured() {
		return nil, ErrNotConfigured
	}
	var c claims
	parser := jwt.NewParser(
		jwt.WithValidMethods([]string{"RS256"}),
		jwt.WithAudience(v.projectID),
		jwt.WithIssuer("https://securetoken.google.com/"+v.projectID),
		jwt.WithExpirationRequired(),
		jwt.WithIssuedAt(),
		jwt.WithLeeway(30*time.Second),
		jwt.WithTimeFunc(v.now),
	)
	_, err := parser.ParseWithClaims(tokenStr, &c, func(t *jwt.Token) (any, error) {
		kid, _ := t.Header["kid"].(string)
		if kid == "" {
			return nil, errors.New("token has no kid")
		}
		return v.key(ctx, kid)
	})
	if err != nil {
		return nil, err
	}
	if c.Subject == "" || len(c.Subject) > 128 {
		return nil, errors.New("token has an invalid sub")
	}
	if c.AuthTime == 0 || time.Unix(c.AuthTime, 0).After(v.now().Add(30*time.Second)) {
		return nil, errors.New("token has an invalid auth_time")
	}
	email := strings.ToLower(strings.TrimSpace(c.Email))
	if email == "" {
		return nil, errors.New("token has no e-mail")
	}
	return &Token{UID: c.Subject, Email: email}, nil
}

// key returns the public key for kid, refreshing the certificate set when it
// has expired or does not know kid (at most once a minute for the latter).
func (v *Verifier) key(ctx context.Context, kid string) (*rsa.PublicKey, error) {
	v.mu.Lock()
	defer v.mu.Unlock()
	now := v.now()
	k, ok := v.keys[kid]
	if ok && now.Before(v.expires) {
		return k, nil
	}
	if !ok && now.Sub(v.lastFetch) < time.Minute && now.Before(v.expires) {
		return nil, fmt.Errorf("unknown key id %q", kid)
	}
	if err := v.fetch(ctx); err != nil {
		if ok { // keep serving the last known key if Google is unreachable
			return k, nil
		}
		return nil, err
	}
	if k, ok = v.keys[kid]; !ok {
		return nil, fmt.Errorf("unknown key id %q", kid)
	}
	return k, nil
}

func (v *Verifier) fetch(ctx context.Context) error {
	v.lastFetch = v.now()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, v.certsURL, nil)
	if err != nil {
		return err
	}
	resp, err := v.client.Do(req)
	if err != nil {
		return fmt.Errorf("firebaseauth: fetch certificates: %w", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("firebaseauth: fetch certificates: HTTP %d", resp.StatusCode)
	}
	var certs map[string]string
	if err := json.NewDecoder(resp.Body).Decode(&certs); err != nil {
		return fmt.Errorf("firebaseauth: decode certificates: %w", err)
	}
	keys := make(map[string]*rsa.PublicKey, len(certs))
	for kid, certPEM := range certs {
		block, _ := pem.Decode([]byte(certPEM))
		if block == nil {
			continue
		}
		cert, err := x509.ParseCertificate(block.Bytes)
		if err != nil {
			continue
		}
		if pk, ok := cert.PublicKey.(*rsa.PublicKey); ok {
			keys[kid] = pk
		}
	}
	if len(keys) == 0 {
		return errors.New("firebaseauth: no usable certificates")
	}
	v.keys = keys
	v.expires = v.now().Add(maxAge(resp.Header.Get("Cache-Control")))
	return nil
}

// maxAge reads max-age from a Cache-Control header, defaulting to one hour.
func maxAge(cc string) time.Duration {
	for _, part := range strings.Split(cc, ",") {
		if v, ok := strings.CutPrefix(strings.TrimSpace(part), "max-age="); ok {
			if n, err := strconv.Atoi(v); err == nil && n > 0 {
				return time.Duration(n) * time.Second
			}
		}
	}
	return time.Hour
}
