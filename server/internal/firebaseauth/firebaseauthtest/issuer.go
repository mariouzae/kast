// Package firebaseauthtest mints Firebase-style ID tokens for tests and serves
// the matching certificates, standing in for Google's securetoken service.
package firebaseauthtest

import (
	"crypto/rand"
	"crypto/rsa"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/json"
	"encoding/pem"
	"math/big"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/golang-jwt/jwt/v5"
)

// Issuer signs tokens for one project. CertsURL serves its certificate.
type Issuer struct {
	ProjectID string
	KeyID     string
	CertsURL  string
	key       *rsa.PrivateKey
}

// New starts a certificate server (closed with the test) for projectID.
func New(t testing.TB, projectID string) *Issuer {
	t.Helper()
	key, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatal(err)
	}
	tmpl := &x509.Certificate{
		SerialNumber: big.NewInt(1),
		Subject:      pkix.Name{CommonName: "securetoken.test"},
		NotBefore:    time.Now().Add(-time.Hour),
		NotAfter:     time.Now().Add(time.Hour),
	}
	der, err := x509.CreateCertificate(rand.Reader, tmpl, tmpl, &key.PublicKey, key)
	if err != nil {
		t.Fatal(err)
	}
	iss := &Issuer{ProjectID: projectID, KeyID: "test-kid", key: key}
	certs := map[string]string{iss.KeyID: string(pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: der}))}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Cache-Control", "public, max-age=3600")
		_ = json.NewEncoder(w).Encode(certs)
	}))
	t.Cleanup(srv.Close)
	iss.CertsURL = srv.URL
	return iss
}

// Token returns a valid ID token for email. edit, if given, may change the
// claims (or the kid header) before signing.
func (i *Issuer) Token(t testing.TB, email string, edit func(c jwt.MapClaims, header map[string]any)) string {
	t.Helper()
	now := time.Now()
	c := jwt.MapClaims{
		"iss":       "https://securetoken.google.com/" + i.ProjectID,
		"aud":       i.ProjectID,
		"sub":       "uid-" + email,
		"email":     email,
		"iat":       now.Add(-time.Minute).Unix(),
		"auth_time": now.Add(-time.Minute).Unix(),
		"exp":       now.Add(time.Hour).Unix(),
	}
	tok := jwt.NewWithClaims(jwt.SigningMethodRS256, c)
	tok.Header["kid"] = i.KeyID
	if edit != nil {
		edit(c, tok.Header)
	}
	s, err := tok.SignedString(i.key)
	if err != nil {
		t.Fatal(err)
	}
	return s
}
