// Copyright 2026 The Vesper Authors
// SPDX-License-Identifier: Apache-2.0

package github

import (
	"fmt"
	"strconv"
	"strings"
	"time"

	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"

	vesperv1alpha1 "github.com/eventide-oss/vesper/api/v1alpha1"
)

// The labels that choose which pull requests get a preview (ADR-0007).
const (
	// LabelPreview starts the preview of a pull request with trigger Label.
	LabelPreview = "preview"
	// LabelNoPreview stops the preview of a pull request with trigger All.
	LabelNoPreview = "no-preview"
)

// The labels and annotations of the previews the integration creates.
const (
	// LabelSource is the name of the PreviewSource of a preview.
	LabelSource = "vesper.eventide.dev/source"
	// LabelPullRequest is the number of the pull request of a preview.
	LabelPullRequest = "vesper.eventide.dev/pull-request"
	// AnnotationRepository is the repository of the pull request.
	AnnotationRepository = "vesper.eventide.dev/repository"
	// AnnotationHeadSHA is the commit the preview runs.
	AnnotationHeadSHA = "vesper.eventide.dev/head-sha"
)

// Action is what to do with the preview of a pull request.
type Action string

const (
	// ActionNone: the pull request has no preview, and must not have one;
	// delete it if it exists.
	ActionNone Action = "None"
	// ActionKeep: leave the preview as it is, if any; for example while
	// the image of a new commit is being built.
	ActionKeep Action = "Keep"
	// ActionApply: create the preview, or update it to Preview.
	ActionApply Action = "Apply"
	// ActionReplace: delete the preview, and create Preview once it is
	// gone. Its ttl would pass the bound of ADR-0004 otherwise.
	ActionReplace Action = "Replace"
)

// Decision is the preview a pull request must have.
type Decision struct {
	Action Action
	// Preview is the preview to create or update to, for ActionApply and
	// ActionReplace.
	Preview *vesperv1alpha1.PreviewEnvironment
	// Reason says why, for the logs.
	Reason string
	// Notice is a line the pull request shows under its preview, if any.
	Notice string
}

// ForkApproval is whether a fork pull request may run its head commit
// (#131).
type ForkApproval string

const (
	// ForkApproved: someone with write access added the label preview after
	// the head commit was pushed.
	ForkApproved ForkApproval = "Approved"
	// ForkNewCommit: the head commit was pushed after the label, so nobody
	// approved it; the preview stays on the commit it runs.
	ForkNewCommit ForkApproval = "NewCommit"
	// ForkDenied: the label was added by someone without write access, or
	// the source has no build workflow to tell when a commit was pushed.
	ForkDenied ForkApproval = "Denied"
)

// Approval is the ForkApproval of a fork pull request, with why; the zero
// Approval approves nothing.
type Approval struct {
	Result ForkApproval
	Reason string
}

// NoticeNewForkCommit tells how to approve a new commit of a fork.
const NoticeNewForkCommit = "A new commit from a fork waits for approval: remove the label `" +
	LabelPreview + "` and add it again to run it."

// PreviewName returns the name of the preview of pull request number of the
// source: <source>-pr-<number>. The name of a source has at most 40
// characters, so the name fits in a label value (63).
func PreviewName(source string, number int) string {
	return source + "-pr-" + strconv.Itoa(number)
}

// RenderImage returns the image of a template of a source for a pull
// request and its head commit.
func RenderImage(template string, number int, sha string) string {
	return strings.NewReplacer("{{number}}", strconv.Itoa(number), "{{sha}}", sha).Replace(template)
}

// Decide returns what the preview of pr must be, from its source, the
// approval of its head commit if it comes from a fork, whether the image of
// that commit is built, and its current preview if any (nil otherwise; not
// one being deleted). It reads nothing and changes nothing: the reconciler
// acts on the decision.
func Decide(source *vesperv1alpha1.PreviewSource, pr PullRequest, approval Approval, imageReady bool,
	current *vesperv1alpha1.PreviewEnvironment, now time.Time) Decision {
	if reason := noPreviewReason(source.Spec, pr); reason != "" {
		return Decision{Action: ActionNone, Reason: reason}
	}
	if pr.Fork {
		switch approval.Result {
		case ForkApproved:
		case ForkNewCommit:
			return Decision{Action: ActionKeep, Reason: approval.Reason, Notice: NoticeNewForkCommit}
		default:
			reason := approval.Reason
			if reason == "" {
				reason = "the commit from a fork is not approved"
			}
			return Decision{Action: ActionNone, Reason: reason}
		}
	}

	if runsCommit(source, current, pr) {
		// Up to date: the ttl runs from the commit it runs. A change of the
		// source, such as a fixed image, applies at once.
		return Decision{Action: ActionApply, Preview: desired(source, pr, current.Spec.TTL), Reason: "up to date"}
	}
	if !imageReady {
		return Decision{Action: ActionKeep, Reason: fmt.Sprintf("waiting for %s to build commit %.7s",
			source.Spec.BuildWorkflow, pr.HeadSHA)}
	}

	ttl := sourceTTL(source)
	if current == nil {
		return Decision{Action: ActionApply, Preview: desired(source, pr, ttl), Reason: "new preview"}
	}
	// A new commit: the preview expires one ttl after it. Its ttl counts
	// from its creation (ADR-0004), so it grows by the age of the preview.
	age := now.Sub(current.CreationTimestamp.Time).Round(time.Second)
	if age < 0 {
		age = 0
	}
	// Compared this way, a huge age cannot overflow the sum.
	if age > vesperv1alpha1.MaxTTL-ttl.Duration {
		return Decision{Action: ActionReplace, Preview: desired(source, pr, ttl),
			Reason: fmt.Sprintf("new commit %.7s; the preview is %s old, past the bound of %s: replaced",
				pr.HeadSHA, age, vesperv1alpha1.MaxTTL)}
	}
	extended := &metav1.Duration{Duration: age + ttl.Duration}
	return Decision{Action: ActionApply, Preview: desired(source, pr, extended),
		Reason: fmt.Sprintf("new commit %.7s", pr.HeadSHA)}
}

// noPreviewReason says why pr gets no preview, or "" if it gets one.
func noPreviewReason(spec vesperv1alpha1.PreviewSourceSpec, pr PullRequest) string {
	switch {
	case !pr.Open:
		return "the pull request is closed"
	case pr.Draft:
		return "the pull request is a draft"
	case pr.Fork && spec.ForkPullRequests != vesperv1alpha1.ForkRequireLabel:
		return "the pull request comes from a fork"
	case pr.Fork && !pr.HasLabel(LabelPreview):
		// Even with trigger All: the label is the approval of a maintainer.
		return "the pull request comes from a fork and has no label " + LabelPreview
	case spec.Trigger == vesperv1alpha1.TriggerLabel && !pr.HasLabel(LabelPreview):
		return "the pull request has no label " + LabelPreview
	case spec.Trigger != vesperv1alpha1.TriggerLabel && pr.HasLabel(LabelNoPreview):
		return "the pull request has the label " + LabelNoPreview
	}
	return ""
}

// sourceTTL returns the ttl of the previews of source.
func sourceTTL(source *vesperv1alpha1.PreviewSource) *metav1.Duration {
	if source.Spec.Defaults.TTL != nil {
		return source.Spec.Defaults.TTL.DeepCopy()
	}
	return &metav1.Duration{Duration: vesperv1alpha1.DefaultTTL}
}

// FollowsCommits reports whether an image template changes with each commit
// of a pull request: it contains {{sha}}. The others are fixed images.
func FollowsCommits(template string) bool {
	return strings.Contains(template, "{{sha}}")
}

// runsCommit reports whether current, if any, runs the head commit of pr:
// every image of the source that follows the commits is the image of that
// commit. Fixed images do not tell which commit runs.
func runsCommit(source *vesperv1alpha1.PreviewSource, current *vesperv1alpha1.PreviewEnvironment, pr PullRequest) bool {
	if current == nil {
		return false
	}
	templates := source.Spec.Defaults.Components
	if len(templates) == 0 {
		return len(current.Spec.Components) == 0 &&
			current.Spec.Image == RenderImage(source.Spec.Image, pr.Number, pr.HeadSHA)
	}
	running := map[string]string{}
	for _, c := range current.Spec.Components {
		running[c.Name] = c.Image
	}
	for _, t := range templates {
		if FollowsCommits(t.Image) && running[t.Name] != RenderImage(t.Image, pr.Number, pr.HeadSHA) {
			return false
		}
	}
	return true
}

// renderComponents returns the components of the preview of pull request
// number at commit sha, from the templates of its source.
func renderComponents(templates []vesperv1alpha1.ComponentTemplate, number int,
	sha string) []vesperv1alpha1.Component {
	if len(templates) == 0 {
		return nil
	}
	components := make([]vesperv1alpha1.Component, 0, len(templates))
	for _, t := range templates {
		t := t.DeepCopy()
		components = append(components, vesperv1alpha1.Component{
			Name:      t.Name,
			Image:     RenderImage(t.Image, number, sha),
			Port:      t.Port,
			Replicas:  t.Replicas,
			Env:       t.Env,
			Expose:    t.Expose,
			RunAsUser: t.RunAsUser,
			Volumes:   t.Volumes,
		})
	}
	return components
}

// desired returns the preview of pr at its head commit, as its source
// defines it: one image, or a component per template.
func desired(source *vesperv1alpha1.PreviewSource, pr PullRequest,
	ttl *metav1.Duration) *vesperv1alpha1.PreviewEnvironment {
	d := source.Spec.Defaults
	image := ""
	if source.Spec.Image != "" {
		image = RenderImage(source.Spec.Image, pr.Number, pr.HeadSHA)
	}
	return &vesperv1alpha1.PreviewEnvironment{
		ObjectMeta: metav1.ObjectMeta{
			Name:      PreviewName(source.Name, pr.Number),
			Namespace: source.Spec.Namespace,
			Labels: map[string]string{
				LabelSource:      source.Name,
				LabelPullRequest: strconv.Itoa(pr.Number),
			},
			Annotations: map[string]string{
				AnnotationRepository: source.Spec.Repository,
				AnnotationHeadSHA:    pr.HeadSHA,
			},
		},
		Spec: vesperv1alpha1.PreviewEnvironmentSpec{
			Image:      image,
			Components: renderComponents(d.Components, pr.Number, pr.HeadSHA),
			Port:       d.Port,
			Replicas:   d.Replicas,
			TTL:        ttl.DeepCopy(),
			Env:        append([]vesperv1alpha1.EnvVar(nil), d.Env...),
			// Only the names: the operator generates each value once per
			// preview and keeps it across the commits of the pull request.
			GeneratedSecrets: append([]string(nil), d.GeneratedSecrets...),
			// Only the name: the operator copies the Secret, if it opted in.
			ImagePullSecret: d.ImagePullSecret,
		},
	}
}

// SourceFor returns the PreviewSource of repository among sources: an error
// if there is none, or more than one, since the integration cannot tell
// which applies (ADR-0007).
func SourceFor(sources []vesperv1alpha1.PreviewSource, repository string) (*vesperv1alpha1.PreviewSource, error) {
	var found []*vesperv1alpha1.PreviewSource
	for i := range sources {
		if strings.EqualFold(sources[i].Spec.Repository, repository) {
			found = append(found, &sources[i])
		}
	}
	switch len(found) {
	case 0:
		return nil, fmt.Errorf("no PreviewSource allows the repository %s", repository)
	case 1:
		return found[0], nil
	default:
		names := make([]string, 0, len(found))
		for _, s := range found {
			names = append(names, s.Name)
		}
		return nil, fmt.Errorf("%d PreviewSources allow the repository %s (%s): none applies until one is deleted",
			len(found), repository, strings.Join(names, ", "))
	}
}
