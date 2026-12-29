// Copyright (C) 2026 The OpenEverest Contributors
// SPDX-License-Identifier: Apache-2.0

package scaffold

import (
	"os"
	"os/exec"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestScaffoldCopyrightCheck(t *testing.T) {
	t.Parallel()
	for _, tool := range []string{"git", "python3"} {
		if _, err := exec.LookPath(tool); err != nil {
			t.Skipf("%s is required", tool)
		}
	}
	dest := filepath.Join(t.TempDir(), "provider-test-db")
	require.NoError(t, Scaffold(&Config{
		ProviderName: "test-db", ModulePath: "github.com/example/provider-test-db",
		TopologyName: "cluster",
	}, dest))
	run := func(tool string, args ...string) ([]byte, error) {
		cmd := exec.Command(tool, args...)
		cmd.Dir = dest
		return cmd.CombinedOutput()
	}
	git := func(args ...string) {
		out, err := run("git", args...)
		require.NoError(t, err, "%s", out)
	}
	const script = "hack/add_copyright.py"
	check := func() ([]byte, error) { return run("python3", script, "--check") }
	git("init", "-q")
	git("add", ".")
	out, err := check()
	require.NoError(t, err, "fresh scaffold must pass: %s", out)

	const name = "legacy helper.ts"
	const source = "// Copyright (C) 2024-2025 Percona LLC\nexport const value = 3;\n"
	path := filepath.Join(dest, name)
	require.NoError(t, os.WriteFile(path, []byte(source), 0o644))
	git("add", "--", name)
	out, err = check()
	var exit *exec.ExitError
	require.ErrorAs(t, err, &exit)
	assert.Equal(t, 1, exit.ExitCode(), "%s", out)
	assert.Contains(t, string(out), name)
	unchanged, err := os.ReadFile(path)
	require.NoError(t, err)
	assert.Equal(t, source, string(unchanged), "CI check must not rewrite files")

	out, err = run("python3", script, name)
	require.NoError(t, err, "%s", out)
	fixed, err := os.ReadFile(path)
	require.NoError(t, err)
	assert.Contains(t, string(fixed), "Percona LLC\n// Copyright (C)")
	assert.Contains(t, string(fixed), "export const value = 3;")
	out, err = check()
	require.NoError(t, err, "%s", out)

	require.NoError(t, os.Remove(path))
	out, err = check()
	require.ErrorAs(t, err, &exit)
	assert.Equal(t, 2, exit.ExitCode(), "missing tracked file must fail: %s", out)
}
