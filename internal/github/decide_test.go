// Copyright 2026 The Vesper Authors
// SPDX-License-Identifier: Apache-2.0

package github

import (
	"strings"
	"testing"
	"time"

	"k8s.io/apimachinery/pkg/api/equality"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"

	vesperv1alpha1 "github.com/eventide-oss/vesper/api/v1alpha1"
)

var decideNow = time.Date(2026, time.November, 13, 12, 0, 0, 0, time.UTC)

func testSource(trigger vesperv1alpha1.Trigger) *vesperv1alpha1.PreviewSource {
	return &vesperv1alpha1.PreviewSource{
		ObjectMeta: metav1.ObjectMeta{Name: "acme-app"},
		Spec: vesperv1alpha1.PreviewSourceSpec{
			Repository:    "acme/app",
			Image:         "ghcr.io/acme/app:pr-{{number}}-{{sha}}",
			BuildWorkflow: "preview.yml",
			Namespace:     "previews-acme",
			Trigger:       trigger,
			Defaults: vesperv1alpha1.PreviewDefaults{
				Port: 3000, Replicas: 2, TTL: &metav1.Duration{Duration: 24 * time.Hour},
				Env: []vesperv1alpha1.EnvVar{{Name: "APP_ENV", Value: "preview"}},
			},
		},
	}
}

// existing returns the preview of pull request 42 at commit sha, created age
// ago, with a ttl.
func existing(sha string, age, ttl time.Duration) *vesperv1alpha1.PreviewEnvironment {
	p := desired(testSource(vesperv1alpha1.TriggerAll), PullRequest{Number: 42, HeadSHA: sha},
		&metav1.Duration{Duration: ttl})
	p.CreationTimestamp = metav1.NewTime(decideNow.Add(-age))
	return p
}

func TestDecide(t *testing.T) {
	open := PullRequest{Number: 42, Open: true, HeadSHA: sha1}
	with := func(pr PullRequest, f func(*PullRequest)) PullRequest { f(&pr); return pr }

	tests := []struct {
		name       string
		trigger    vesperv1alpha1.Trigger
		pr         PullRequest
		imageReady bool
		current    *vesperv1alpha1.PreviewEnvironment
		wantAction Action
		wantTTL    time.Duration // for Apply and Replace
		wantReason string        // part of the reason
	}{
		{"new pull request, image built", vesperv1alpha1.TriggerAll, open, true, nil, ActionApply, 24 * time.Hour, "new preview"},
		{"new pull request, image not built yet", vesperv1alpha1.TriggerAll, open, false, nil, ActionKeep, 0, "waiting for preview.yml"},
		{"closed", vesperv1alpha1.TriggerAll, with(open, func(p *PullRequest) { p.Open = false }), true,
			existing(sha1, time.Hour, 24*time.Hour), ActionNone, 0, "closed"},
		{"draft", vesperv1alpha1.TriggerAll, with(open, func(p *PullRequest) { p.Draft = true }), true, nil, ActionNone, 0, "draft"},
		{"fork", vesperv1alpha1.TriggerAll, with(open, func(p *PullRequest) { p.Fork = true }), true, nil, ActionNone, 0, "fork"},
		{"fork with the label preview", vesperv1alpha1.TriggerLabel,
			with(open, func(p *PullRequest) { p.Fork, p.Labels = true, []string{LabelPreview} }), true, nil, ActionNone, 0, "fork"},
		{"trigger All, label no-preview", vesperv1alpha1.TriggerAll,
			with(open, func(p *PullRequest) { p.Labels = []string{LabelNoPreview} }), true,
			existing(sha1, time.Hour, 24*time.Hour), ActionNone, 0, "no-preview"},
		{"trigger All, label preview ignored", vesperv1alpha1.TriggerAll,
			with(open, func(p *PullRequest) { p.Labels = []string{LabelPreview} }), true, nil, ActionApply, 24 * time.Hour, "new preview"},
		{"trigger Label, no label", vesperv1alpha1.TriggerLabel, open, true, nil, ActionNone, 0, "no label preview"},
		{"trigger Label, label preview", vesperv1alpha1.TriggerLabel,
			with(open, func(p *PullRequest) { p.Labels = []string{"bug", LabelPreview} }), true, nil, ActionApply, 24 * time.Hour, "new preview"},
		{"trigger Label, label no-preview means nothing", vesperv1alpha1.TriggerLabel,
			with(open, func(p *PullRequest) { p.Labels = []string{LabelNoPreview} }), true, nil, ActionNone, 0, "no label preview"},
		{"up to date: the ttl stays", vesperv1alpha1.TriggerAll, open, true,
			existing(sha1, 3*time.Hour, 30*time.Hour), ActionApply, 30 * time.Hour, "up to date"},
		{"up to date even if the image check fails", vesperv1alpha1.TriggerAll, open, false,
			existing(sha1, 3*time.Hour, 30*time.Hour), ActionApply, 30 * time.Hour, "up to date"},
		{"new commit, not built yet: the preview keeps the old one", vesperv1alpha1.TriggerAll,
			with(open, func(p *PullRequest) { p.HeadSHA = sha2 }), false, existing(sha1, 3*time.Hour, 24*time.Hour), ActionKeep, 0, "waiting"},
		{"new commit, built: the ttl restarts from now", vesperv1alpha1.TriggerAll,
			with(open, func(p *PullRequest) { p.HeadSHA = sha2 }), true, existing(sha1, 3*time.Hour, 24*time.Hour),
			ActionApply, 27 * time.Hour, "new commit 2222222"},
		{"new commit on a preview of 6 days and 1 hour: past 7 days, replaced", vesperv1alpha1.TriggerAll,
			with(open, func(p *PullRequest) { p.HeadSHA = sha2 }), true, existing(sha1, 6*24*time.Hour+time.Hour, 6*24*time.Hour+2*time.Hour),
			ActionReplace, 24 * time.Hour, "replaced"},
		{"new commit on a preview with no creation time: replaced, never a ttl that overflows", vesperv1alpha1.TriggerAll,
			with(open, func(p *PullRequest) { p.HeadSHA = sha2 }), true, existing(sha1, decideNow.Sub(time.Time{}), 24*time.Hour),
			ActionReplace, 24 * time.Hour, "replaced"},
		{"new commit on a preview of 6 days, exactly at the bound", vesperv1alpha1.TriggerAll,
			with(open, func(p *PullRequest) { p.HeadSHA = sha2 }), true, existing(sha1, 6*24*time.Hour, 24*time.Hour),
			ActionApply, 7 * 24 * time.Hour, "new commit"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := Decide(testSource(tt.trigger), tt.pr, Approval{}, tt.imageReady, tt.current, decideNow)
			if got.Action != tt.wantAction {
				t.Fatalf("action = %s (%s), want %s", got.Action, got.Reason, tt.wantAction)
			}
			if !strings.Contains(got.Reason, tt.wantReason) {
				t.Errorf("reason = %q, want it to contain %q", got.Reason, tt.wantReason)
			}
			if tt.wantAction != ActionApply && tt.wantAction != ActionReplace {
				if got.Preview != nil {
					t.Errorf("preview = %+v, want none", got.Preview)
				}
				return
			}
			if got.Preview.Spec.TTL == nil || got.Preview.Spec.TTL.Duration != tt.wantTTL {
				t.Errorf("ttl = %v, want %s", got.Preview.Spec.TTL, tt.wantTTL)
			}
		})
	}
}

// TestDecideFork checks the gate of the pull requests from forks (#131).
func TestDecideFork(t *testing.T) {
	fork := PullRequest{Number: 42, Open: true, HeadSHA: sha2, Fork: true, Labels: []string{LabelPreview}}
	approved := Approval{Result: ForkApproved}
	tests := []struct {
		name       string
		policy     vesperv1alpha1.ForkPolicy
		trigger    vesperv1alpha1.Trigger
		pr         PullRequest
		approval   Approval
		current    *vesperv1alpha1.PreviewEnvironment
		wantAction Action
		wantReason string
	}{
		{"Deny, even approved", vesperv1alpha1.ForkDeny, vesperv1alpha1.TriggerLabel, fork, approved, nil, ActionNone, "from a fork"},
		{"no policy means Deny", "", vesperv1alpha1.TriggerAll, fork, approved, nil, ActionNone, "from a fork"},
		{"RequireLabel, approved", vesperv1alpha1.ForkRequireLabel, vesperv1alpha1.TriggerLabel, fork, approved, nil,
			ActionApply, "new preview"},
		{"RequireLabel with trigger All still needs the label", vesperv1alpha1.ForkRequireLabel, vesperv1alpha1.TriggerAll,
			PullRequest{Number: 42, Open: true, HeadSHA: sha2, Fork: true}, approved, existing(sha1, time.Hour, 24*time.Hour),
			ActionNone, "no label preview"},
		{"RequireLabel, label from someone without write access", vesperv1alpha1.ForkRequireLabel, vesperv1alpha1.TriggerAll, fork,
			Approval{Result: ForkDenied, Reason: "the label preview was added by mallory"}, existing(sha1, time.Hour, 24*time.Hour),
			ActionNone, "mallory"},
		{"RequireLabel, not checked: no preview", vesperv1alpha1.ForkRequireLabel, vesperv1alpha1.TriggerAll, fork, Approval{}, nil,
			ActionNone, "not approved"},
		{"RequireLabel, a commit after the label: the preview stays", vesperv1alpha1.ForkRequireLabel, vesperv1alpha1.TriggerAll, fork,
			Approval{Result: ForkNewCommit, Reason: "waits for approval"}, existing(sha1, time.Hour, 24*time.Hour), ActionKeep, "waits"},
		{"RequireLabel, closed", vesperv1alpha1.ForkRequireLabel, vesperv1alpha1.TriggerAll,
			PullRequest{Number: 42, HeadSHA: sha2, Fork: true, Labels: []string{LabelPreview}}, approved, nil, ActionNone, "closed"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			source := testSource(tt.trigger)
			source.Spec.ForkPullRequests = tt.policy
			got := Decide(source, tt.pr, tt.approval, true, tt.current, decideNow)
			if got.Action != tt.wantAction || !strings.Contains(got.Reason, tt.wantReason) {
				t.Errorf("Decide = %s (%s), want %s (%s)", got.Action, got.Reason, tt.wantAction, tt.wantReason)
			}
			if wantNotice := tt.approval.Result == ForkNewCommit; (got.Notice != "") != wantNotice {
				t.Errorf("notice = %q, want one: %t", got.Notice, wantNotice)
			}
		})
	}
}

// TestDecidePreview checks the preview a source defines.
func TestDecidePreview(t *testing.T) {
	source := testSource(vesperv1alpha1.TriggerAll)
	got := Decide(source, PullRequest{Number: 42, Open: true, HeadSHA: sha1}, Approval{}, true, nil, decideNow).Preview

	if got.Name != "acme-app-pr-42" || got.Namespace != "previews-acme" {
		t.Errorf("preview %s/%s, want previews-acme/acme-app-pr-42", got.Namespace, got.Name)
	}
	if want := "ghcr.io/acme/app:pr-42-" + sha1; got.Spec.Image != want {
		t.Errorf("image = %s, want %s", got.Spec.Image, want)
	}
	if got.Spec.Port != 3000 || got.Spec.Replicas != 2 || len(got.Spec.Env) != 1 || got.Spec.Env[0].Name != "APP_ENV" {
		t.Errorf("spec = %+v, want the defaults of the source", got.Spec)
	}
	if got.Labels[LabelSource] != "acme-app" || got.Labels[LabelPullRequest] != "42" {
		t.Errorf("labels = %v", got.Labels)
	}
	if got.Annotations[AnnotationRepository] != "acme/app" || got.Annotations[AnnotationHeadSHA] != sha1 {
		t.Errorf("annotations = %v", got.Annotations)
	}

	// The preview owns copies: changing it leaves the source as it was.
	got.Spec.Env[0].Value = "changed"
	got.Spec.TTL.Duration = time.Minute
	if source.Spec.Defaults.Env[0].Value != "preview" || source.Spec.Defaults.TTL.Duration != 24*time.Hour {
		t.Error("the preview shares the env or the ttl of its source")
	}

	// Without a ttl in the source, the default of a preview.
	source.Spec.Defaults.TTL = nil
	if got := Decide(source, PullRequest{Number: 1, Open: true, HeadSHA: sha1}, Approval{}, true, nil, decideNow).Preview; got.Spec.TTL.Duration != vesperv1alpha1.DefaultTTL {
		t.Errorf("ttl = %s, want %s", got.Spec.TTL.Duration, vesperv1alpha1.DefaultTTL)
	}
}

// stackSource returns a source of three components: two built by the CI
// for each commit, and a fixed database.
func stackSource() *vesperv1alpha1.PreviewSource {
	source := testSource(vesperv1alpha1.TriggerAll)
	uid := int64(999)
	source.Spec.Image = ""
	source.Spec.Defaults = vesperv1alpha1.PreviewDefaults{
		Port: 8080, Replicas: 1, TTL: &metav1.Duration{Duration: 24 * time.Hour},
		Components: []vesperv1alpha1.ComponentTemplate{
			{Name: "web", Image: "ghcr.io/acme/web:pr-{{number}}-{{sha}}", Port: 3000, Replicas: 1, Expose: true,
				Env: []vesperv1alpha1.EnvVar{{Name: "API_URL", Value: "http://api:8080"}}},
			{Name: "api", Image: "ghcr.io/acme/api:pr-{{number}}-{{sha}}", Port: 8080, Replicas: 2},
			{Name: "postgres", Image: "postgres:17.2", Port: 5432, Replicas: 1, RunAsUser: &uid,
				Volumes: []vesperv1alpha1.Volume{{Path: "/var/lib/postgresql/data", SizeLimit: "1Gi"}}},
		},
	}
	return source
}

// TestDecideComponents renders the preview of a source of three
// components, and moves it to a new commit.
func TestDecideComponents(t *testing.T) {
	source := stackSource()
	pr := PullRequest{Number: 42, Open: true, HeadSHA: sha1}

	got := Decide(source, pr, Approval{}, true, nil, decideNow)
	if got.Action != ActionApply {
		t.Fatalf("action = %s (%s), want Apply", got.Action, got.Reason)
	}
	uid := int64(999)
	want := vesperv1alpha1.PreviewEnvironmentSpec{
		Port: 8080, Replicas: 1, TTL: &metav1.Duration{Duration: 24 * time.Hour},
		Components: []vesperv1alpha1.Component{
			{Name: "web", Image: "ghcr.io/acme/web:pr-42-" + sha1, Port: 3000, Replicas: 1, Expose: true,
				Env: []vesperv1alpha1.EnvVar{{Name: "API_URL", Value: "http://api:8080"}}},
			{Name: "api", Image: "ghcr.io/acme/api:pr-42-" + sha1, Port: 8080, Replicas: 2},
			{Name: "postgres", Image: "postgres:17.2", Port: 5432, Replicas: 1, RunAsUser: &uid,
				Volumes: []vesperv1alpha1.Volume{{Path: "/var/lib/postgresql/data", SizeLimit: "1Gi"}}},
		},
	}
	if !equality.Semantic.DeepEqual(got.Preview.Spec, want) {
		t.Fatalf("spec = %+v\nwant %+v", got.Preview.Spec, want)
	}
	// The preview does not share the slices of its source.
	*source.Spec.Defaults.Components[2].RunAsUser = 0
	if *got.Preview.Spec.Components[2].RunAsUser != 999 {
		t.Error("the preview shares runAsUser with its source")
	}
	source = stackSource()

	current := got.Preview
	current.CreationTimestamp = metav1.NewTime(decideNow.Add(-time.Hour))
	next := pr
	next.HeadSHA = sha2
	if got := Decide(source, next, Approval{}, false, current, decideNow); got.Action != ActionKeep {
		t.Fatalf("new commit not built: action = %s (%s), want Keep", got.Action, got.Reason)
	}
	moved := Decide(source, next, Approval{}, true, current, decideNow)
	if moved.Action != ActionApply || !strings.Contains(moved.Reason, "new commit") {
		t.Fatalf("new commit built: action = %s (%s), want Apply", moved.Action, moved.Reason)
	}
	for i, c := range moved.Preview.Spec.Components {
		old := current.Spec.Components[i]
		follows := FollowsCommits(source.Spec.Defaults.Components[i].Image)
		switch {
		case follows && c.Image != strings.Replace(old.Image, sha1, sha2, 1):
			t.Errorf("component %s: image %s, want the image of %.7s", c.Name, c.Image, sha2)
		case !follows && c.Image != old.Image:
			t.Errorf("fixed component %s: image %s, want %s unchanged", c.Name, c.Image, old.Image)
		}
	}

	// A new fixed image applies at once: it is not built by the CI.
	source.Spec.Defaults.Components[2].Image = "postgres:17.3"
	got = Decide(source, pr, Approval{}, false, current, decideNow)
	if got.Action != ActionApply || got.Reason != "up to date" || got.Preview.Spec.Components[2].Image != "postgres:17.3" {
		t.Errorf("new fixed image: action = %s (%s), want Apply up to date with postgres:17.3", got.Action, got.Reason)
	}

	// A single-image preview whose source moves to components waits for
	// the images of its commit.
	single := existing(sha1, time.Hour, 24*time.Hour)
	if got := Decide(source, pr, Approval{}, false, single, decideNow); got.Action != ActionKeep {
		t.Errorf("source moved to components: action = %s (%s), want Keep", got.Action, got.Reason)
	}
}

// TestDecideImagePullSecret copies the name of the pull Secret of a source
// into its previews, and leaves it empty when the source has none.
func TestDecideImagePullSecret(t *testing.T) {
	pr := PullRequest{Number: 42, Open: true, HeadSHA: sha1}
	for _, name := range []string{"", "registry-acme"} {
		source := stackSource()
		source.Spec.Defaults.ImagePullSecret = name
		got := Decide(source, pr, Approval{}, true, nil, decideNow)
		if got.Action != ActionApply {
			t.Fatalf("action = %s (%s), want Apply", got.Action, got.Reason)
		}
		if got.Preview.Spec.ImagePullSecret != name {
			t.Errorf("imagePullSecret = %q, want %q", got.Preview.Spec.ImagePullSecret, name)
		}
	}
}

// TestDecideGeneratedSecrets copies the generated secrets of a source, and
// the env that reads them, into its preview, and keeps them on a new commit.
func TestDecideGeneratedSecrets(t *testing.T) {
	source := stackSource()
	d := &source.Spec.Defaults
	d.GeneratedSecrets = []string{"postgres-password"}
	fromSecret := func(name string) []vesperv1alpha1.EnvVar {
		return []vesperv1alpha1.EnvVar{{Name: name,
			ValueFrom: &vesperv1alpha1.EnvVarSource{GeneratedSecret: "postgres-password"}}}
	}
	d.Components[1].Env = fromSecret("DB_PASSWORD")
	d.Components[2].Env = fromSecret("POSTGRES_PASSWORD")
	pr := PullRequest{Number: 42, Open: true, HeadSHA: sha1}

	got := Decide(source, pr, Approval{}, true, nil, decideNow)
	if got.Action != ActionApply {
		t.Fatalf("action = %s (%s), want Apply", got.Action, got.Reason)
	}
	spec := got.Preview.Spec
	if !equality.Semantic.DeepEqual(spec.GeneratedSecrets, []string{"postgres-password"}) {
		t.Errorf("generatedSecrets = %v, want [postgres-password]", spec.GeneratedSecrets)
	}
	if !equality.Semantic.DeepEqual(spec.Components[1].Env, fromSecret("DB_PASSWORD")) ||
		!equality.Semantic.DeepEqual(spec.Components[2].Env, fromSecret("POSTGRES_PASSWORD")) {
		t.Errorf("env = %+v and %+v, want valueFrom postgres-password",
			spec.Components[1].Env, spec.Components[2].Env)
	}
	// The preview does not share the slices of its source.
	d.GeneratedSecrets[0] = "changed"
	d.Components[1].Env[0].ValueFrom.GeneratedSecret = "changed"
	if spec.GeneratedSecrets[0] != "postgres-password" ||
		spec.Components[1].Env[0].ValueFrom.GeneratedSecret != "postgres-password" {
		t.Error("the preview shares generatedSecrets or env with its source")
	}

	// A new commit keeps the same secrets and references: the operator
	// generates the values once per preview.
	source = stackSource()
	source.Spec.Defaults.GeneratedSecrets = []string{"postgres-password"}
	source.Spec.Defaults.Components[1].Env = fromSecret("DB_PASSWORD")
	source.Spec.Defaults.Components[2].Env = fromSecret("POSTGRES_PASSWORD")
	current := got.Preview
	current.CreationTimestamp = metav1.NewTime(decideNow.Add(-time.Hour))
	next := pr
	next.HeadSHA = sha2
	moved := Decide(source, next, Approval{}, true, current, decideNow)
	if moved.Action != ActionApply {
		t.Fatalf("new commit: action = %s (%s), want Apply", moved.Action, moved.Reason)
	}
	if !equality.Semantic.DeepEqual(moved.Preview.Spec.GeneratedSecrets, current.Spec.GeneratedSecrets) {
		t.Errorf("new commit: generatedSecrets = %v, want %v",
			moved.Preview.Spec.GeneratedSecrets, current.Spec.GeneratedSecrets)
	}
	for i, c := range moved.Preview.Spec.Components {
		if !equality.Semantic.DeepEqual(c.Env, current.Spec.Components[i].Env) {
			t.Errorf("new commit: component %s env = %+v, want %+v", c.Name, c.Env, current.Spec.Components[i].Env)
		}
	}
}

func TestRenderImage(t *testing.T) {
	for template, want := range map[string]string{
		"ghcr.io/acme/app:pr-{{number}}-{{sha}}":  "ghcr.io/acme/app:pr-7-" + sha1,
		"acme/app:{{sha}}":                        "acme/app:" + sha1,
		"r.example.com:5000/a/{{number}}:{{sha}}": "r.example.com:5000/a/7:" + sha1,
	} {
		if got := RenderImage(template, 7, sha1); got != want {
			t.Errorf("RenderImage(%s) = %s, want %s", template, got, want)
		}
	}
	if got := PreviewName("acme-app", 1234); got != "acme-app-pr-1234" {
		t.Errorf("PreviewName = %s", got)
	}
}

func TestSourceFor(t *testing.T) {
	source := func(name, repository string) vesperv1alpha1.PreviewSource {
		return vesperv1alpha1.PreviewSource{ObjectMeta: metav1.ObjectMeta{Name: name},
			Spec: vesperv1alpha1.PreviewSourceSpec{Repository: repository}}
	}
	sources := []vesperv1alpha1.PreviewSource{
		source("acme-app", "acme/app"), source("acme-web", "acme/web"), source("web-again", "ACME/Web"),
	}

	got, err := SourceFor(sources, "Acme/App")
	if err != nil || got.Name != "acme-app" {
		t.Errorf("SourceFor(Acme/App) = %v, %v; want acme-app, compared without case", got, err)
	}
	if _, err := SourceFor(sources, "acme/api"); err == nil || !strings.Contains(err.Error(), "no PreviewSource") {
		t.Errorf("SourceFor(acme/api) error = %v, want none allows it", err)
	}
	if _, err := SourceFor(sources, "acme/web"); err == nil || !strings.Contains(err.Error(), "acme-web, web-again") {
		t.Errorf("SourceFor(acme/web) error = %v, want both named", err)
	}
}
