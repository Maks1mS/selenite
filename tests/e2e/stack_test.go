// This Source Code Form is subject to the terms of the Mozilla Public
// License, v. 2.0. If a copy of the MPL was not distributed with this
// file, You can obtain one at https://mozilla.org/MPL/2.0/.

//go:build e2e

package e2e

import (
	"archive/tar"
	"bytes"
	"embed"
	"io"
	"io/fs"
	"strings"
	"testing"
	"testing/fstest"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	gossh "golang.org/x/crypto/ssh"

	"altlinux.space/alt-atomic/selenite/tests/e2e/internal/e2etest"
)

const testComposeYAML = `services:
  test:
    image: registry.altlinux.org/sisyphus/distroless-toybox:latest
    command: sh -c 'echo start-log-test && while true; do date; sleep 1; done'
    restart: unless-stopped
    secrets:
      - test_secret
    volumes:
      my_test_volume:/volume

volumes:
  my_test_volume:
    name: "my_test_volume"

secrets:
  test_secret:
    external: true
`

//go:embed testdata/*
var testdataFS embed.FS

func TestStack(t *testing.T) {
	t.Parallel()
	client := e2etest.BootVMProvisioned(t)
	const stackName = "test-app"

	e2etest.Step(t, "initial list is empty", func(t *testing.T) {
		out := client.Run(t, "stack list")
		assert.Equal(t, "no stacks deployed\n", out)
	})

	e2etest.Step(t, "initial secret list is empty", func(t *testing.T) {
		out := client.Run(t, "infra secret list")
		assert.Equal(t, "ID          NAME        DRIVER      CREATED     UPDATED\n", out)
	})

	e2etest.Step(t, "add secret", func(t *testing.T) {
		client.RunStdin(t, "infra secret create test_secret", strings.NewReader("Super secret string"))
	})

	e2etest.Step(t, "secret added", func(t *testing.T) {
		out := client.Run(t, "infra secret list")
		assert.Contains(t, out, "test_secret")
	})

	e2etest.Step(t, "deploy creates stack", func(t *testing.T) {
		client.DeployStack(t, stackName, testComposeYAML)
		out := client.Run(t, "stack list")
		require.Contains(t, out, stackName)
	})

	e2etest.Step(t, "show returns the saved compose.yml exactly", func(t *testing.T) {
		out := client.Run(t, "stack show "+stackName)
		assert.Equal(t, testComposeYAML, out)
	})

	e2etest.Step(t, "stack logs returns output", func(t *testing.T) {
		// Give the container a moment to emit the startup log line.
		time.Sleep(2 * time.Second)
		out := client.Run(t, "stack logs "+stackName)
		assert.Contains(t, out, "start-log-test")
	})

	e2etest.Step(t, "stack logs -f streams output", func(t *testing.T) {
		lines := strings.Split(strings.TrimSpace(client.Run(t, "stack logs "+stackName)), "\n")
		client.ExpectStreamOutput(t, "stack logs -f "+stackName, lines[len(lines)-1], 30*time.Second)
	})

	e2etest.Step(t, "stack exec runs a command in the service container", func(t *testing.T) {
		out := client.Run(t, "stack exec "+stackName+" test /bin/toybox sh -c 'echo exec-ok'")
		assert.Contains(t, out, "exec-ok")
	})

	e2etest.Step(t, "stack exec preserves command flags and quoting", func(t *testing.T) {
		out := client.Run(t, "stack exec "+stackName+
			" test /bin/toybox sh -c 'echo \"$#\"; echo \"$2\"' sh --flag 'two words'")
		assert.Contains(t, out, "2\ntwo words")
	})

	e2etest.Step(t, "stack exec overrides user and working directory", func(t *testing.T) {
		out := client.Run(t, "stack exec -u 0:0 -w / "+stackName+" test /bin/toybox sh -c 'id -u; pwd; echo \"$1 $2\"' sh -u -w")
		assert.Equal(t, "0\n/\n-u -w", strings.TrimSpace(out))
	})

	e2etest.Step(t, "stack exec streams stdin", func(t *testing.T) {
		out := client.RunStdin(t, "stack exec "+stackName+" test /bin/toybox cat", strings.NewReader("stdin-data\n"))
		assert.Contains(t, out, "stdin-data")
	})

	e2etest.Step(t, "stack exec reports the exit code of the command", func(t *testing.T) {
		err := client.Exec("stack exec " + stackName + " test /bin/toybox sh -c 'exit 42'")
		var ee *gossh.ExitError
		require.ErrorAs(t, err, &ee)
		assert.Equal(t, 42, ee.ExitStatus())
	})

	e2etest.Step(t, "stack exec with a terminal allocates a TTY and passes TERM", func(t *testing.T) {
		out, err := client.TryRunPTYTerm(
			"stack exec --user 0 --workdir / "+stackName+" test /bin/toybox sh -c 'tty; id -u; pwd; echo TERM=$TERM'",
			"xterm-256color")
		require.NoError(t, err, "output: %s", out)
		assert.Contains(t, out, "/dev/pts")
		assert.Contains(t, strings.ReplaceAll(out, "\r", ""), "0\n/\nTERM=xterm-256color")
	})

	e2etest.Step(t, "stack exec with a terminal reports the exit code", func(t *testing.T) {
		_, err := client.TryRunPTY("stack exec " + stackName + " test /bin/toybox sh -c 'exit 7'")
		var ee *gossh.ExitError
		require.ErrorAs(t, err, &ee)
		assert.Equal(t, 7, ee.ExitStatus())
	})

	e2etest.Step(t, "stack exec validates stack names", func(t *testing.T) {
		out, err := client.TryRun("stack exec Bad-Name test true", nil)
		require.Error(t, err)
		assert.Contains(t, out, "invalid stack name")
	})

	e2etest.Step(t, "stack cp round-trips a binary file", func(t *testing.T) {
		checkStackCopy(t, client, stackName, "payload.bin", fstest.MapFS{
			"payload.bin": {Data: []byte{0, 1, 10, 13, 255}, Mode: 0o644},
		})
	})

	e2etest.Step(t, "stack cp round-trips a directory", func(t *testing.T) {
		checkStackCopy(t, client, stackName, "tree", fstest.MapFS{
			"tree":                   {Mode: fs.ModeDir | 0o755},
			"tree/nested":            {Mode: fs.ModeDir | 0o755},
			"tree/readme.txt":        {Data: []byte("root\n"), Mode: 0o644},
			"tree/nested/readme.txt": {Data: []byte("nested\n"), Mode: 0o644},
			"tree/empty":             {Mode: fs.ModeDir | 0o755},
		})
	})

	e2etest.Step(t, "import volume", func(t *testing.T) {
		volumeData, err := testdataFS.ReadFile("testdata/volume.tar.zst")
		require.NoError(t, err)

		err = client.Exec(
			"infra volume import my_test_volume",
			e2etest.WithStdin(bytes.NewReader(volumeData)),
		)
		require.NoError(t, err)
	})

	e2etest.Step(t, "volume list shows imported volume", func(t *testing.T) {
		out := client.Run(t, "infra volume list")
		assert.Contains(t, out, "VOLUME NAME")
		assert.Contains(t, out, "my_test_volume")
	})

	e2etest.Step(t, "export volume", func(t *testing.T) {
		volumeData, err := testdataFS.ReadFile("testdata/volume.tar.zst")
		require.NoError(t, err)

		var buf bytes.Buffer

		err = client.Exec(
			"infra volume export my_test_volume",
			e2etest.WithStdout(&buf),
		)
		require.NoError(t, err)
		require.Equal(t, buf.Bytes(), volumeData)
	})

	e2etest.Step(t, "show works for a stopped stack", func(t *testing.T) {
		client.Run(t, "stack down "+stackName)
		out := client.Run(t, "stack show "+stackName)
		assert.Equal(t, testComposeYAML, out)
	})

	e2etest.Step(t, "remove removes stack", func(t *testing.T) {
		client.Run(t, "stack remove "+stackName)
		out := client.Run(t, "stack list")
		require.Equal(t, "no stacks deployed\n", out)
	})
}

func checkStackCopy(t *testing.T, client *e2etest.Client, stack, name string, files fstest.MapFS) {
	t.Helper()
	var upload, download, stderr bytes.Buffer
	tw := tar.NewWriter(&upload)
	require.NoError(t, tw.AddFS(files))
	require.NoError(t, tw.Close())

	cmd := "stack cp " + stack + " "
	client.RunStdin(t, cmd+"- test:/tmp", &upload)
	err := client.Exec(cmd+"test:/tmp/"+name+" -", e2etest.WithStdout(&download), e2etest.WithStderr(&stderr))
	require.NoError(t, err, stderr.String())

	got := fstest.MapFS{}
	tr := tar.NewReader(&download)
	for {
		header, err := tr.Next()
		if err == io.EOF {
			break
		}
		require.NoError(t, err)
		switch header.Typeflag {
		case tar.TypeDir:
			got[strings.TrimSuffix(header.Name, "/")] = &fstest.MapFile{Mode: fs.ModeDir | 0o755}
		case tar.TypeReg:
			data, err := io.ReadAll(tr)
			require.NoError(t, err)
			got[header.Name] = &fstest.MapFile{Data: data, Mode: 0o644}
		default:
			t.Fatalf("unexpected tar entry %q of type %c", header.Name, header.Typeflag)
		}
	}
	require.Equal(t, files, got)
}
