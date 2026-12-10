// Copyright 2026 The Vesper Authors
// SPDX-License-Identifier: Apache-2.0

package github

import (
	"strings"
	"testing"
	"time"

	vesperv1alpha1 "github.com/eventide-oss/vesper/api/v1alpha1"
)

// badgeOf is the phase pill the comment shows for state, with its
// alternative text.
func badgeOf(state, alt string) string {
	return `<picture><source media="(prefers-color-scheme: dark)" srcset="` + BadgeBase + state + `-dark.svg">` +
		`<img alt="` + alt + `" src="` + BadgeBase + state + `-light.svg" height="22" align="absmiddle"></picture>`
}

func TestComment(t *testing.T) {
	expires := time.Date(2026, time.November, 14, 12, 0, 0, 0, time.FixedZone("CET", 3600))
	ready := Report{Preview: "acme-app-pr-42", State: StateReady, URL: "https://acme-app-pr-42.preview.example.com",
		HeadSHA: sha1, ExpiresAt: &expires, Trigger: vesperv1alpha1.TriggerAll,
		Components: []vesperv1alpha1.ComponentStatus{{Name: "app", Ready: true}}}

	want := `<!-- vesper:preview acme-app-pr-42 -->
### Your preview is ready ` + badgeOf("ready", "Ready") + `

**[acme-app-pr-42.preview.example.com ↗](https://acme-app-pr-42.preview.example.com)**

<table>
<tr><td>Commit</td><td><code>1111111</code></td></tr>
<tr><td>Expires</td><td>2026-11-14 11:00 UTC</td></tr>
</table>

<sub>Updated with each push. Deleted when the pull request closes or the TTL ends. Add the label ` + "`no-preview`" + ` to stop it. Previews by [Vesper](https://github.com/eventide-oss/vesper).</sub>
`
	if got := Comment(ready); got != want {
		t.Errorf("Comment(ready) =\n%s\nwant\n%s", got, want)
	}

	tests := []struct {
		name    string
		report  Report
		want    []string
		notWant []string
	}{
		{"starting", Report{Preview: "p", State: StateStarting, HeadSHA: sha1, URL: "https://p.example.com",
			Trigger: vesperv1alpha1.TriggerAll},
			[]string{"### Your preview is starting " + badgeOf("starting", "Starting"), "**[p.example.com ↗](https://p.example.com)**",
				"`no-preview`"}, []string{"Expires"}},
		{"a new commit from a fork waits", Report{Preview: "p", State: StateReady, HeadSHA: sha1, Notice: NoticeNewForkCommit},
			[]string{"\n> A new commit from a fork waits for approval: remove the label `preview` and add it again"}, nil},
		{"ready without a public URL", Report{Preview: "p", State: StateReady, HeadSHA: sha1},
			[]string{"No public URL: reach it with `kubectl port-forward`."}, []string{"↗"}},
		{"trigger Label", Report{Preview: "p", State: StateReady, Trigger: vesperv1alpha1.TriggerLabel},
			[]string{"Remove the label `preview` to stop it"}, []string{"no-preview", "<table>"}},
		{"failed", Report{Preview: "p", State: StateFailed, Reason: "PodsRejected: exceeded quota",
			URL: "https://p.example.com"},
			[]string{"### Your preview failed " + badgeOf("failed", "Failed"), "The preview cannot start.",
				"<details><summary>PodsRejected</summary>\n\nexceeded quota\n\n</details>"}, nil},
		{"expired", Report{Preview: "p", State: StateExpired, HeadSHA: sha1, URL: "https://p.example.com", ExpiresAt: &expires},
			[]string{"### Your preview expired " + badgeOf("expired", "Expired"), "The TTL passed with no new commit",
				"<code>1111111</code>", "Push a commit to bring the preview back."},
			[]string{"↗", "2026-11-14", "label"}},
		{"stopped", Report{Preview: "p", State: StateStopped, Reason: "the pull request is closed",
			URL: "https://p.example.com"},
			[]string{"### Your preview was stopped " + badgeOf("stopped", "Stopped"),
				"The preview was stopped because the pull request is closed. Its namespace and everything in it are deleted."},
			[]string{"↗"}},
		{"stopped without a reason", Report{Preview: "p", State: StateStopped},
			[]string{"The preview was stopped. Its namespace"}, []string{"because"}},
		{"a reason cannot inject Markdown or HTML", Report{Preview: "p", State: StateFailed,
			Reason: "bad | table\n<img src=x> `code` [link](https://evil.example)"},
			[]string{"bad \\| table &lt;img src=x&gt; 'code' \\[link\\](https://evil.example)"},
			[]string{"<img src=x", "`code`", "[link](https://evil.example)"}},
		{"a reason with a summary cannot inject HTML either", Report{Preview: "p", State: StateStopped,
			Reason: "</summary><script>alert(1)</script>"},
			[]string{"&lt;/summary&gt;&lt;script&gt;"}, []string{"<script>"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := Comment(tt.report)
			if !strings.HasPrefix(got, Marker(tt.report.Preview)) {
				t.Errorf("comment does not start with its marker:\n%s", got)
			}
			for _, w := range tt.want {
				if !strings.Contains(got, w) {
					t.Errorf("comment lacks %q:\n%s", w, got)
				}
			}
			for _, w := range tt.notWant {
				if strings.Contains(got, w) {
					t.Errorf("comment has %q:\n%s", w, got)
				}
			}
		})
	}
}

// TestCommentComponents: the comment of a preview of three components shows
// the state of each one, counts the ready ones in the alternative text of
// its pill, and folds the message of a component that failed.
func TestCommentComponents(t *testing.T) {
	stack := Report{Preview: "acme-app-pr-42", State: StateFailed, URL: "https://acme-app-pr-42.preview.example.com",
		HeadSHA: sha1, Trigger: vesperv1alpha1.TriggerAll,
		Reason: "ImagePullFailed: component api: pod api-1 cannot pull image ghcr.io/acme/api:pr-42: not found",
		Components: []vesperv1alpha1.ComponentStatus{
			{Name: "web", Ready: true},
			{Name: "api", Reason: vesperv1alpha1.ReasonImagePullFailed,
				Message: "pod api-1 cannot pull image ghcr.io/acme/api:pr-42: not found"},
			{Name: "postgres", Reason: vesperv1alpha1.ReasonProvisioning, Message: "0/1 replicas available"},
		}}

	want := `<!-- vesper:preview acme-app-pr-42 -->
### Your preview failed ` + badgeOf("failed", "Failed") + `

**[acme-app-pr-42.preview.example.com ↗](https://acme-app-pr-42.preview.example.com)**

The component ` + "`api`" + ` cannot start. The other components keep running.

<table>
<tr><td>Commit</td><td><code>1111111</code></td></tr>
</table>

| Component | State |
| --- | --- |
| web | ✓ Ready |
| api | ✕ ImagePullFailed |
| postgres | … Starting |

<details><summary>api: ImagePullFailed</summary>

pod api-1 cannot pull image ghcr.io/acme/api:pr-42: not found

</details>

<sub>Updated with each push. Deleted when the pull request closes or the TTL ends. Add the label ` + "`no-preview`" + ` to stop it. Previews by [Vesper](https://github.com/eventide-oss/vesper).</sub>
`
	if got := Comment(stack); got != want {
		t.Errorf("Comment(stack) =\n%s\nwant\n%s", got, want)
	}

	stack.State = StateStarting
	if got := Comment(stack); !strings.Contains(got, `alt="Starting 1/3"`) {
		t.Errorf("the pill of a starting stack does not count its ready components:\n%s", got)
	}

	stack.State = StateExpired
	if got := Comment(stack); strings.Contains(got, "| Component |") {
		t.Errorf("the comment of an expired preview shows its components:\n%s", got)
	}

	all := []vesperv1alpha1.ComponentStatus{{Name: "web", Reason: vesperv1alpha1.ReasonCrashLooping},
		{Name: "api", Reason: vesperv1alpha1.ReasonCrashLooping}}
	failed := Report{Preview: "p", State: StateFailed, Components: all}
	if got := Comment(failed); !strings.Contains(got, "The components `web`, `api` cannot start.\n") {
		t.Errorf("the comment of a stack where every component failed:\n%s", got)
	}
}

// TestReportKeyComponents: a change of state of one component changes the
// key of a preview of several components, so the comment is written again;
// the key of a preview of one image does not change with its component.
func TestReportKeyComponents(t *testing.T) {
	one := Report{Preview: "p", State: StateStarting, HeadSHA: sha1}
	withApp := one
	withApp.Components = []vesperv1alpha1.ComponentStatus{{Name: "app", Reason: vesperv1alpha1.ReasonProvisioning}}
	if reportKey(withApp) != reportKey(one) {
		t.Errorf("reportKey of one image = %q, want %q", reportKey(withApp), reportKey(one))
	}

	stack := Report{Preview: "p", State: StateStarting, HeadSHA: sha1, Components: []vesperv1alpha1.ComponentStatus{
		{Name: "web", Ready: true}, {Name: "api", Reason: vesperv1alpha1.ReasonProvisioning},
	}}
	before := reportKey(stack)
	stack.Components = []vesperv1alpha1.ComponentStatus{
		{Name: "web", Ready: true}, {Name: "api", Reason: vesperv1alpha1.ReasonCrashLooping},
	}
	if reportKey(stack) == before {
		t.Errorf("reportKey did not change when component api started crashing: %q", before)
	}
}

func TestDeploymentState(t *testing.T) {
	for _, tt := range []struct {
		state      State
		reason     string
		wantState  string
		wantPrefix string
	}{
		{StateStarting, "", "in_progress", "Starting"},
		{StateReady, "", "success", "The preview is ready"},
		{StateFailed, "RolloutStuck", "failure", "The preview failed: RolloutStuck"},
		{StateExpired, "", "inactive", DescriptionExpired},
		{StateStopped, "the pull request is closed", "inactive", "Stopped: the pull request is closed"},
	} {
		state, description := Report{State: tt.state, Reason: tt.reason}.DeploymentState()
		if state != tt.wantState || !strings.HasPrefix(description, tt.wantPrefix) {
			t.Errorf("%s: %s %q, want %s %q", tt.state, state, description, tt.wantState, tt.wantPrefix)
		}
	}
	if _, d := (Report{State: StateStopped}).DeploymentState(); strings.HasPrefix(d, DescriptionExpired) {
		t.Errorf("a stopped preview reads as expired: %q", d)
	}
}
