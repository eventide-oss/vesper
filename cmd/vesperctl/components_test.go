// Copyright 2026 The Vesper Authors
// SPDX-License-Identifier: Apache-2.0

package main

import (
	"bytes"
	"encoding/json"
	"reflect"
	"strings"
	"testing"
	"time"

	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/runtime"
)

// stackPreview returns a preview of three components: web is ready, api
// cannot pull its image, and the operator has not reported postgres yet.
func stackPreview() *unstructured.Unstructured {
	obj := newPreview("team-a", "pr-42", "Failed", 2*time.Hour)
	obj.Object["spec"] = map[string]any{
		"ttl":              "24h",
		"generatedSecrets": []any{"db-password"},
		"components": []any{
			map[string]any{"name": "web", "image": "ghcr.io/acme/web:pr-42", "port": int64(3000),
				"replicas": int64(1), "expose": true},
			map[string]any{"name": "api", "image": "ghcr.io/acme/api:pr-42", "port": int64(8080),
				"replicas": int64(1), "env": []any{
					map[string]any{"name": "DB_PASSWORD", "valueFrom": map[string]any{"generatedSecret": "db-password"}},
				}},
			map[string]any{"name": "postgres", "image": "postgres:17.2", "port": int64(5432), "replicas": int64(1)},
		},
	}
	obj.Object["status"] = map[string]any{
		"phase": "Failed",
		"components": []any{
			map[string]any{"name": "web", "ready": true},
			map[string]any{"name": "api", "ready": false, "reason": "ImagePullFailed",
				"message": "pod api-1 cannot pull image ghcr.io/acme/api:pr-42: not found"},
		},
	}
	return obj
}

func TestPrintComponents(t *testing.T) {
	var out bytes.Buffer
	if err := printPreviewDetails(&out, newPreviewSummary(*stackPreview()), testNow); err != nil {
		t.Fatalf("printPreviewDetails: %v", err)
	}
	want := "Spec:\n" +
		"  TTL:       24h\n" +
		"Components:\n" +
		"  NAME       IMAGE                    PORT   EXPOSED   READY       REASON            MESSAGE\n" +
		"  web        ghcr.io/acme/web:pr-42   3000   yes       yes         <none>            <none>\n" +
		"  api        ghcr.io/acme/api:pr-42   8080   no        no          ImagePullFailed   pod api-1 cannot pull image ghcr.io/acme/api:pr-42: not found\n" +
		"  postgres   postgres:17.2            5432   no        <unknown>   <none>            <none>\n" +
		"Conditions:  <none>\n"
	if !strings.Contains(out.String(), want) {
		t.Errorf("output =\n%s\nwant it to contain\n%s", out.String(), want)
	}
	for _, hidden := range []string{"  Image:", "  Env:", "DB_PASSWORD", "db-password"} {
		if strings.Contains(out.String(), hidden) {
			t.Errorf("output contains %q:\n%s", hidden, out.String())
		}
	}
}

// TestPrintPreviewDetailsOneImageUnchanged: the state of the one component
// of a preview of one image does not change what get prints.
func TestPrintPreviewDetailsOneImageUnchanged(t *testing.T) {
	print := func(obj *unstructured.Unstructured) string {
		var out bytes.Buffer
		if err := printPreviewDetails(&out, newPreviewSummary(*obj), testNow); err != nil {
			t.Fatalf("printPreviewDetails: %v", err)
		}
		return out.String()
	}
	before := readyPreview(testNow)
	after := readyPreview(testNow)
	status := after.Object["status"].(map[string]any)
	status["components"] = []any{map[string]any{"name": "app", "ready": true}}

	if got, want := print(after), print(before); got != want {
		t.Errorf("output with status.components =\n%s\nwant, as before\n%s", got, want)
	}
}

func TestComponentsJSON(t *testing.T) {
	data, err := json.Marshal(newPreviewSummary(*stackPreview()).Components)
	if err != nil {
		t.Fatalf("marshal: %v", err)
	}
	var got []map[string]any
	if err := json.Unmarshal(data, &got); err != nil {
		t.Fatalf("unmarshal: %v", err)
	}
	want := []map[string]any{
		{"name": "web", "image": "ghcr.io/acme/web:pr-42", "port": 3000.0, "replicas": 1.0, "expose": true,
			"envCount": 0.0, "ready": true},
		{"name": "api", "image": "ghcr.io/acme/api:pr-42", "port": 8080.0, "replicas": 1.0, "envCount": 1.0,
			"ready": false, "reason": "ImagePullFailed",
			"message": "pod api-1 cannot pull image ghcr.io/acme/api:pr-42: not found"},
		{"name": "postgres", "image": "postgres:17.2", "port": 5432.0, "replicas": 1.0, "envCount": 0.0},
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("components =\n%v\nwant\n%v", got, want)
	}
	if one := newPreviewSummary(*readyPreview(testNow)); one.Components != nil {
		t.Errorf("components of a preview of one image = %v, want none", one.Components)
	}
}

func TestListReadyComponents(t *testing.T) {
	oneImageReady := newPreview("team-a", "pr-1", "Ready", time.Hour)
	oneImageReady.Object["status"].(map[string]any)["components"] = []any{
		map[string]any{"name": "app", "ready": true},
	}
	oneImageStarting := newPreview("team-a", "pr-2", "Pending", time.Hour)
	oneImageStarting.Object["status"].(map[string]any)["components"] = []any{
		map[string]any{"name": "app", "ready": false, "reason": "Provisioning"},
	}
	client := newFakeClient([]runtime.Object{stackPreview(), oneImageReady, oneImageStarting}...)
	code, stdout, stderr := executeWith(t, []string{"list", "-n", "team-a"},
		func(opts *globalOptions) clientFactory { return &fakeFactory{opts: opts, client: client} })
	if code != exitOK {
		t.Fatalf("exit code = %d, stderr = %q", code, stderr)
	}
	want := "NAMESPACE   NAME    PHASE     READY   AGE\n" +
		"team-a      pr-1    Ready     1/1     60m\n" +
		"team-a      pr-2    Pending   0/1     60m\n" +
		"team-a      pr-42   Failed    1/3     120m\n"
	if stdout != want {
		t.Errorf("stdout =\n%s\nwant\n%s", stdout, want)
	}
}
