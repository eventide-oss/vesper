// Copyright 2026 The Vesper Authors
// SPDX-License-Identifier: Apache-2.0

package controller

import (
	"context"
	"crypto/rand"
	"fmt"
	"maps"
	"math/big"
	"slices"

	corev1 "k8s.io/api/core/v1"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"sigs.k8s.io/controller-runtime/pkg/client"
	logf "sigs.k8s.io/controller-runtime/pkg/log"

	vesperv1alpha1 "github.com/eventide-oss/vesper/api/v1alpha1"
)

const (
	// GeneratedSecretName is the name of the Secret, in the preview
	// namespace, that holds the values of spec.generatedSecrets (ADR-0008).
	GeneratedSecretName = "generated-secrets"
	// generatedSecretLength is the number of characters of a generated
	// value: 32 letters and digits, about 190 bits.
	generatedSecretLength = 32
	// generatedSecretAlphabet holds only letters and digits, so that a value
	// fits in a URL or a connection string without escaping.
	generatedSecretAlphabet = "ABCDEFGHIJKLMNOPQRSTUVWXYZabcdefghijklmnopqrstuvwxyz0123456789"
)

// +kubebuilder:rbac:groups="",resources=secrets,verbs=get;create;update;delete

// UncachedObjects are the kinds the client of the manager reads from the API
// server, never from its cache: Secrets. The cache would list and watch every
// Secret of the cluster, and keep them in memory; the operator only ever gets
// the Secret of a preview by its name (ADR-0008).
func UncachedObjects() []client.Object {
	return []client.Object{&corev1.Secret{}}
}

// generateValue returns a new secret value: generatedSecretLength characters
// drawn uniformly from generatedSecretAlphabet with crypto/rand.
func generateValue() ([]byte, error) {
	value := make([]byte, generatedSecretLength)
	n := big.NewInt(int64(len(generatedSecretAlphabet)))
	for i := range value {
		k, err := rand.Int(rand.Reader, n)
		if err != nil {
			return nil, fmt.Errorf("generate a secret value: %w", err)
		}
		value[i] = generatedSecretAlphabet[k.Int64()]
	}
	return value, nil
}

// ensureGeneratedSecrets keeps the Secret generated-secrets of the preview in
// step with spec.generatedSecrets: it generates a value for each new name,
// keeps the value of every name it already holds, so that a value never
// changes for the life of the preview, and drops the names removed from the
// spec. Without generatedSecrets, it deletes the Secret.
//
// Values are never logged, nor put in an error, an event or the status: only
// names are.
func (r *PreviewEnvironmentReconciler) ensureGeneratedSecrets(
	ctx context.Context, preview *vesperv1alpha1.PreviewEnvironment, namespace string,
) error {
	names := preview.Spec.GeneratedSecrets
	// Secrets are in UncachedObjects: this Get reads the API server.
	var secret corev1.Secret
	err := r.Get(ctx, client.ObjectKey{Namespace: namespace, Name: GeneratedSecretName}, &secret)
	switch {
	case apierrors.IsNotFound(err):
		if len(names) == 0 {
			return nil
		}
		secret = corev1.Secret{
			ObjectMeta: metav1.ObjectMeta{Name: GeneratedSecretName, Namespace: namespace},
			Type:       corev1.SecretTypeOpaque,
		}
		if err := fillGeneratedSecret(&secret, preview, names); err != nil {
			return err
		}
		if err := r.Create(ctx, &secret); err != nil {
			return fmt.Errorf("create secret %s/%s: %w", namespace, GeneratedSecretName, err)
		}
		logf.FromContext(ctx).Info("created the generated secrets",
			"previewNamespace", namespace, "names", names)
		return nil
	case err != nil:
		return fmt.Errorf("get secret %s/%s: %w", namespace, GeneratedSecretName, err)
	}

	if !ownedBy(&secret, preview) {
		return fmt.Errorf("secret %s/%s exists and was not created by Vesper for this preview",
			namespace, GeneratedSecretName)
	}
	if len(names) == 0 {
		if err := r.Delete(ctx, &secret, client.Preconditions{UID: &secret.UID}); err != nil && !apierrors.IsNotFound(err) {
			return fmt.Errorf("delete secret %s/%s: %w", namespace, GeneratedSecretName, err)
		}
		logf.FromContext(ctx).Info("deleted the generated secrets", "previewNamespace", namespace)
		return nil
	}
	before := secret.DeepCopy()
	if err := fillGeneratedSecret(&secret, preview, names); err != nil {
		return err
	}
	if maps.Equal(before.Labels, secret.Labels) && sameKeys(before.Data, secret.Data) {
		return nil
	}
	// Update sends the resourceVersion read above: if the Secret changed
	// since, the API server refuses it and the next reconciliation reads it
	// again, so no value is ever overwritten.
	if err := r.Update(ctx, &secret); err != nil {
		return fmt.Errorf("update secret %s/%s: %w", namespace, GeneratedSecretName, err)
	}
	logf.FromContext(ctx).Info("updated the generated secrets",
		"previewNamespace", namespace, "names", names)
	return nil
}

// fillGeneratedSecret sets the labels of the preview on secret, and its data
// to one value per name: the value it already holds, or a new one.
func fillGeneratedSecret(secret *corev1.Secret, preview *vesperv1alpha1.PreviewEnvironment, names []string) error {
	setPreviewLabels(secret, preview)
	data := make(map[string][]byte, len(names))
	for _, name := range names {
		if value, ok := secret.Data[name]; ok && len(value) > 0 {
			data[name] = value
			continue
		}
		value, err := generateValue()
		if err != nil {
			return err
		}
		data[name] = value
	}
	secret.Data = data
	secret.StringData = nil
	return nil
}

// sameKeys reports whether a and b hold the same keys. fillGeneratedSecret
// keeps every value it does not add, so equal keys mean equal data.
func sameKeys(a, b map[string][]byte) bool {
	return slices.Equal(slices.Sorted(maps.Keys(a)), slices.Sorted(maps.Keys(b)))
}

// envVar returns the container variable of e: its value, or a reference to
// the key of the Secret generated-secrets that holds it.
func envVar(e vesperv1alpha1.EnvVar) corev1.EnvVar {
	if e.ValueFrom == nil {
		return corev1.EnvVar{Name: e.Name, Value: e.Value}
	}
	return corev1.EnvVar{Name: e.Name, ValueFrom: &corev1.EnvVarSource{SecretKeyRef: &corev1.SecretKeySelector{
		LocalObjectReference: corev1.LocalObjectReference{Name: GeneratedSecretName},
		Key:                  e.ValueFrom.GeneratedSecret,
	}}}
}
