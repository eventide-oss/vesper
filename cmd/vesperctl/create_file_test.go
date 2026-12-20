// Copyright 2026 The Vesper Authors
// SPDX-License-Identifier: Apache-2.0

package main

import (
	"bytes"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"

	dynamicfake "k8s.io/client-go/dynamic/fake"
)

// stackYAML is the spec of a preview of three components, as a user writes
// it in a file.
const stackYAML = `ttl: 48h
generatedSecrets: [db-password]
components:
  - name: web
    image: ghcr.io/acme/web:pr-42
    port: 3000
    expose: true
  - name: api
    image: ghcr.io/acme/api:pr-42
    env:
      - name: DB_PASSWORD
        valueFrom:
          generatedSecret: db-password
  - name: postgres
    image: postgres:17.2
    port: 5432
`

// stackSpec is the spec vesperctl sends for stackYAML.
var stackSpec = map[string]any{
	"ttl":              "48h0m0s",
	"generatedSecrets": []any{"db-password"},
	"components": []any{
		map[string]any{"name": "web", "image": "ghcr.io/acme/web:pr-42", "port": int64(3000), "expose": true},
		map[string]any{"name": "api", "image": "ghcr.io/acme/api:pr-42", "env": []any{
			map[string]any{"name": "DB_PASSWORD", "valueFrom": map[string]any{"generatedSecret": "db-password"}},
		}},
		map[string]any{"name": "postgres", "image": "postgres:17.2", "port": int64(5432)},
	},
}

// writeStack writes content to a file in a temporary directory, and returns
// its path.
func writeStack(t *testing.T, content string) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "stack.yaml")
	if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
		t.Fatalf("write %s: %v", path, err)
	}
	return path
}

// executeWithStdin runs vesperctl with args against client, reading stdin.
func executeWithStdin(t *testing.T, client *dynamicfake.FakeDynamicClient, stdin string, args ...string) (int, string, string) {
	t.Helper()
	var stdout, stderr bytes.Buffer
	opts := newGlobalOptions(emptyEnv)
	opts.now = func() time.Time { return testNow }
	root := newRootCmd(&stdout, &stderr, opts, &fakeFactory{opts: opts, client: client})
	root.SetIn(strings.NewReader(stdin))
	code := execute(root, args, &stderr)
	return code, stdout.String(), stderr.String()
}

func TestCreateFromFile(t *testing.T) {
	for _, tt := range []struct {
		name  string
		file  func(t *testing.T) string
		stdin string
	}{
		{"a file", func(t *testing.T) string { return writeStack(t, stackYAML) }, ""},
		{"stdin", func(*testing.T) string { return "-" }, stackYAML},
	} {
		t.Run(tt.name, func(t *testing.T) {
			client := newFakeClient()
			code, stdout, stderr := executeWithStdin(t, client, tt.stdin,
				"create", "pr-42", "-n", "team-a", "-f", tt.file(t))
			if code != exitOK {
				t.Fatalf("exit code = %d, stderr = %q", code, stderr)
			}
			if !strings.HasPrefix(stdout, `preview environment "pr-42" created in namespace "team-a"`) {
				t.Errorf("stdout = %q", stdout)
			}
			if got := createdSpec(t, client); !reflect.DeepEqual(got, stackSpec) {
				t.Errorf("spec =\n%#v\nwant\n%#v", got, stackSpec)
			}
		})
	}
}

func TestCreateFromFileDryRun(t *testing.T) {
	client := newFakeClient()
	code, stdout, stderr := executeCreate(t, client,
		"create", "pr-42", "-n", "team-a", "-f", writeStack(t, stackYAML), "--dry-run")
	if code != exitOK {
		t.Fatalf("exit code = %d, stderr = %q", code, stderr)
	}
	for _, want := range []string{"kind: PreviewEnvironment\n", "  name: pr-42\n", "  - expose: true\n",
		"      generatedSecret: db-password\n"} {
		if !strings.Contains(stdout, want) {
			t.Errorf("stdout =\n%s\nwant it to contain %q", stdout, want)
		}
	}
	if actions := client.Actions(); len(actions) != 0 {
		t.Errorf("requests sent: %v, want none", actions)
	}
}

// TestCreateFromFileErrors: a file that cannot be read or is not a valid
// spec, and -f with the flags of the spec, fail before any request.
func TestCreateFromFileErrors(t *testing.T) {
	missing := filepath.Join(t.TempDir(), "missing.yaml")
	tests := []struct {
		name      string
		args      func(t *testing.T) []string
		wantCode  int
		wantErr   string
		wantUsage bool
	}{
		{"-f with --image", func(t *testing.T) []string {
			return []string{"-f", writeStack(t, stackYAML), "--image", "a:1"}
		}, exitUsage, "-f cannot be combined with --image", true},
		{"-f with --ttl", func(t *testing.T) []string {
			return []string{"-f", writeStack(t, stackYAML), "--ttl", "2h"}
		}, exitUsage, "-f cannot be combined with --ttl", true},
		{"-f with --image-pull-secret", func(t *testing.T) []string {
			return []string{"-f", writeStack(t, stackYAML), "--image-pull-secret", "registry-acme"}
		}, exitUsage, "-f cannot be combined with --image-pull-secret", true},
		{"-f without a file name", func(*testing.T) []string {
			return []string{"-f", ""}
		}, exitUsage, "-f needs a file name", true},
		{"a missing file", func(*testing.T) []string {
			return []string{"-f", missing}
		}, exitFailure, "read the spec: open " + missing, false},
		{"an empty file", func(t *testing.T) []string {
			return []string{"-f", writeStack(t, "\n  \n")}
		}, exitUsage, "is empty: it must hold the spec of the preview", false},
		{"invalid YAML", func(t *testing.T) []string {
			return []string{"-f", writeStack(t, "components: [\n")}
		}, exitUsage, "is not a valid spec", false},
		{"a misspelled field", func(t *testing.T) []string {
			return []string{"-f", writeStack(t, "componets:\n  - name: web\n")}
		}, exitUsage, `is not a valid spec: unknown field "componets"`, false},
		{"a misspelled field of a component", func(t *testing.T) []string {
			return []string{"-f", writeStack(t, "components:\n  - name: web\n    imgae: a:1\n")}
		}, exitUsage, `is not a valid spec: unknown field "imgae"`, false},
		{"a whole manifest", func(t *testing.T) []string {
			return []string{"-f", writeStack(t, "apiVersion: vesper.eventide.dev/v1alpha1\nkind: PreviewEnvironment\nspec:\n  image: a:1\n")}
		}, exitUsage, "the file holds only the spec", false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			client := newFakeClient()
			args := append([]string{"create", "pr-42", "-n", "team-a"}, tt.args(t)...)
			code, stdout, stderr := executeCreate(t, client, args...)
			if code != tt.wantCode || stdout != "" || !strings.Contains(stderr, tt.wantErr) ||
				strings.Contains(stderr, "Usage:") != tt.wantUsage {
				t.Errorf("exit code %d, stdout %q, stderr %q; want %d, %q, usage shown: %t",
					code, stdout, stderr, tt.wantCode, tt.wantErr, tt.wantUsage)
			}
			if actions := client.Actions(); len(actions) != 0 {
				t.Errorf("requests sent: %v, want none", actions)
			}
		})
	}
}
