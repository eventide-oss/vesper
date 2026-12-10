// Copyright 2026 The Vesper Authors
// SPDX-License-Identifier: Apache-2.0

package controller

import (
	"context"
	"encoding/json"
	"strings"
	"testing"

	"github.com/go-logr/logr/funcr"
	appsv1 "k8s.io/api/apps/v1"
	corev1 "k8s.io/api/core/v1"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	"k8s.io/apimachinery/pkg/api/meta"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/types"
	ctrl "sigs.k8s.io/controller-runtime"
	"sigs.k8s.io/controller-runtime/pkg/client"
	logf "sigs.k8s.io/controller-runtime/pkg/log"

	vesperv1alpha1 "github.com/eventide-oss/vesper/api/v1alpha1"
)

// testRegistryAuth is the content of a pull Secret in these tests: fake
// credentials, recognizable in logs, events and statuses.
const testRegistryAuth = `{"auths":{"ghcr.io":{"auth":"cmVnaXN0cnktcm9ib3Q6ZmFrZS10b2tlbg=="}}}`

// newPullSecret returns a pull Secret of team-a that opted in, with a key
// and an annotation that must not be copied.
func newPullSecret() *corev1.Secret {
	return &corev1.Secret{
		ObjectMeta: metav1.ObjectMeta{
			Namespace: "team-a", Name: "registry-acme",
			Labels:      map[string]string{LabelImagePull: "true"},
			Annotations: map[string]string{"owner": "platform-team"},
		},
		Type: corev1.SecretTypeDockerConfigJson,
		Data: map[string][]byte{
			corev1.DockerConfigJsonKey: []byte(testRegistryAuth),
			"note":                     []byte("not for previews"),
		},
	}
}

func newPullSecretPreview() *vesperv1alpha1.PreviewEnvironment {
	preview := newStackPreview()
	preview.Spec.ImagePullSecret = "registry-acme"
	return preview
}

// getImagePullSecret returns the copy in the preview namespace, or nil.
func getImagePullSecret(t *testing.T, r *PreviewEnvironmentReconciler) *corev1.Secret {
	t.Helper()
	var secret corev1.Secret
	key := types.NamespacedName{Namespace: NamespaceName("team-a", "pr-42"), Name: ImagePullSecretName}
	err := r.Get(context.Background(), key, &secret)
	if apierrors.IsNotFound(err) {
		return nil
	} else if err != nil {
		t.Fatalf("get secret: %v", err)
	}
	return &secret
}

func setImagePullSecret(t *testing.T, r *PreviewEnvironmentReconciler, name string) {
	t.Helper()
	preview := getPreview(t, r)
	preview.Spec.ImagePullSecret = name
	if err := r.Update(context.Background(), preview); err != nil {
		t.Fatalf("update preview: %v", err)
	}
}

func updateSource(t *testing.T, r *PreviewEnvironmentReconciler, change func(*corev1.Secret)) {
	t.Helper()
	var src corev1.Secret
	if err := r.Get(context.Background(), types.NamespacedName{Namespace: "team-a", Name: "registry-acme"}, &src); err != nil {
		t.Fatalf("get source: %v", err)
	}
	change(&src)
	if err := r.Update(context.Background(), &src); err != nil {
		t.Fatalf("update source: %v", err)
	}
}

// TestReconcileCopiesImagePullSecret checks the copy: the credentials only,
// with the labels of the preview, named by every pod and mounted by none.
func TestReconcileCopiesImagePullSecret(t *testing.T) {
	r := newReconciler(t, newPullSecretPreview(), newPullSecret())
	req := ctrl.Request{NamespacedName: types.NamespacedName{Namespace: "team-a", Name: "pr-42"}}
	result, err := r.Reconcile(context.Background(), req)
	if err != nil {
		t.Fatalf("Reconcile: %v", err)
	}
	if result.RequeueAfter <= 0 || result.RequeueAfter > pullSecretResync {
		t.Errorf("requeue after %s, want at most %s, to read the source again", result.RequeueAfter, pullSecretResync)
	}

	secret := getImagePullSecret(t, r)
	if secret == nil {
		t.Fatal("no copy of the pull secret")
	}
	if secret.Type != corev1.SecretTypeDockerConfigJson {
		t.Errorf("type = %q, want %s", secret.Type, corev1.SecretTypeDockerConfigJson)
	}
	if !ownedBy(secret, getPreview(t, r)) {
		t.Errorf("labels = %v, want those of the preview", secret.Labels)
	}
	if secret.Labels[LabelImagePull] != "" || len(secret.Annotations) != 0 {
		t.Errorf("labels %v and annotations %v of the source were copied", secret.Labels, secret.Annotations)
	}
	if len(secret.Data) != 1 || string(secret.Data[corev1.DockerConfigJsonKey]) != testRegistryAuth {
		t.Errorf("data has %d keys, want only %s, equal to the source", len(secret.Data), corev1.DockerConfigJsonKey)
	}

	for _, c := range []string{"web", "api", "postgres"} {
		pod := getComponentDeployment(t, r, c).Spec.Template.Spec
		if len(pod.ImagePullSecrets) != 1 || pod.ImagePullSecrets[0].Name != ImagePullSecretName {
			t.Errorf("%s: imagePullSecrets = %v, want [%s]", c, pod.ImagePullSecrets, ImagePullSecretName)
		}
		assertNotMounted(t, c, pod)
	}
}

// assertNotMounted checks that no container of pod can read the pull
// Secret: no volume of it, no variable from it, and no token for the API.
func assertNotMounted(t *testing.T, component string, pod corev1.PodSpec) {
	t.Helper()
	if pod.AutomountServiceAccountToken == nil || *pod.AutomountServiceAccountToken {
		t.Errorf("%s: the pods get a token for the API", component)
	}
	for _, v := range pod.Volumes {
		if v.Secret != nil || v.Projected != nil {
			t.Errorf("%s: volume %s mounts a Secret", component, v.Name)
		}
	}
	for _, c := range pod.Containers {
		for _, e := range c.Env {
			if e.ValueFrom != nil && e.ValueFrom.SecretKeyRef != nil && e.ValueFrom.SecretKeyRef.Name == ImagePullSecretName {
				t.Errorf("%s: variable %s reads the pull secret", component, e.Name)
			}
		}
		for _, f := range c.EnvFrom {
			if f.SecretRef != nil {
				t.Errorf("%s: envFrom reads Secret %s", component, f.SecretRef.Name)
			}
		}
	}
}

// TestReconcileFollowsImagePullSecret checks that a rotation reaches the
// copy, that nothing is written when nothing changed, and that the copy
// goes when the spec no longer names a Secret.
func TestReconcileFollowsImagePullSecret(t *testing.T) {
	r := newReconciler(t, newPullSecretPreview(), newPullSecret())
	reconcileOnce(t, r)
	first := getImagePullSecret(t, r)

	reconcileOnce(t, r)
	if again := getImagePullSecret(t, r); again.ResourceVersion != first.ResourceVersion {
		t.Error("a reconciliation with no change updated the copy")
	}

	rotated := `{"auths":{"ghcr.io":{"auth":"cm90YXRlZA=="}}}`
	updateSource(t, r, func(s *corev1.Secret) { s.Data[corev1.DockerConfigJsonKey] = []byte(rotated) })
	reconcileOnce(t, r)
	if got := string(getImagePullSecret(t, r).Data[corev1.DockerConfigJsonKey]); got != rotated {
		t.Error("the rotated credentials did not reach the copy")
	}

	setImagePullSecret(t, r, "")
	reconcileOnce(t, r)
	if getImagePullSecret(t, r) != nil {
		t.Error("the copy is still there after imagePullSecret was removed")
	}
	if pod := getComponentDeployment(t, r, "web").Spec.Template.Spec; len(pod.ImagePullSecrets) != 0 {
		t.Errorf("imagePullSecrets = %v, want none", pod.ImagePullSecrets)
	}
}

// TestReconcileRefusesImagePullSecret checks the Secrets that cannot be
// used: the preview fails before any Deployment, nothing is copied, and the
// message names the Secret.
func TestReconcileRefusesImagePullSecret(t *testing.T) {
	tests := []struct {
		name    string
		change  func(*corev1.Secret) // nil: no source at all
		message string
	}{
		{"missing", nil, "not found"},
		{"without the label", func(s *corev1.Secret) { delete(s.Labels, LabelImagePull) }, "does not have the label"},
		{"label not true", func(s *corev1.Secret) { s.Labels[LabelImagePull] = "yes" }, "does not have the label"},
		{"opaque", func(s *corev1.Secret) { s.Type = corev1.SecretTypeOpaque }, "is of type"},
		{"no credentials", func(s *corev1.Secret) { delete(s.Data, corev1.DockerConfigJsonKey) }, "has no"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			objs := []client.Object{newPullSecretPreview()}
			if tt.change != nil {
				src := newPullSecret()
				tt.change(src)
				objs = append(objs, src)
			}
			r := newReconciler(t, objs...)
			reconcileOnce(t, r)

			p := getPreview(t, r)
			wantCondition(t, p, "Ready", metav1.ConditionFalse, vesperv1alpha1.ReasonImagePullSecretInvalid)
			if p.Status.Phase != vesperv1alpha1.PhaseFailed {
				t.Errorf("phase = %s, want Failed", p.Status.Phase)
			}
			ready := meta.FindStatusCondition(p.Status.Conditions, "Ready")
			if ready == nil {
				t.Fatal("no Ready condition")
			}
			if !strings.Contains(ready.Message, "team-a/registry-acme") || !strings.Contains(ready.Message, tt.message) {
				t.Errorf("message %q, want the secret and %q", ready.Message, tt.message)
			}
			var deployments appsv1.DeploymentList
			if err := r.List(context.Background(), &deployments, client.InNamespace(NamespaceName("team-a", "pr-42"))); err != nil {
				t.Fatal(err)
			}
			if len(deployments.Items) != 0 {
				t.Errorf("%d Deployments were created, want none", len(deployments.Items))
			}
			if getImagePullSecret(t, r) != nil {
				t.Error("an unusable secret was copied")
			}
		})
	}
}

// TestReconcileRevokesImagePullSecret checks that removing the label of a
// source deletes the copies made from it.
func TestReconcileRevokesImagePullSecret(t *testing.T) {
	r := newReconciler(t, newPullSecretPreview(), newPullSecret())
	reconcileOnce(t, r)
	if getImagePullSecret(t, r) == nil {
		t.Fatal("no copy of the pull secret")
	}
	updateSource(t, r, func(s *corev1.Secret) { delete(s.Labels, LabelImagePull) })
	reconcileOnce(t, r)
	if getImagePullSecret(t, r) != nil {
		t.Error("the copy is still there after the source lost its label")
	}
	wantCondition(t, getPreview(t, r), "Ready", metav1.ConditionFalse, vesperv1alpha1.ReasonImagePullSecretInvalid)
}

// TestReconcileLeavesForeignImagePullSecret checks that a Secret image-pull
// that Vesper did not create is neither overwritten nor deleted.
func TestReconcileLeavesForeignImagePullSecret(t *testing.T) {
	foreign := &corev1.Secret{
		ObjectMeta: metav1.ObjectMeta{Namespace: NamespaceName("team-a", "pr-42"), Name: ImagePullSecretName},
		Type:       corev1.SecretTypeDockerConfigJson,
		Data:       map[string][]byte{corev1.DockerConfigJsonKey: []byte(`{"auths":{}}`)},
	}
	r := newReconciler(t, newPullSecretPreview(), newPullSecret(), foreign)
	req := ctrl.Request{NamespacedName: types.NamespacedName{Namespace: "team-a", Name: "pr-42"}}
	if _, err := r.Reconcile(context.Background(), req); err == nil {
		t.Fatal("Reconcile succeeded, want an error about the foreign secret")
	}
	if got := string(getImagePullSecret(t, r).Data[corev1.DockerConfigJsonKey]); got != `{"auths":{}}` {
		t.Error("the foreign secret was changed")
	}

	// Removing the field must not delete it either.
	setImagePullSecret(t, r, "")
	if _, err := r.Reconcile(context.Background(), req); err != nil {
		t.Fatalf("Reconcile: %v", err)
	}
	if getImagePullSecret(t, r) == nil {
		t.Error("the foreign secret was deleted")
	}
}

// TestImagePullSecretIsNotDisclosed checks that the credentials appear in no
// log, event or status, whether the Secret is copied or refused.
func TestImagePullSecretIsNotDisclosed(t *testing.T) {
	r := newReconciler(t, newPullSecretPreview(), newPullSecret())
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
	updateSource(t, r, func(s *corev1.Secret) { delete(s.Labels, LabelImagePull) })
	reconcile()

	if !strings.Contains(logs.String(), "copied the image pull secret") {
		t.Fatalf("the logs were not captured:\n%s", logs.String())
	}
	status, err := json.Marshal(getPreview(t, r).Status)
	if err != nil {
		t.Fatal(err)
	}
	events := strings.Join(takeEvents(rec), "\n")
	for where, text := range map[string]string{"logs": logs.String(), "events": events, "status": string(status)} {
		for _, part := range []string{testRegistryAuth, "cmVnaXN0cnktcm9ib3Q6ZmFrZS10b2tlbg=="} {
			if strings.Contains(text, part) {
				t.Errorf("the credentials are in the %s", where)
			}
		}
	}
}
