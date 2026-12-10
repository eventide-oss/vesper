// Copyright 2026 The Vesper Authors
// SPDX-License-Identifier: Apache-2.0

//go:build e2e

package e2e

import (
	"context"
	"errors"
	"fmt"
	"testing"
	"time"

	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/utils/ptr"
	"sigs.k8s.io/controller-runtime/pkg/client"

	vesperv1alpha1 "github.com/eventide-oss/vesper/api/v1alpha1"
	"github.com/eventide-oss/vesper/internal/controller"
)

// TestPreviewComponents runs a preview of two components (ADR-0008): it is
// Ready once both run, and a pod of the preview reaches each component by
// the name of its Service alone, on the port of the component, as the
// components reach each other.
func TestPreviewComponents(t *testing.T) {
	ctx := context.Background()
	c := newClient(t)

	ns := &corev1.Namespace{ObjectMeta: metav1.ObjectMeta{GenerateName: "vesper-e2e-"}}
	if err := c.Create(ctx, ns); err != nil {
		t.Fatalf("create namespace: %v", err)
	}
	const image = "nginxinc/nginx-unprivileged:1.27"
	preview := &vesperv1alpha1.PreviewEnvironment{
		ObjectMeta: metav1.ObjectMeta{Namespace: ns.Name, Name: "pr-stack"},
		Spec: vesperv1alpha1.PreviewEnvironmentSpec{Components: []vesperv1alpha1.Component{
			{Name: "web", Image: image, Port: 8080, Expose: true},
			{Name: "api", Image: image, Port: 8080},
		}},
	}
	previewNamespace := controller.NamespaceName(preview.Namespace, preview.Name)
	t.Cleanup(func() { cleanup(t, c, ns.Name, previewNamespace) })
	if err := c.Create(ctx, preview); err != nil {
		t.Fatalf("create preview: %v", err)
	}
	waitForReady(t, c, preview)

	expectReachable(t, c, previewNamespace, "api", 8080, true)
	expectReachable(t, c, previewNamespace, "web", 8080, true)
}

// seedImage is built and loaded into the cluster by hack/test-e2e.sh, from
// test/e2e/testdata/seed: postgres with a table seeded on its first start.
const seedImage = "vesper-e2e/seed:e2e"

// postgresUser is the user of the official postgres image.
const postgresUser = 999

// TestPreviewDatabase runs the official postgres image, through a seed image
// built FROM it, as a component (ADR-0008): with runAsUser it starts under
// the restricted profile, it writes its data to an emptyDir volume, and it
// loads the SQL of the image on its first start.
func TestPreviewDatabase(t *testing.T) {
	ctx := context.Background()
	c := newClient(t)

	ns := &corev1.Namespace{ObjectMeta: metav1.ObjectMeta{GenerateName: "vesper-e2e-"}}
	if err := c.Create(ctx, ns); err != nil {
		t.Fatalf("create namespace: %v", err)
	}
	preview := &vesperv1alpha1.PreviewEnvironment{
		ObjectMeta: metav1.ObjectMeta{Namespace: ns.Name, Name: "pr-db"},
		Spec: vesperv1alpha1.PreviewEnvironmentSpec{GeneratedSecrets: []string{"postgres-password"}, Components: []vesperv1alpha1.Component{
			{Name: "web", Image: "nginxinc/nginx-unprivileged:1.27", Port: 8080, Expose: true},
			{
				Name: "postgres", Image: seedImage, Port: 5432,
				RunAsUser: ptr.To[int64](postgresUser),
				Volumes:   []vesperv1alpha1.Volume{{Path: "/var/lib/postgresql/data", SizeLimit: "1Gi"}},
				Env: []vesperv1alpha1.EnvVar{
					// The volume belongs to root: postgres creates its data
					// directory below it, as its own user.
					{Name: "PGDATA", Value: "/var/lib/postgresql/data/pgdata"},
					{Name: "POSTGRES_PASSWORD", ValueFrom: &vesperv1alpha1.EnvVarSource{GeneratedSecret: "postgres-password"}},
				},
			},
		}},
	}
	previewNamespace := controller.NamespaceName(preview.Namespace, preview.Name)
	t.Cleanup(func() { cleanup(t, c, ns.Name, previewNamespace) })
	if err := c.Create(ctx, preview); err != nil {
		t.Fatalf("create preview: %v", err)
	}
	waitForReady(t, c, preview)

	// Available does not mean that postgres accepts connections yet: it
	// first runs the seed on a temporary server. The client logs in with the
	// password the operator generated: its Secret works without the operator
	// listing or watching Secrets.
	query := `psql -h postgres -U postgres -tAc "SELECT name FROM seeded" | grep -qx vesper`
	password := corev1.EnvVar{Name: "PGPASSWORD", ValueFrom: &corev1.EnvVarSource{SecretKeyRef: &corev1.SecretKeySelector{
		LocalObjectReference: corev1.LocalObjectReference{Name: controller.GeneratedSecretName}, Key: "postgres-password",
	}}}
	eventually(t, readyTimeout, func() error {
		ok, err := runPod(t, c, previewNamespace, "postgres:17.2", postgresUser, query, password)
		if err != nil {
			return err
		}
		if !ok {
			return errors.New("the seeded row is not readable yet")
		}
		return nil
	})
}

// The images of the stack of TestPreviewStack, built and loaded into the
// cluster by hack/test-e2e.sh, from test/e2e/testdata/stack.
const (
	stackWebImage = "vesper-e2e/web:e2e"
	stackAPIImage = "vesper-e2e/api:e2e"
)

// TestPreviewStack runs the stack of vesper-demo (ADR-0008): a frontend, an
// API and a seeded database. A request to the frontend reads the seeded row
// through the API, so it crosses the three components, by the names of their
// Services, inside the network policy of the preview.
func TestPreviewStack(t *testing.T) {
	ctx := context.Background()
	c := newClient(t)

	ns := &corev1.Namespace{ObjectMeta: metav1.ObjectMeta{GenerateName: "vesper-e2e-"}}
	if err := c.Create(ctx, ns); err != nil {
		t.Fatalf("create namespace: %v", err)
	}
	password := vesperv1alpha1.EnvVarSource{GeneratedSecret: "postgres-password"}
	preview := &vesperv1alpha1.PreviewEnvironment{
		ObjectMeta: metav1.ObjectMeta{Namespace: ns.Name, Name: "pr-full-stack"},
		Spec: vesperv1alpha1.PreviewEnvironmentSpec{GeneratedSecrets: []string{"postgres-password"}, Components: []vesperv1alpha1.Component{
			{Name: "web", Image: stackWebImage, Port: 8080, Expose: true},
			{
				Name: "api", Image: stackAPIImage, Port: 8080,
				Env: []vesperv1alpha1.EnvVar{{Name: "DATABASE_PASSWORD", ValueFrom: &password}},
			},
			{
				Name: "postgres", Image: seedImage, Port: 5432,
				RunAsUser: ptr.To[int64](postgresUser),
				Volumes:   []vesperv1alpha1.Volume{{Path: "/var/lib/postgresql/data", SizeLimit: "1Gi"}},
				Env: []vesperv1alpha1.EnvVar{
					{Name: "PGDATA", Value: "/var/lib/postgresql/data/pgdata"},
					{Name: "POSTGRES_PASSWORD", ValueFrom: &password},
				},
			},
		}},
	}
	previewNamespace := controller.NamespaceName(preview.Namespace, preview.Name)
	t.Cleanup(func() { cleanup(t, c, ns.Name, previewNamespace) })
	if err := c.Create(ctx, preview); err != nil {
		t.Fatalf("create preview: %v", err)
	}
	waitForReady(t, c, preview)

	// The components start in no order, and postgres seeds itself after its
	// pod is Available: the API answers 503 until then, and wget fails.
	request := "wget -qO- -T 10 http://web:8080/api/name | grep -qx vesper"
	eventually(t, readyTimeout, func() error {
		ok, err := runPod(t, c, previewNamespace, "busybox:1.36", 65534, request)
		if err != nil {
			return err
		}
		if !ok {
			return errors.New("the frontend does not answer the seeded row through the API yet")
		}
		return nil
	})
}

// runPod runs script with sh in a pod of namespace, from image as user, and
// reports whether it succeeded, with the variables env. The pod meets the
// restricted profile.
func runPod(t *testing.T, c client.Client, namespace, image string, user int64, script string, env ...corev1.EnvVar) (bool, error) {
	t.Helper()
	ctx := context.Background()
	pod := &corev1.Pod{
		ObjectMeta: metav1.ObjectMeta{Namespace: namespace, GenerateName: "client-"},
		Spec: corev1.PodSpec{
			RestartPolicy:                corev1.RestartPolicyNever,
			AutomountServiceAccountToken: ptr.To(false),
			SecurityContext: &corev1.PodSecurityContext{
				RunAsNonRoot:   ptr.To(true),
				RunAsUser:      ptr.To(user),
				SeccompProfile: &corev1.SeccompProfile{Type: corev1.SeccompProfileTypeRuntimeDefault},
			},
			Containers: []corev1.Container{{
				Name:    "client",
				Image:   image,
				Command: []string{"sh", "-c", script},
				Env:     env,
				SecurityContext: &corev1.SecurityContext{
					AllowPrivilegeEscalation: ptr.To(false),
					Capabilities:             &corev1.Capabilities{Drop: []corev1.Capability{"ALL"}},
				},
			}},
		},
	}
	if err := c.Create(ctx, pod); err != nil {
		return false, fmt.Errorf("create client: %w", err)
	}
	defer func() {
		if err := c.Delete(ctx, pod); err != nil {
			t.Logf("delete client %s/%s: %v", namespace, pod.Name, err)
		}
	}()
	deadline := time.Now().Add(readyTimeout) // the node may pull the image
	for {
		if err := c.Get(ctx, client.ObjectKeyFromObject(pod), pod); err != nil {
			return false, err
		}
		switch pod.Status.Phase {
		case corev1.PodSucceeded:
			return true, nil
		case corev1.PodFailed:
			return false, nil
		}
		if time.Now().After(deadline) {
			return false, fmt.Errorf("client %s/%s still %s after %s", namespace, pod.Name, pod.Status.Phase, readyTimeout)
		}
		time.Sleep(pollInterval)
	}
}
