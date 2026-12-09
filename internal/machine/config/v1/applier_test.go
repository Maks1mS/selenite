// This Source Code Form is subject to the terms of the Mozilla Public
// License, v. 2.0. If a copy of the MPL was not distributed with this
// file, You can obtain one at https://mozilla.org/MPL/2.0/.

package v1

import (
	"context"
	"crypto/ed25519"
	"crypto/rand"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
	gossh "golang.org/x/crypto/ssh"
)

func testKey(t *testing.T) string {
	t.Helper()
	_, priv, err := ed25519.GenerateKey(rand.Reader)
	require.NoError(t, err)
	signer, err := gossh.NewSignerFromKey(priv)
	require.NoError(t, err)
	return strings.TrimSpace(string(gossh.MarshalAuthorizedKey(signer.PublicKey())))
}

// testCert returns an authorized-key string of a signed certificate, i.e. what
// a misconfigured trusted CA key might contain.
func testCert(t *testing.T) string {
	t.Helper()
	_, caPriv, err := ed25519.GenerateKey(rand.Reader)
	require.NoError(t, err)
	caSigner, err := gossh.NewSignerFromKey(caPriv)
	require.NoError(t, err)

	_, userPriv, err := ed25519.GenerateKey(rand.Reader)
	require.NoError(t, err)
	userSigner, err := gossh.NewSignerFromKey(userPriv)
	require.NoError(t, err)

	cert := &gossh.Certificate{
		Key:             userSigner.PublicKey(),
		CertType:        gossh.UserCert,
		ValidPrincipals: []string{"alice"},
		ValidAfter:      uint64(time.Now().Add(-time.Minute).Unix()), //nolint:gosec // G115: test timestamps are always positive
		ValidBefore:     uint64(time.Now().Add(time.Hour).Unix()),    //nolint:gosec // G115: test timestamps are always positive
	}
	require.NoError(t, cert.SignCert(rand.Reader, caSigner))
	return strings.TrimSpace(string(gossh.MarshalAuthorizedKey(cert)))
}

func TestAccessApplierValidate(t *testing.T) {
	key := testKey(t)
	caKey := testKey(t)

	tests := []struct {
		name        string
		cfg         AccessConfig
		errContains string
	}{
		{
			name: "root user with keys",
			cfg:  AccessConfig{Users: []User{{Name: "root", Roles: []string{"root"}, Keys: []string{key}}}},
		},
		{
			name: "root user with keys and trusted CA keys",
			cfg: AccessConfig{
				TrustedUserCAKeys: []string{caKey},
				Users:             []User{{Name: "root", Roles: []string{"root"}, Keys: []string{key}}},
			},
		},
		{
			name:        "root user without keys even with trusted CA keys",
			cfg:         AccessConfig{TrustedUserCAKeys: []string{caKey}, Users: []User{{Name: "root", Roles: []string{"root"}}}},
			errContains: "at least one root user must have keys",
		},
		{
			name:        "root user without keys",
			cfg:         AccessConfig{Users: []User{{Name: "root", Roles: []string{"root"}}}},
			errContains: "at least one root user must have keys",
		},
		{
			name:        "no root role",
			cfg:         AccessConfig{Users: []User{{Name: "alice", Keys: []string{key}}}},
			errContains: "root role",
		},
		{
			name:        "no users",
			cfg:         AccessConfig{},
			errContains: "users can't be empty",
		},
		{
			name:        "invalid user key",
			cfg:         AccessConfig{Users: []User{{Name: "root", Roles: []string{"root"}, Keys: []string{"garbage"}}}},
			errContains: "incorrect key",
		},
		{
			name: "invalid trusted CA key",
			cfg: AccessConfig{
				TrustedUserCAKeys: []string{"garbage"},
				Users:             []User{{Name: "root", Roles: []string{"root"}}},
			},
			errContains: "incorrect trusted CA key",
		},
		{
			name: "trusted CA key is a certificate",
			cfg: AccessConfig{
				TrustedUserCAKeys: []string{testCert(t)},
				Users:             []User{{Name: "root", Roles: []string{"root"}}},
			},
			errContains: "plain public key",
		},
		{
			name: "duplicate user names",
			cfg: AccessConfig{Users: []User{
				{Name: "root", Roles: []string{"root"}, Keys: []string{key}},
				{Name: "root"},
			}},
			errContains: "duplicate user name",
		},
		{
			name:        "empty user name",
			cfg:         AccessConfig{Users: []User{{Name: "", Roles: []string{"root"}, Keys: []string{key}}}},
			errContains: "user name can't be empty",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			err := NewAccessApplier(tt.cfg).Validate(context.Background())
			if tt.errContains == "" {
				require.NoError(t, err)
			} else {
				require.ErrorContains(t, err, tt.errContains)
			}
		})
	}
}
