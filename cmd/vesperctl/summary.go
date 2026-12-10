// Copyright 2026 The Vesper Authors
// SPDX-License-Identifier: Apache-2.0

package main

import (
	"cmp"
	"math"
	"slices"
	"time"

	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
)

// previewSummary is the view of a PreviewEnvironment that vesperctl prints.
// The table of `list` and the details of `get` are built from it, and
// `-o json` and `-o yaml` print it as is.
//
// Its JSON fields are a stable, documented contract for scripts, independent
// of the CRD version:
//
//   - name, namespace: always present.
//   - runNamespace: the namespace the operator created for the preview, where
//     its application runs; omitted until the operator sets it.
//   - createdAt: creation time, RFC 3339 in UTC.
//   - phase, url: from the status; omitted until the controller sets them.
//   - expiresAt: when the preview is deleted, RFC 3339 in UTC; omitted until
//     the controller sets it, or when it is not a valid RFC 3339 time.
//   - spec: image, port, replicas and ttl, each omitted when unset, and
//     envCount, the number of environment variables. Their names and values
//     are never printed, as they may hold secrets.
//   - conditions: the status conditions in the order the controller set them;
//     omitted when there are none.
//   - components: for a preview of several components, one entry per
//     component in spec order: name, image, port, replicas, expose and
//     envCount from the spec, and ready, reason and message from the status
//     (ready omitted until the operator reports it). Omitted for a preview of
//     one image, whose spec is in spec.
//
// Fields may be added in later versions; existing fields keep their meaning.
type previewSummary struct {
	Name      string `json:"name"`
	Namespace string `json:"namespace"`
	// RunNamespace is status.namespace.
	RunNamespace string             `json:"runNamespace,omitempty"`
	CreatedAt    *time.Time         `json:"createdAt,omitempty"`
	Phase        string             `json:"phase,omitempty"`
	URL          string             `json:"url,omitempty"`
	ExpiresAt    *time.Time         `json:"expiresAt,omitempty"`
	Spec         previewSpecSummary `json:"spec"`
	Conditions   []conditionSummary `json:"conditions,omitempty"`
	Components   []componentSummary `json:"components,omitempty"`

	// readyComponents and totalComponents count the components of the
	// preview, one for a preview of one image; the READY column of list.
	readyComponents, totalComponents int
}

// componentSummary is one component of a preview of several components.
type componentSummary struct {
	Name     string `json:"name"`
	Image    string `json:"image,omitempty"`
	Port     *int64 `json:"port,omitempty"`
	Replicas *int64 `json:"replicas,omitempty"`
	Expose   bool   `json:"expose,omitempty"`
	EnvCount int    `json:"envCount"`
	// Ready is nil until the operator reports the state of the component.
	Ready   *bool  `json:"ready,omitempty"`
	Reason  string `json:"reason,omitempty"`
	Message string `json:"message,omitempty"`
}

type previewSpecSummary struct {
	Image    string `json:"image,omitempty"`
	Port     *int64 `json:"port,omitempty"`
	Replicas *int64 `json:"replicas,omitempty"`
	TTL      string `json:"ttl,omitempty"`
	EnvCount int    `json:"envCount"`
	// ImagePullSecret is a name only: vesperctl never reads the Secret.
	ImagePullSecret string `json:"imagePullSecret,omitempty"`
}

// conditionSummary mirrors a metav1.Condition, without observedGeneration.
type conditionSummary struct {
	Type               string     `json:"type"`
	Status             string     `json:"status"`
	Reason             string     `json:"reason,omitempty"`
	Message            string     `json:"message,omitempty"`
	LastTransitionTime *time.Time `json:"lastTransitionTime,omitempty"`
}

// previewList is what `list -o json|yaml` prints. Items is never nil, so an
// empty list prints [] rather than null.
type previewList struct {
	Items []previewSummary `json:"items"`
}

// newPreviewList summarizes items, sorted by namespace then name.
func newPreviewList(items []unstructured.Unstructured) previewList {
	list := previewList{Items: make([]previewSummary, 0, len(items))}
	for _, item := range items {
		list.Items = append(list.Items, newPreviewSummary(item))
	}
	slices.SortFunc(list.Items, func(a, b previewSummary) int {
		return cmp.Or(cmp.Compare(a.Namespace, b.Namespace), cmp.Compare(a.Name, b.Name))
	})
	return list
}

// newPreviewSummary reads item. It is the only place that knows where each
// field lives in the object, and it never fails: a missing or malformed field
// is left empty.
func newPreviewSummary(item unstructured.Unstructured) previewSummary {
	s := previewSummary{
		Name:         item.GetName(),
		Namespace:    item.GetNamespace(),
		RunNamespace: stringField(item.Object, "status", "namespace"),
		Phase:        stringField(item.Object, "status", "phase"),
		URL:          stringField(item.Object, "status", "url"),
		ExpiresAt:    timeField(item.Object, "status", "expiresAt"),
		Spec: previewSpecSummary{
			Image:    stringField(item.Object, "spec", "image"),
			Port:     intField(item.Object, "spec", "port"),
			Replicas: intField(item.Object, "spec", "replicas"),
			TTL:      stringField(item.Object, "spec", "ttl"),

			ImagePullSecret: stringField(item.Object, "spec", "imagePullSecret"),
		},
	}
	if created := item.GetCreationTimestamp(); !created.IsZero() {
		t := created.UTC()
		s.CreatedAt = &t
	}
	if env, _, _ := unstructured.NestedSlice(item.Object, "spec", "env"); env != nil {
		s.Spec.EnvCount = len(env)
	}

	conditions, _, _ := unstructured.NestedSlice(item.Object, "status", "conditions")
	for _, c := range conditions {
		m, ok := c.(map[string]any)
		if !ok {
			continue
		}
		s.Conditions = append(s.Conditions, conditionSummary{
			Type:               stringField(m, "type"),
			Status:             stringField(m, "status"),
			Reason:             stringField(m, "reason"),
			Message:            stringField(m, "message"),
			LastTransitionTime: timeField(m, "lastTransitionTime"),
		})
	}
	s.Components = componentSummaries(item.Object)
	s.readyComponents, s.totalComponents = countReady(item.Object, s.Components, s.Phase)
	return s
}

// componentSummaries joins the components of the spec with their state in
// the status, by name. It returns nil for a preview of one image.
func componentSummaries(obj map[string]any) []componentSummary {
	components, _, _ := unstructured.NestedSlice(obj, "spec", "components")
	if len(components) == 0 {
		return nil
	}
	states := componentStates(obj)
	summaries := make([]componentSummary, 0, len(components))
	for _, c := range components {
		m, ok := c.(map[string]any)
		if !ok {
			continue
		}
		cs := componentSummary{
			Name:     stringField(m, "name"),
			Image:    stringField(m, "image"),
			Port:     intField(m, "port"),
			Replicas: intField(m, "replicas"),
		}
		cs.Expose, _, _ = unstructured.NestedBool(m, "expose")
		if env, _, _ := unstructured.NestedSlice(m, "env"); env != nil {
			cs.EnvCount = len(env)
		}
		if state, ok := states[cs.Name]; ok {
			cs.Ready, cs.Reason, cs.Message = &state.ready, state.reason, state.message
		}
		summaries = append(summaries, cs)
	}
	return summaries
}

type componentState struct {
	ready           bool
	reason, message string
}

// componentStates reads status.components, by name.
func componentStates(obj map[string]any) map[string]componentState {
	list, _, _ := unstructured.NestedSlice(obj, "status", "components")
	states := make(map[string]componentState, len(list))
	for _, c := range list {
		m, ok := c.(map[string]any)
		if !ok {
			continue
		}
		ready, _, _ := unstructured.NestedBool(m, "ready")
		states[stringField(m, "name")] = componentState{ready, stringField(m, "reason"), stringField(m, "message")}
	}
	return states
}

// countReady counts the ready components and all of them. A preview of one
// image counts as one component, ready from its status, or from its phase
// when an older operator does not report its components.
func countReady(obj map[string]any, components []componentSummary, phase string) (ready, total int) {
	if len(components) == 0 {
		for _, state := range componentStates(obj) {
			if state.ready {
				return 1, 1
			}
			return 0, 1
		}
		if phase == "Ready" {
			return 1, 1
		}
		return 0, 1
	}
	for _, c := range components {
		if c.Ready != nil && *c.Ready {
			ready++
		}
	}
	return ready, len(components)
}

func stringField(obj map[string]any, fields ...string) string {
	v, _, _ := unstructured.NestedString(obj, fields...)
	return v
}

// timeField parses an RFC 3339 time, and returns nil when the field is
// missing or malformed.
func timeField(obj map[string]any, fields ...string) *time.Time {
	t, err := time.Parse(time.RFC3339, stringField(obj, fields...))
	if err != nil {
		return nil
	}
	t = t.UTC()
	return &t
}

// intField returns a whole number. Numbers decoded from JSON may be int64 or
// float64, so both are accepted; anything else returns nil.
func intField(obj map[string]any, fields ...string) *int64 {
	v, found, err := unstructured.NestedFieldNoCopy(obj, fields...)
	if err != nil || !found {
		return nil
	}
	switch n := v.(type) {
	case int64:
		return &n
	case float64:
		if n == math.Trunc(n) && math.Abs(n) <= math.MaxInt64 {
			i := int64(n)
			return &i
		}
	}
	return nil
}
