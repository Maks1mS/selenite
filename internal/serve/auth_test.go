// This Source Code Form is subject to the terms of the Mozilla Public
// License, v. 2.0. If a copy of the MPL was not distributed with this
// file, You can obtain one at https://mozilla.org/MPL/2.0/.

package serve

import (
	"crypto/ed25519"
	"crypto/rand"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
	gossh "golang.org/x/crypto/ssh"

	v1 "altlinux.space/alt-atomic/selenite/internal/machine/config/v1"
)

type authFixture struct {
	caSigner   gossh.Signer
	caKey      string
	userSigner gossh.Signer
	userPub    gossh.PublicKey
	userKey    string
}

func newAuthFixture(t *testing.T) *authFixture {
	t.Helper()

	_, caPriv, err := ed25519.GenerateKey(rand.Reader)
	require.NoError(t, err)
	caSigner, err := gossh.NewSignerFromKey(caPriv)
	require.NoError(t, err)

	_, userPriv, err := ed25519.GenerateKey(rand.Reader)
	require.NoError(t, err)
	userSigner, err := gossh.NewSignerFromKey(userPriv)
	require.NoError(t, err)

	return &authFixture{
		caSigner:   caSigner,
		caKey:      authorizedKey(t, caSigner.PublicKey()),
		userSigner: userSigner,
		userPub:    userSigner.PublicKey(),
		userKey:    authorizedKey(t, userSigner.PublicKey()),
	}
}

func authorizedKey(t *testing.T, pub gossh.PublicKey) string {
	t.Helper()
	return strings.TrimSpace(string(gossh.MarshalAuthorizedKey(pub)))
}

func (f *authFixture) signCert(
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
	}
	require.NoError(t, cert.SignCert(rand.Reader, caSigner))
	return cert
}

func (f *authFixture) validCert(t *testing.T, principals ...string) *gossh.Certificate {
	t.Helper()
	if len(principals) == 0 {
		principals = []string{"alice"}
	}
	return f.signCert(t, f.caSigner, principals,
		time.Now().Add(-time.Minute), time.Now().Add(time.Hour))
}

func (f *authFixture) userConfig() v1.AccessConfig {
	return v1.AccessConfig{
		TrustedUserCAKeys: []string{f.caKey},
		Users:             []v1.User{{Name: "alice", Keys: []string{f.userKey}}},
	}
}

func TestMatchUserByRawKey(t *testing.T) {
	f := newAuthFixture(t)
	cfg := f.userConfig()

	user, err := MatchUser(cfg, f.userPub)
	require.NoError(t, err)
	require.Equal(t, "alice", user.Name)

	stranger := newSigner(t)
	_, err = MatchUser(cfg, stranger.PublicKey())
	require.ErrorContains(t, err, "unknown public key")
}

func TestMatchUserByCertificate(t *testing.T) {
	f := newAuthFixture(t)
	cfg := f.userConfig()

	// Extra principals that match no configured user are fine.
	user, err := MatchUser(cfg, f.validCert(t, "deploy", "alice"))
	require.NoError(t, err)
	require.Equal(t, "alice", user.Name)
}

func TestMatchUserRejectsUntrustedCA(t *testing.T) {
	f := newAuthFixture(t)
	cfg := f.userConfig()

	rogue := newSigner(t)
	cert := f.signCert(t, rogue, []string{"alice"},
		time.Now().Add(-time.Minute), time.Now().Add(time.Hour))

	_, err := MatchUser(cfg, cert)
	require.ErrorContains(t, err, "unrecognized authority")
}

func TestMatchUserRejectsExpiredCert(t *testing.T) {
	f := newAuthFixture(t)
	cfg := f.userConfig()

	cert := f.signCert(t, f.caSigner, []string{"alice"},
		time.Now().Add(-2*time.Hour), time.Now().Add(-time.Hour))
	_, err := MatchUser(cfg, cert)
	require.ErrorContains(t, err, "check certificate")

	cert = f.signCert(t, f.caSigner, []string{"alice"},
		time.Now().Add(time.Hour), time.Now().Add(2*time.Hour))
	_, err = MatchUser(cfg, cert)
	require.ErrorContains(t, err, "check certificate")
}

func TestMatchUserRejectsUnknownPrincipal(t *testing.T) {
	f := newAuthFixture(t)
	cfg := f.userConfig()

	_, err := MatchUser(cfg, f.validCert(t, "mallory"))
	require.ErrorContains(t, err, "do not match any user")
}

func TestMatchUserRejectsAmbiguousPrincipals(t *testing.T) {
	f := newAuthFixture(t)
	cfg := f.userConfig()
	cfg.Users = append(cfg.Users, v1.User{Name: "root", Roles: []string{"root"}})

	_, err := MatchUser(cfg, f.validCert(t, "alice", "root"))
	require.ErrorContains(t, err, "multiple users")
}

func TestMatchUserAcceptsDuplicatePrincipal(t *testing.T) {
	f := newAuthFixture(t)
	cfg := f.userConfig()

	user, err := MatchUser(cfg, f.validCert(t, "alice", "alice"))
	require.NoError(t, err)
	require.Equal(t, "alice", user.Name)
}

func TestMatchUserRejectsCertWithoutPrincipals(t *testing.T) {
	f := newAuthFixture(t)
	cfg := f.userConfig()

	// A certificate without principals is valid for any
	// identity in OpenSSH terms, but selenite has no
	// identity to map it to and rejects it.
	cert := &gossh.Certificate{
		Key:          f.userPub,
		CertType:     gossh.UserCert,
		SignatureKey: f.caSigner.PublicKey(),
	}
	_, err := MatchUser(cfg, cert)
	require.ErrorContains(t, err, "no principals")
}

func TestMatchUserRejectsHostCert(t *testing.T) {
	f := newAuthFixture(t)
	cfg := f.userConfig()

	cert := &gossh.Certificate{
		Key:             f.userPub,
		CertType:        gossh.HostCert,
		ValidPrincipals: []string{"alice"},
		ValidAfter:      uint64(time.Now().Add(-time.Minute).Unix()), //nolint:gosec // G115: test timestamps are always positive
		ValidBefore:     uint64(time.Now().Add(time.Hour).Unix()),    //nolint:gosec // G115: test timestamps are always positive
	}
	require.NoError(t, cert.SignCert(rand.Reader, f.caSigner))

	_, err := MatchUser(cfg, cert)
	require.ErrorContains(t, err, "not a user certificate")
}

func TestMatchUserMultipleTrustedCAs(t *testing.T) {
	f := newAuthFixture(t)
	cfg := f.userConfig()

	rotated := newSigner(t)
	cfg.TrustedUserCAKeys = append(cfg.TrustedUserCAKeys, authorizedKey(t, rotated.PublicKey()))

	cert := f.signCert(t, rotated, []string{"alice"},
		time.Now().Add(-time.Minute), time.Now().Add(time.Hour))
	user, err := MatchUser(cfg, cert)
	require.NoError(t, err)
	require.Equal(t, "alice", user.Name)
}

func TestMatchUserCriticalOptions(t *testing.T) {
	f := newAuthFixture(t)
	cfg := f.userConfig()

	// source-address is allowlisted: the SSH server enforces it.
	cert := f.validCert(t)
	cert.CriticalOptions = map[string]string{sourceAddressCriticalOption: "127.0.0.1/32"}
	require.NoError(t, cert.SignCert(rand.Reader, f.caSigner))
	user, err := MatchUser(cfg, cert)
	require.NoError(t, err)
	require.Equal(t, "alice", user.Name)

	// Any other critical option (e.g. force-command) is rejected.
	cert = f.validCert(t)
	cert.CriticalOptions = map[string]string{"force-command": "stack down prod"}
	require.NoError(t, cert.SignCert(rand.Reader, f.caSigner))
	_, err = MatchUser(cfg, cert)
	require.ErrorContains(t, err, "critical option")
}

func newSigner(t *testing.T) gossh.Signer {
	t.Helper()
	_, priv, err := ed25519.GenerateKey(rand.Reader)
	require.NoError(t, err)
	signer, err := gossh.NewSignerFromKey(priv)
	require.NoError(t, err)
	return signer
}
