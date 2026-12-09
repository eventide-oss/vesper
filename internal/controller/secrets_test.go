// Copyright 2026 The Vesper Authors
// SPDX-License-Identifier: Apache-2.0

package controller

import (
	"context"
	"encoding/json"
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/go-logr/logr/funcr"
	appsv1 "k8s.io/api/apps/v1"
	corev1 "k8s.io/api/core/v1"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/types"
	ctrl "sigs.k8s.io/controller-runtime"
	"sigs.k8s.io/controller-runtime/pkg/client"
	logf "sigs.k8s.io/controller-runtime/pkg/log"

	vesperv1alpha1 "github.com/eventide-oss/vesper/api/v1alpha1"
)

// newSecretsPreview returns newStackPreview with a generated password, read
// by the API and by the database.
func newSecretsPreview() *vesperv1alpha1.PreviewEnvironment {
	preview := newStackPreview()
	preview.Spec.GeneratedSecrets = []string{"postgres-password"}
	password := &vesperv1alpha1.EnvVarSource{GeneratedSecret: "postgres-password"}
	preview.Spec.Components[1].Env = append(preview.Spec.Components[1].Env,
		vesperv1alpha1.EnvVar{Name: "DATABASE_PASSWORD", ValueFrom: password})
	preview.Spec.Components[2].Env = []vesperv1alpha1.EnvVar{{Name: "POSTGRES_PASSWORD", ValueFrom: password}}
	return preview
}

func getGeneratedSecret(t *testing.T, r *PreviewEnvironmentReconciler) *corev1.Secret {
	t.Helper()
	var secret corev1.Secret
	key := types.NamespacedName{Namespace: NamespaceName("team-a", "pr-42"), Name: GeneratedSecretName}
	if err := r.Get(context.Background(), key, &secret); err != nil {
		t.Fatalf("get secret: %v", err)
	}
	return &secret
}

// setGeneratedSecrets replaces spec.generatedSecrets of the preview pr-42.
func setGeneratedSecrets(t *testing.T, r *PreviewEnvironmentReconciler, names ...string) {
	t.Helper()
	preview := getPreview(t, r)
	preview.Spec.GeneratedSecrets = names
	if err := r.Update(context.Background(), preview); err != nil {
		t.Fatalf("update preview: %v", err)
	}
}

func getComponentDeployment(t *testing.T, r *PreviewEnvironmentReconciler, name string) *appsv1.Deployment {
	t.Helper()
	var d appsv1.Deployment
	key := types.NamespacedName{Namespace: NamespaceName("team-a", "pr-42"), Name: name}
	if err := r.Get(context.Background(), key, &d); err != nil {
		t.Fatalf("get deployment %s: %v", name, err)
	}
	return &d
}

func TestGenerateValue(t *testing.T) {
	seen := map[string]bool{}
	for range 100 {
		value, err := generateValue()
		if err != nil {
			t.Fatal(err)
		}
		if len(value) != generatedSecretLength {
			t.Fatalf("value of %d characters, want %d", len(value), generatedSecretLength)
		}
		for _, c := range value {
			if !strings.ContainsRune(generatedSecretAlphabet, rune(c)) {
				t.Fatalf("value holds %q, not a letter or a digit", c)
			}
		}
		if seen[string(value)] {
			t.Fatal("the same value was generated twice")
		}
		seen[string(value)] = true
	}
}

// TestReconcileGeneratesSecrets checks that a generated value is created in
// the Secret of the preview, and that the containers read it from there.
func TestReconcileGeneratesSecrets(t *testing.T) {
	r := newReconciler(t, newSecretsPreview())
	reconcileOnce(t, r)

	secret := getGeneratedSecret(t, r)
	if !ownedBy(secret, newPreview()) {
		t.Errorf("secret labels = %v, want those of the preview", secret.Labels)
	}
	if secret.Type != corev1.SecretTypeOpaque {
		t.Errorf("secret type = %q, want Opaque", secret.Type)
	}
	if len(secret.Data) != 1 || len(secret.Data["postgres-password"]) != generatedSecretLength {
		t.Errorf("secret data has keys %v, want postgres-password with a value of %d characters",
			slices.Sorted(maps.Keys(secret.Data)), generatedSecretLength)
	}

	want := corev1.EnvVar{Name: "POSTGRES_PASSWORD", ValueFrom: &corev1.EnvVarSource{
		SecretKeyRef: &corev1.SecretKeySelector{
			LocalObjectReference: corev1.LocalObjectReference{Name: GeneratedSecretName},
			Key:                  "postgres-password",
		},
	}}
	d := getComponentDeployment(t, r, "postgres")
	if env := d.Spec.Template.Spec.Containers[0].Env; len(env) != 1 || env[0].String() != want.String() {
		t.Errorf("env of postgres = %v, want %v", env, want)
	}
	d = getComponentDeployment(t, r, "api")
	if env := d.Spec.Template.Spec.Containers[0].Env; len(env) != 2 || env[0].Value != "postgres" ||
		env[1].ValueFrom == nil || env[1].ValueFrom.SecretKeyRef.Key != "postgres-password" {
		t.Errorf("env of api = %v, want DATABASE_HOST and DATABASE_PASSWORD from the secret", env)
	}
}

// TestReconcileKeepsGeneratedSecrets checks that a value never changes: not
// across reconciliations, nor when other names are added or removed.
func TestReconcileKeepsGeneratedSecrets(t *testing.T) {
	r := newReconciler(t, newSecretsPreview())
	reconcileOnce(t, r)
	first := getGeneratedSecret(t, r)
	password := string(first.Data["postgres-password"])

	reconcileOnce(t, r)
	if again := getGeneratedSecret(t, r); again.ResourceVersion != first.ResourceVersion {
		t.Errorf("a second reconciliation updated the secret")
	}

	setGeneratedSecrets(t, r, "postgres-password", "session-key")
	reconcileOnce(t, r)
	secret := getGeneratedSecret(t, r)
	if string(secret.Data["postgres-password"]) != password {
		t.Error("adding a name changed the value of postgres-password")
	}
	session := string(secret.Data["session-key"])
	if len(session) != generatedSecretLength || session == password {
		t.Errorf("session-key has %d characters, want a new value of %d", len(session), generatedSecretLength)
	}

	setGeneratedSecrets(t, r, "session-key")
	reconcileOnce(t, r)
	secret = getGeneratedSecret(t, r)
	if _, ok := secret.Data["postgres-password"]; ok || string(secret.Data["session-key"]) != session {
		t.Errorf("after removing postgres-password, keys %v; want session-key only, unchanged",
			slices.Sorted(maps.Keys(secret.Data)))
	}
}

// TestReconcileDeletesGeneratedSecrets checks that the Secret goes once the
// spec names no generated secret, and that none is created without them.
func TestReconcileDeletesGeneratedSecrets(t *testing.T) {
	preview := newSecretsPreview()
	preview.Spec.Components[1].Env = preview.Spec.Components[1].Env[:1]
	preview.Spec.Components[2].Env = nil
	r := newReconciler(t, preview)
	reconcileOnce(t, r)
	getGeneratedSecret(t, r)

	setGeneratedSecrets(t, r)
	reconcileOnce(t, r)
	var secret corev1.Secret
	key := types.NamespacedName{Namespace: NamespaceName("team-a", "pr-42"), Name: GeneratedSecretName}
	if err := r.Get(context.Background(), key, &secret); !apierrors.IsNotFound(err) {
		t.Errorf("get secret: %v, want NotFound", err)
	}
}

// TestReconcileLeavesForeignSecret checks that a Secret of the same name that
// Vesper did not create is neither read into the pods nor changed.
func TestReconcileLeavesForeignSecret(t *testing.T) {
	foreign := &corev1.Secret{
		ObjectMeta: metav1.ObjectMeta{Namespace: NamespaceName("team-a", "pr-42"), Name: GeneratedSecretName},
		Data:       map[string][]byte{"postgres-password": []byte("chosen-by-someone-else")},
	}
	r := newReconciler(t, newSecretsPreview(), foreign)
	req := ctrl.Request{NamespacedName: types.NamespacedName{Namespace: "team-a", Name: "pr-42"}}
	if _, err := r.Reconcile(context.Background(), req); err == nil {
		t.Fatal("Reconcile succeeded, want an error about the foreign secret")
	}
	secret := getGeneratedSecret(t, r)
	if string(secret.Data["postgres-password"]) != "chosen-by-someone-else" || len(secret.Labels) != 0 {
		t.Errorf("the foreign secret was changed: %v", secret)
	}
	var d appsv1.Deployment
	err := r.Get(context.Background(), client.ObjectKey{Namespace: foreign.Namespace, Name: "postgres"}, &d)
	if !apierrors.IsNotFound(err) {
		t.Errorf("get deployment postgres: %v, want NotFound: no pod may read the foreign secret", err)
	}
	checkStatus(t, getPreview(t, r), vesperv1alpha1.PhaseFailed, vesperv1alpha1.ReasonReconcileError)
}

// TestGeneratedSecretsAreNotDisclosed reconciles a preview with generated
// secrets, adds one and removes it, and checks that no value appears in the
// logs, the events or the status.
func TestGeneratedSecretsAreNotDisclosed(t *testing.T) {
	r := newReconciler(t, newSecretsPreview())
	rec := withRecorder(r)
	var logs strings.Builder
	logger := funcr.New(func(prefix, args string) { logs.WriteString(prefix + args + "\n") }, funcr.Options{Verbosity: 10})
	ctx := logf.IntoContext(context.Background(), logger)
	req := ctrl.Request{NamespacedName: types.NamespacedName{Namespace: "team-a", Name: "pr-42"}}

	reconcile := func() {
		t.Helper()
		if _, err := r.Reconcile(ctx, req); err != nil {
			t.Fatalf("Reconcile: %v", err)
		}
	}
	reconcile()
	setGeneratedSecrets(t, r, "postgres-password", "session-key")
	reconcile()
	secret := getGeneratedSecret(t, r)
	setGeneratedSecrets(t, r, "postgres-password")
	reconcile()

	if !strings.Contains(logs.String(), "created the generated secrets") {
		t.Fatalf("the logs were not captured:\n%s", logs.String())
	}
	status, err := json.Marshal(getPreview(t, r).Status)
	if err != nil {
		t.Fatal(err)
	}
	events := strings.Join(takeEvents(rec), "\n")
	for name, value := range secret.Data {
		for where, text := range map[string]string{"logs": logs.String(), "events": events, "status": string(status)} {
			if strings.Contains(text, string(value)) {
				t.Errorf("the value of %s is in the %s", name, where)
			}
		}
	}
}

// TestSecretsAreNotCached checks the options of the manager: the client reads
// Secrets from the API server, and the cache holds none, so the operator
// needs no right to list or watch them.
func TestSecretsAreNotCached(t *testing.T) {
	if !slices.ContainsFunc(UncachedObjects(), func(o client.Object) bool { _, ok := o.(*corev1.Secret); return ok }) {
		t.Error("UncachedObjects does not hold Secrets")
	}
	for obj := range CacheByObject() {
		if _, ok := obj.(*corev1.Secret); ok {
			t.Error("CacheByObject configures a cache of Secrets")
		}
	}
}
