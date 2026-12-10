// Copyright 2026 The Vesper Authors
// SPDX-License-Identifier: Apache-2.0

package controller

import (
	"bytes"
	"context"
	"fmt"
	"maps"
	"time"

	corev1 "k8s.io/api/core/v1"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"sigs.k8s.io/controller-runtime/pkg/client"
	logf "sigs.k8s.io/controller-runtime/pkg/log"

	vesperv1alpha1 "github.com/eventide-oss/vesper/api/v1alpha1"
)

const (
	// ImagePullSecretName is the name of the copy of spec.imagePullSecret in
	// the preview namespace, which every pod of the preview names in
	// imagePullSecrets (design page "Private images").
	ImagePullSecretName = "image-pull"
	// LabelImagePull is the label a Secret must carry, set to "true", to be
	// copied into previews: naming a Secret in a preview is not enough.
	LabelImagePull = "vesper.eventide.dev/image-pull"
	// pullSecretResync is the longest time between two reads of the source
	// of a pull Secret: the operator does not watch Secrets, so a rotated
	// credential reaches the previews within this delay.
	pullSecretResync = 10 * time.Minute
)

// pullSecretProblem returns why src, the Secret named by spec.imagePullSecret,
// cannot be copied, or "" if it can. The message names the Secret, never its
// content.
func pullSecretProblem(src *corev1.Secret) string {
	ref := src.Namespace + "/" + src.Name
	switch {
	case src.Type != corev1.SecretTypeDockerConfigJson:
		return fmt.Sprintf("secret %s is of type %q, not %s", ref, src.Type, corev1.SecretTypeDockerConfigJson)
	case src.Labels[LabelImagePull] != "true":
		return fmt.Sprintf("secret %s does not have the label %s: \"true\", which allows Vesper to copy it into previews",
			ref, LabelImagePull)
	case len(src.Data[corev1.DockerConfigJsonKey]) == 0:
		return fmt.Sprintf("secret %s has no %s", ref, corev1.DockerConfigJsonKey)
	}
	return ""
}

// ensureImagePullSecret keeps the Secret image-pull of the preview namespace
// in step with spec.imagePullSecret: a copy of the named Secret of the
// namespace of the preview, if that Secret opted in. Without
// imagePullSecret, it deletes the copy. When the named Secret cannot be
// used, it deletes the copy too, and returns why, for the status: the
// preview fails before its pods are created or changed.
//
// Values are never logged, nor put in an error, an event or the status.
func (r *PreviewEnvironmentReconciler) ensureImagePullSecret(
	ctx context.Context, preview *vesperv1alpha1.PreviewEnvironment, namespace string,
) (string, error) {
	name := preview.Spec.ImagePullSecret
	if name == "" {
		return "", r.deleteImagePullSecret(ctx, preview, namespace)
	}
	// Secrets are in UncachedObjects: this Get reads the API server.
	var src corev1.Secret
	err := r.Get(ctx, client.ObjectKey{Namespace: preview.Namespace, Name: name}, &src)
	problem := ""
	switch {
	case apierrors.IsNotFound(err):
		problem = fmt.Sprintf("secret %s/%s not found", preview.Namespace, name)
	case err != nil:
		return "", fmt.Errorf("get secret %s/%s: %w", preview.Namespace, name, err)
	default:
		problem = pullSecretProblem(&src)
	}
	if problem != "" {
		return problem, r.deleteImagePullSecret(ctx, preview, namespace)
	}

	var copied corev1.Secret
	err = r.Get(ctx, client.ObjectKey{Namespace: namespace, Name: ImagePullSecretName}, &copied)
	switch {
	case apierrors.IsNotFound(err):
		copied = corev1.Secret{
			ObjectMeta: metav1.ObjectMeta{Name: ImagePullSecretName, Namespace: namespace},
			Type:       corev1.SecretTypeDockerConfigJson,
		}
		fillImagePullSecret(&copied, &src, preview)
		if err := r.Create(ctx, &copied); err != nil {
			return "", fmt.Errorf("create secret %s/%s: %w", namespace, ImagePullSecretName, err)
		}
		logf.FromContext(ctx).Info("copied the image pull secret",
			"previewNamespace", namespace, "source", preview.Namespace+"/"+name)
		return "", nil
	case err != nil:
		return "", fmt.Errorf("get secret %s/%s: %w", namespace, ImagePullSecretName, err)
	}
	if !ownedBy(&copied, preview) {
		return "", fmt.Errorf("secret %s/%s exists and was not created by Vesper for this preview",
			namespace, ImagePullSecretName)
	}
	before := copied.DeepCopy()
	fillImagePullSecret(&copied, &src, preview)
	if maps.Equal(before.Labels, copied.Labels) && before.Type == copied.Type &&
		bytes.Equal(before.Data[corev1.DockerConfigJsonKey], copied.Data[corev1.DockerConfigJsonKey]) &&
		len(before.Data) == len(copied.Data) {
		return "", nil
	}
	// The type of a Secret is immutable: a copy of another type is replaced.
	if before.Type != copied.Type {
		if err := r.Delete(ctx, before, client.Preconditions{UID: &before.UID}); err != nil && !apierrors.IsNotFound(err) {
			return "", fmt.Errorf("delete secret %s/%s: %w", namespace, ImagePullSecretName, err)
		}
		return "", fmt.Errorf("secret %s/%s had another type: replaced at the next reconciliation",
			namespace, ImagePullSecretName)
	}
	// Update sends the resourceVersion read above: if the copy changed since,
	// the API server refuses it and the next reconciliation reads it again.
	if err := r.Update(ctx, &copied); err != nil {
		return "", fmt.Errorf("update secret %s/%s: %w", namespace, ImagePullSecretName, err)
	}
	logf.FromContext(ctx).Info("updated the image pull secret",
		"previewNamespace", namespace, "source", preview.Namespace+"/"+name)
	return "", nil
}

// fillImagePullSecret sets on dst the labels of the preview, and the
// credentials of src, only: no other key, label or annotation of src.
func fillImagePullSecret(dst, src *corev1.Secret, preview *vesperv1alpha1.PreviewEnvironment) {
	setPreviewLabels(dst, preview)
	dst.Type = corev1.SecretTypeDockerConfigJson
	dst.Data = map[string][]byte{
		corev1.DockerConfigJsonKey: bytes.Clone(src.Data[corev1.DockerConfigJsonKey]),
	}
	dst.StringData = nil
}

// deleteImagePullSecret deletes the copy of the pull Secret of the preview,
// if there is one and it belongs to the preview.
func (r *PreviewEnvironmentReconciler) deleteImagePullSecret(
	ctx context.Context, preview *vesperv1alpha1.PreviewEnvironment, namespace string,
) error {
	var copied corev1.Secret
	err := r.Get(ctx, client.ObjectKey{Namespace: namespace, Name: ImagePullSecretName}, &copied)
	if apierrors.IsNotFound(err) {
		return nil
	} else if err != nil {
		return fmt.Errorf("get secret %s/%s: %w", namespace, ImagePullSecretName, err)
	}
	if !ownedBy(&copied, preview) {
		return nil
	}
	if err := r.Delete(ctx, &copied, client.Preconditions{UID: &copied.UID}); err != nil && !apierrors.IsNotFound(err) {
		return fmt.Errorf("delete secret %s/%s: %w", namespace, ImagePullSecretName, err)
	}
	logf.FromContext(ctx).Info("deleted the image pull secret", "previewNamespace", namespace)
	return nil
}

// imagePullSecrets returns the imagePullSecrets of the pods of the preview.
func imagePullSecrets(preview *vesperv1alpha1.PreviewEnvironment) []corev1.LocalObjectReference {
	if preview.Spec.ImagePullSecret == "" {
		return nil
	}
	return []corev1.LocalObjectReference{{Name: ImagePullSecretName}}
}
