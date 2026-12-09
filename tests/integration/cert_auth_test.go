// This Source Code Form is subject to the terms of the Mozilla Public
// License, v. 2.0. If a copy of the MPL was not distributed with this
// file, You can obtain one at https://mozilla.org/MPL/2.0/.

//go:build integration

package integration

import (
	"crypto/ed25519"
	"crypto/rand"
	"errors"
	"net"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"charm.land/ssh"
	"charm.land/wish/v2"
	"github.com/stretchr/testify/require"
	gossh "golang.org/x/crypto/ssh"

	v1 "altlinux.space/alt-atomic/selenite/internal/machine/config/v1"
	"altlinux.space/alt-atomic/selenite/internal/serve"
)

const certTestUser = "alice"

type certTestFixture struct {
	caSigner   gossh.Signer
	caKey      string
	userSigner gossh.Signer
	userPub    gossh.PublicKey
	userKey    string
}

func newCertTestFixture(t *testing.T) *certTestFixture {
	t.Helper()

	_, caPriv, err := ed25519.GenerateKey(rand.Reader)
	require.NoError(t, err)
	caSigner, err := gossh.NewSignerFromKey(caPriv)
	require.NoError(t, err)

	_, userPriv, err := ed25519.GenerateKey(rand.Reader)
	require.NoError(t, err)
	userSigner, err := gossh.NewSignerFromKey(userPriv)
	require.NoError(t, err)

	return &certTestFixture{
		caSigner:   caSigner,
		caKey:      authorizedKeyString(caSigner.PublicKey()),
		userSigner: userSigner,
		userPub:    userSigner.PublicKey(),
		userKey:    authorizedKeyString(userSigner.PublicKey()),
	}
}

func authorizedKeyString(pub gossh.PublicKey) string {
	return strings.TrimSpace(string(gossh.MarshalAuthorizedKey(pub)))
}

func (f *certTestFixture) signCert(
	t *testing.T,
	caSigner gossh.Signer,
	principals []string,
	validAfter, validBefore time.Time,
) *gossh.Certificate {
	t.Helper()

	cert := &gossh.Certificate{
		Key:             f.userPub,
		Serial:          1,
		CertType:        gossh.UserCert,
		ValidPrincipals: principals,
		ValidAfter:      uint64(validAfter.Unix()),  //nolint:gosec // G115: test timestamps are always positive
		ValidBefore:     uint64(validBefore.Unix()), //nolint:gosec // G115: test timestamps are always positive
		Permissions: gossh.Permissions{
			Extensions: map[string]string{"permit-pty": ""},
		},
	}
	require.NoError(t, cert.SignCert(rand.Reader, caSigner))
	return cert
}

func (f *certTestFixture) validCert(t *testing.T) *gossh.Certificate {
	t.Helper()
	return f.signCert(t, f.caSigner, []string{certTestUser},
		time.Now().Add(-time.Minute), time.Now().Add(time.Hour))
}

func (f *certTestFixture) accessConfig() v1.AccessConfig {
	return v1.AccessConfig{
		TrustedUserCAKeys: []string{f.caKey},
		Users:             []v1.User{{Name: certTestUser, Keys: []string{f.userKey}}},
	}
}

// matchUserAuthHandler authenticates via the production serve.MatchUser logic
// and records the key type the library hands over.
func matchUserAuthHandler(cfg v1.AccessConfig, seen chan<- string) ssh.PublicKeyHandler {
	return func(_ ssh.Context, key ssh.PublicKey) bool {
		seen <- key.Type()
		_, err := serve.MatchUser(cfg, key)
		return err == nil
	}
}

// startCertTestServer runs a wish server wired like internal/serve.Serve.
func startCertTestServer(t *testing.T, handler ssh.PublicKeyHandler) string {
	t.Helper()

	ln, err := net.Listen("tcp", "127.0.0.1:0")
	require.NoError(t, err)
	t.Cleanup(func() { _ = ln.Close() })

	hostKey := filepath.Join(t.TempDir(), "host_key")
	srv, err := wish.NewServer(
		wish.WithPublicKeyAuth(handler),
		wish.WithHostKeyPath(hostKey),
	)
	require.NoError(t, err)

	go func() {
		if err := srv.Serve(ln); err != nil && !errors.Is(err, ssh.ErrServerClosed) {
			t.Logf("server closed: %v", err)
		}
	}()
	t.Cleanup(func() { _ = srv.Close() })

	return ln.Addr().String()
}

func dialWithCert(addr string, cert *gossh.Certificate, signer gossh.Signer) (*gossh.Client, error) {
	certSigner, err := gossh.NewCertSigner(cert, signer)
	if err != nil {
		return nil, err //nolint:wrapcheck // test helper
	}

	cfg := &gossh.ClientConfig{
		User:            certTestUser,
		Auth:            []gossh.AuthMethod{gossh.PublicKeys(certSigner)},
		HostKeyCallback: gossh.InsecureIgnoreHostKey(), //nolint:gosec // G106: test server, host key is not under test
		Timeout:         2 * time.Second,
	}
	client, err := gossh.Dial("tcp", addr, cfg)
	if err != nil {
		return nil, err //nolint:wrapcheck // test helper
	}
	return client, nil
}

func TestCertAuthHandlerReceivesCertificate(t *testing.T) {
	f := newCertTestFixture(t)
	seen := make(chan string, 1)
	addr := startCertTestServer(t, matchUserAuthHandler(f.accessConfig(), seen))

	client, err := dialWithCert(addr, f.validCert(t), f.userSigner)
	require.NoError(t, err)
	defer func() { _ = client.Close() }()

	require.Equal(t, gossh.CertAlgoED25519v01, <-seen,
		"PublicKeyHandler must receive a certificate, not a raw key")
}

func TestCertAuthAcceptsValidCert(t *testing.T) {
	f := newCertTestFixture(t)
	seen := make(chan string, 1)
	addr := startCertTestServer(t, matchUserAuthHandler(f.accessConfig(), seen))

	client, err := dialWithCert(addr, f.validCert(t), f.userSigner)
	require.NoError(t, err)
	defer func() { _ = client.Close() }()

	_, err = client.NewSession()
	require.NoError(t, err)
}

func TestCertAuthRejectsUntrustedCA(t *testing.T) {
	f := newCertTestFixture(t)
	seen := make(chan string, 1)
	addr := startCertTestServer(t, matchUserAuthHandler(f.accessConfig(), seen))

	_, roguePriv, err := ed25519.GenerateKey(rand.Reader)
	require.NoError(t, err)
	rogueCA, err := gossh.NewSignerFromKey(roguePriv)
	require.NoError(t, err)

	cert := f.signCert(t, rogueCA, []string{certTestUser},
		time.Now().Add(-time.Minute), time.Now().Add(time.Hour))

	_, err = dialWithCert(addr, cert, f.userSigner)
	require.Error(t, err)
	require.Contains(t, err.Error(), "unable to authenticate")
}

func TestCertAuthRejectsExpiredCert(t *testing.T) {
	f := newCertTestFixture(t)
	seen := make(chan string, 1)
	addr := startCertTestServer(t, matchUserAuthHandler(f.accessConfig(), seen))

	cert := f.signCert(t, f.caSigner, []string{certTestUser},
		time.Now().Add(-2*time.Hour), time.Now().Add(-time.Hour))

	_, err := dialWithCert(addr, cert, f.userSigner)
	require.Error(t, err)
	require.Contains(t, err.Error(), "unable to authenticate")
}

func TestCertAuthRejectsUnknownPrincipal(t *testing.T) {
	f := newCertTestFixture(t)
	seen := make(chan string, 1)
	addr := startCertTestServer(t, matchUserAuthHandler(f.accessConfig(), seen))

	cert := f.signCert(t, f.caSigner, []string{"mallory"},
		time.Now().Add(-time.Minute), time.Now().Add(time.Hour))

	_, err := dialWithCert(addr, cert, f.userSigner)
	require.Error(t, err)
	require.Contains(t, err.Error(), "unable to authenticate")
}

// TestCertAuthRejectsAmbiguousPrincipals: a certificate mapping to several
// configured users must be rejected, not resolved in favor of the client.
func TestCertAuthRejectsAmbiguousPrincipals(t *testing.T) {
	f := newCertTestFixture(t)
	seen := make(chan string, 1)
	cfg := f.accessConfig()
	cfg.Users = append(cfg.Users, v1.User{Name: "root", Roles: []string{"root"}})
	addr := startCertTestServer(t, matchUserAuthHandler(cfg, seen))

	cert := f.signCert(t, f.caSigner, []string{certTestUser, "root"},
		time.Now().Add(-time.Minute), time.Now().Add(time.Hour))

	_, err := dialWithCert(addr, cert, f.userSigner)
	require.Error(t, err)
	require.Contains(t, err.Error(), "unable to authenticate")
}

// TestCertAuthAcceptsCertWithExtraUnmatchedPrincipals: only principals matching
// a configured user count, extra ones (e.g. for other hosts) do not block access.
func TestCertAuthAcceptsCertWithExtraUnmatchedPrincipals(t *testing.T) {
	f := newCertTestFixture(t)
	seen := make(chan string, 1)
	addr := startCertTestServer(t, matchUserAuthHandler(f.accessConfig(), seen))

	cert := f.signCert(t, f.caSigner, []string{"deploy", certTestUser},
		time.Now().Add(-time.Minute), time.Now().Add(time.Hour))

	client, err := dialWithCert(addr, cert, f.userSigner)
	require.NoError(t, err)
	defer func() { _ = client.Close() }()
}

func TestCertAuthRejectsUnsupportedCriticalOption(t *testing.T) {
	f := newCertTestFixture(t)
	seen := make(chan string, 1)
	addr := startCertTestServer(t, matchUserAuthHandler(f.accessConfig(), seen))

	cert := f.validCert(t)
	cert.CriticalOptions = map[string]string{"force-command": "stack down prod"}
	require.NoError(t, cert.SignCert(rand.Reader, f.caSigner))

	_, err := dialWithCert(addr, cert, f.userSigner)
	require.Error(t, err)
	require.Contains(t, err.Error(), "unable to authenticate")
}

// TestCheckCertAloneAcceptsUntrustedCA documents an x/crypto pitfall: CheckCert
// validates the certificate structure and its self-signature, but NOT that the
// signing CA is trusted, so serve.MatchUser checks IsUserAuthority separately.
func TestCheckCertAloneAcceptsUntrustedCA(t *testing.T) {
	f := newCertTestFixture(t)

	_, roguePriv, err := ed25519.GenerateKey(rand.Reader)
	require.NoError(t, err)
	rogueCA, err := gossh.NewSignerFromKey(roguePriv)
	require.NoError(t, err)

	cert := f.signCert(t, rogueCA, []string{certTestUser},
		time.Now().Add(-time.Minute), time.Now().Add(time.Hour))

	checker := gossh.CertChecker{
		IsUserAuthority: func(auth gossh.PublicKey) bool {
			return authorizedKeyString(auth) == f.caKey
		},
		Clock: time.Now,
	}

	// CheckCert alone passes for a certificate from an untrusted CA...
	require.NoError(t, checker.CheckCert(certTestUser, cert))
	// ...therefore the trust check must happen separately.
	require.False(t, checker.IsUserAuthority(cert.SignatureKey))
}

func TestRawKeyAuthStillWorks(t *testing.T) {
	f := newCertTestFixture(t)
	seen := make(chan string, 1)
	addr := startCertTestServer(t, matchUserAuthHandler(f.accessConfig(), seen))

	cfg := &gossh.ClientConfig{
		User:            certTestUser,
		Auth:            []gossh.AuthMethod{gossh.PublicKeys(f.userSigner)},
		HostKeyCallback: gossh.InsecureIgnoreHostKey(), //nolint:gosec // G106: test server, host key is not under test
		Timeout:         2 * time.Second,
	}
	client, err := gossh.Dial("tcp", addr, cfg)
	require.NoError(t, err)
	defer func() { _ = client.Close() }()

	require.Equal(t, gossh.KeyAlgoED25519, <-seen,
		"raw key auth must still receive a plain public key")
}
