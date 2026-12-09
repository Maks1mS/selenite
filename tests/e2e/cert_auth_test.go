// This Source Code Form is subject to the terms of the Mozilla Public
// License, v. 2.0. If a copy of the MPL was not distributed with this
// file, You can obtain one at https://mozilla.org/MPL/2.0/.

//go:build e2e

package e2e

import (
	"crypto/ed25519"
	"crypto/rand"
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
	gossh "golang.org/x/crypto/ssh"

	"altlinux.space/alt-atomic/selenite/tests/e2e/internal/e2etest"
)

type testCA struct {
	signer gossh.Signer
	key    string
}

func newTestCA(t *testing.T) *testCA {
	t.Helper()
	signer := newTestSigner(t)
	return &testCA{signer: signer, key: authorizedKeyString(signer.PublicKey())}
}

func newTestSigner(t *testing.T) gossh.Signer {
	t.Helper()
	_, priv, err := ed25519.GenerateKey(rand.Reader)
	require.NoError(t, err)
	signer, err := gossh.NewSignerFromKey(priv)
	require.NoError(t, err)
	return signer
}

func authorizedKeyString(pub gossh.PublicKey) string {
	return strings.TrimSpace(string(gossh.MarshalAuthorizedKey(pub)))
}

func (ca *testCA) signCert(t *testing.T, user gossh.PublicKey, principals []string, validAfter, validBefore time.Time) *gossh.Certificate {
	t.Helper()

	cert := &gossh.Certificate{
		Key:             user,
		Serial:          1,
		CertType:        gossh.UserCert,
		ValidPrincipals: principals,
		ValidAfter:      uint64(validAfter.Unix()),  //nolint:gosec // G115: test timestamps are always positive
		ValidBefore:     uint64(validBefore.Unix()), //nolint:gosec // G115: test timestamps are always positive
	}
	require.NoError(t, cert.SignCert(rand.Reader, ca.signer))
	return cert
}

func dialWithCert(t *testing.T, addr string, cert *gossh.Certificate, user gossh.Signer) (*gossh.Client, error) {
	t.Helper()

	certSigner, err := gossh.NewCertSigner(cert, user)
	require.NoError(t, err)

	client, err := gossh.Dial("tcp", addr, &gossh.ClientConfig{
		User:            "cert-test",
		Auth:            []gossh.AuthMethod{gossh.PublicKeys(certSigner)},
		HostKeyCallback: gossh.InsecureIgnoreHostKey(), //nolint:gosec // G106: test VM, host key is not under test
		Timeout:         10 * time.Second,
	})
	if err != nil {
		return nil, fmt.Errorf("dial: %w", err)
	}
	return client, nil
}

func runSSH(t *testing.T, conn *gossh.Client, cmd string) (string, error) {
	t.Helper()

	sess, err := conn.NewSession()
	require.NoError(t, err)
	defer sess.Close()

	out, err := sess.CombinedOutput(cmd)
	return string(out), err
}

func TestCertAuth(t *testing.T) {
	t.Parallel()
	client := e2etest.BootVMProvisioned(t)

	ca := newTestCA(t)
	alice := newTestSigner(t)
	stranger := newTestSigner(t)
	strangerCA := newTestCA(t)

	// Wide validity windows tolerate clock skew between the host and the VM.
	validFrom := time.Now().Add(-time.Hour)
	validUntil := time.Now().Add(2 * time.Hour)

	keyStr := authorizedKeyString(client.PublicKey())
	cfg := fmt.Sprintf(`
access:
  trusted_user_ca_keys:
    - %q
  roles:
    - name: viewer
      rules:
        - resources: ["machine/info"]
          verbs: ["get"]
  users:
    - name: provisioner
      roles: [root]
      keys:
        - %q
    - name: alice
      roles: [viewer]
  auth_guard:
    enabled: false
`, ca.key, keyStr)

	e2etest.Step(t, "config with trusted CA keys is applied", func(t *testing.T) {
		client.ApplyConfig(t, cfg)
	})

	e2etest.Step(t, "valid certificate authenticates and maps to the right RBAC identity", func(t *testing.T) {
		cert := ca.signCert(t, alice.PublicKey(), []string{"alice"}, validFrom, validUntil)
		conn, err := dialWithCert(t, client.Addr(), cert, alice)
		require.NoError(t, err)
		defer conn.Close()

		out, err := runSSH(t, conn, "machine info")
		require.NoError(t, err, "output: %s", out)
		require.Contains(t, out, "Memory:")

		out, err = runSSH(t, conn, "infra secret list")
		require.Error(t, err)
		require.Contains(t, out, "permission denied")
	})

	e2etest.Step(t, "certificate from an untrusted CA is rejected", func(t *testing.T) {
		cert := strangerCA.signCert(t, stranger.PublicKey(), []string{"alice"}, validFrom, validUntil)
		_, err := dialWithCert(t, client.Addr(), cert, stranger)
		require.ErrorContains(t, err, "unable to authenticate")
	})

	e2etest.Step(t, "expired certificate is rejected", func(t *testing.T) {
		cert := ca.signCert(t, alice.PublicKey(), []string{"alice"},
			time.Now().Add(-3*time.Hour), time.Now().Add(-time.Hour))
		_, err := dialWithCert(t, client.Addr(), cert, alice)
		require.ErrorContains(t, err, "unable to authenticate")
	})

	e2etest.Step(t, "certificate with an unknown principal is rejected", func(t *testing.T) {
		cert := ca.signCert(t, alice.PublicKey(), []string{"mallory"}, validFrom, validUntil)
		_, err := dialWithCert(t, client.Addr(), cert, alice)
		require.ErrorContains(t, err, "unable to authenticate")
	})

	e2etest.Step(t, "certificate with ambiguous principals is rejected", func(t *testing.T) {
		cert := ca.signCert(t, alice.PublicKey(), []string{"alice", "provisioner"}, validFrom, validUntil)
		_, err := dialWithCert(t, client.Addr(), cert, alice)
		require.ErrorContains(t, err, "unable to authenticate")
	})

	e2etest.Step(t, "unknown raw key is rejected", func(t *testing.T) {
		_, err := gossh.Dial("tcp", client.Addr(), &gossh.ClientConfig{
			User:            "cert-test",
			Auth:            []gossh.AuthMethod{gossh.PublicKeys(stranger)},
			HostKeyCallback: gossh.InsecureIgnoreHostKey(), //nolint:gosec // G106: test VM, host key is not under test
			Timeout:         10 * time.Second,
		})
		require.ErrorContains(t, err, "unable to authenticate")
	})

	e2etest.Step(t, "config without a static root key is rejected", func(t *testing.T) {
		noRootKeyCfg := fmt.Sprintf(`
access:
  trusted_user_ca_keys:
    - %q
  users:
    - name: provisioner
      roles: [root]
`, ca.key)
		client.RequireConfigRejected(t, noRootKeyCfg)
	})

	e2etest.Step(t, "break-glass raw key still authenticates", func(t *testing.T) {
		client.Redial(t)
		out := client.Run(t, "machine info")
		require.Contains(t, out, "Memory:")
	})
}
