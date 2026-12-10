// Copyright 2026 The Vesper Authors
// SPDX-License-Identifier: Apache-2.0

package github

import (
	"fmt"
	"strings"
	"time"

	vesperv1alpha1 "github.com/eventide-oss/vesper/api/v1alpha1"
)

// State is what the pull request shows of its preview (ADR-0007).
type State string

const (
	// StateStarting: the preview is created, its pods are not ready yet.
	StateStarting State = "Starting"
	// StateReady: the application runs, at its URL.
	StateReady State = "Ready"
	// StateFailed: a problem blocks the preview; Reason says which.
	StateFailed State = "Failed"
	// StateExpired: the ttl of the preview passed. A new commit brings it
	// back; the resync does not.
	StateExpired State = "Expired"
	// StateStopped: the preview was deleted for another reason, given in
	// Reason: the pull request closed, or got the label no-preview.
	StateStopped State = "Stopped"
)

// DescriptionExpired starts the description of the inactive status of an
// expired preview: the resync reads it to leave the preview expired.
const DescriptionExpired = "Expired"

// Report is what the pull request shows of its preview.
type Report struct {
	// Preview is the name of the PreviewEnvironment.
	Preview string
	State   State
	// URL is the address of the preview; empty without a preview domain.
	URL string
	// HeadSHA is the commit the preview runs.
	HeadSHA string
	// ExpiresAt is when the preview expires; nil when unknown.
	ExpiresAt *time.Time
	// Reason says why the preview failed or stopped.
	Reason string
	// Trigger tells which label stops the preview.
	Trigger vesperv1alpha1.Trigger
	// Notice is a line written by the integration, shown under the preview:
	// for example, a new commit from a fork that waits for approval.
	Notice string
	// Components is the state of each component of the preview, from its
	// status. The comment shows them when there are several.
	Components []vesperv1alpha1.ComponentStatus
}

// componentState is the word the comment shows for the state of a
// component: Ready, Starting while its pods start, Failed otherwise.
func componentState(c vesperv1alpha1.ComponentStatus) State {
	switch {
	case c.Ready:
		return StateReady
	case c.Reason == vesperv1alpha1.ReasonProvisioning:
		return StateStarting
	default:
		return StateFailed
	}
}

// showsComponents reports whether the comment of r has a table of its
// components: for a preview of several components that runs or tries to.
func (r Report) showsComponents() bool {
	return len(r.Components) > 1 &&
		(r.State == StateStarting || r.State == StateReady || r.State == StateFailed)
}

// DeploymentState returns the state of the GitHub deployment status of r,
// and its description.
func (r Report) DeploymentState() (state, description string) {
	switch r.State {
	case StateStarting:
		return "in_progress", "Starting the preview"
	case StateReady:
		return "success", "The preview is ready"
	case StateFailed:
		return "failure", "The preview failed: " + r.Reason
	case StateExpired:
		return "inactive", DescriptionExpired + ": push a commit to bring the preview back"
	default:
		return "inactive", "Stopped: " + r.Reason
	}
}

// Marker identifies the comment of a preview, hidden in its body: the
// integration finds its own comment again with it.
func Marker(preview string) string {
	return "<!-- vesper:preview " + preview + " -->"
}

// BadgeBase is where the docs site serves the phase pills of the comment, one
// SVG per state and theme of GitHub (site/public/badges). A new design gets a
// new version in the path: GitHub caches the images of old comments.
const BadgeBase = "https://vesperctl.dvmnthonyy.me/badges/v1/"

// Comment returns the body of the comment of the preview on its pull
// request, in Markdown. It is written again only when the report changes,
// so it gives the expiry as a date, not as a time left. Text from the
// cluster, reasons and messages, is escaped.
func Comment(r Report) string {
	var b strings.Builder
	b.WriteString(Marker(r.Preview) + "\n")

	headings := map[State]string{
		StateStarting: "Your preview is starting",
		StateReady:    "Your preview is ready",
		StateFailed:   "Your preview failed",
		StateExpired:  "Your preview expired",
		StateStopped:  "Your preview was stopped",
	}
	fmt.Fprintf(&b, "### %s %s\n\n", headings[r.State], r.badge())

	live := r.State != StateExpired && r.State != StateStopped
	switch {
	case live && r.URL != "":
		fmt.Fprintf(&b, "**[%s ↗](%s)**\n\n", strings.TrimPrefix(strings.TrimPrefix(r.URL, "https://"), "http://"), r.URL)
	case r.State == StateReady:
		b.WriteString("No public URL: reach it with `kubectl port-forward`.\n\n")
	}

	switch r.State {
	case StateFailed:
		r.writeFailure(&b)
	case StateExpired:
		b.WriteString("The TTL passed with no new commit, so the preview was deleted. The pull request is untouched.\n\n")
	case StateStopped:
		because := ""
		if r.Reason != "" {
			because = " because " + escape(r.Reason)
		}
		fmt.Fprintf(&b, "The preview was stopped%s. Its namespace and everything in it are deleted.\n\n", because)
	}

	// The facts, one per row, which reads on a phone.
	var facts []string
	if len(r.HeadSHA) >= 7 {
		facts = append(facts, "<tr><td>Commit</td><td><code>"+escape(r.HeadSHA[:7])+"</code></td></tr>")
	}
	if live && r.ExpiresAt != nil {
		facts = append(facts, "<tr><td>Expires</td><td>"+r.ExpiresAt.UTC().Format("2006-01-02 15:04 UTC")+"</td></tr>")
	}
	if len(facts) > 0 {
		b.WriteString("<table>\n" + strings.Join(facts, "\n") + "\n</table>\n\n")
	}

	if r.showsComponents() {
		b.WriteString("| Component | State |\n| --- | --- |\n")
		for _, c := range r.Components {
			state := "✓ Ready"
			switch componentState(c) {
			case StateStarting:
				state = "… Starting"
			case StateFailed:
				state = "✕ " + escape(c.Reason)
			}
			fmt.Fprintf(&b, "| %s | %s |\n", escape(c.Name), state)
		}
		b.WriteString("\n")
		for _, c := range r.Components {
			if componentState(c) == StateFailed {
				details(&b, escape(c.Name+": "+c.Reason), escape(c.Message))
			}
		}
	}
	if r.Notice != "" {
		fmt.Fprintf(&b, "> %s\n\n", r.Notice)
	}

	var footer string
	switch {
	case r.State == StateExpired:
		footer = "Push a commit to bring the preview back."
	case r.Trigger == vesperv1alpha1.TriggerLabel:
		footer = "Updated with each push. Deleted when the pull request closes or the TTL ends. " +
			"Remove the label `" + LabelPreview + "` to stop it."
	default:
		footer = "Updated with each push. Deleted when the pull request closes or the TTL ends. " +
			"Add the label `" + LabelNoPreview + "` to stop it."
	}
	fmt.Fprintf(&b, "<sub>%s Previews by [Vesper](https://github.com/eventide-oss/vesper).</sub>\n", footer)
	return b.String()
}

// badge returns the phase pill of r: an image in the light or the dark theme
// of the reader, whose alternative text names the state, with the count of
// ready components for a stack that starts or runs. GitHub removes style
// attributes but keeps align: absmiddle centers the pill on the text of the
// heading instead of resting it on the baseline.
func (r Report) badge() string {
	alt := string(r.State)
	if len(r.Components) > 1 && (r.State == StateStarting || r.State == StateReady) {
		ready := 0
		for _, c := range r.Components {
			if c.Ready {
				ready++
			}
		}
		alt = fmt.Sprintf("%s %d/%d", r.State, ready, len(r.Components))
	}
	name := BadgeBase + strings.ToLower(string(r.State))
	return fmt.Sprintf(`<picture><source media="(prefers-color-scheme: dark)" srcset="%s-dark.svg">`+
		`<img alt="%s" src="%s-light.svg" height="22" align="absmiddle"></picture>`, name, alt, name)
}

// writeFailure says what failed: the components that cannot start, whose
// messages follow the table, or the reason of the preview.
func (r Report) writeFailure(b *strings.Builder) {
	if r.showsComponents() {
		var failed []string
		for _, c := range r.Components {
			if componentState(c) == StateFailed {
				failed = append(failed, "`"+escape(c.Name)+"`")
			}
		}
		switch {
		case len(failed) == 1:
			fmt.Fprintf(b, "The component %s cannot start.", failed[0])
		case len(failed) > 1:
			fmt.Fprintf(b, "The components %s cannot start.", strings.Join(failed, ", "))
		default:
			b.WriteString("The preview cannot start.")
		}
		if n := len(failed); n > 0 && n < len(r.Components) {
			b.WriteString(" The other components keep running.")
		}
		b.WriteString("\n\n")
		return
	}
	b.WriteString("The preview cannot start.\n\n")
	if reason, message, ok := strings.Cut(r.Reason, ": "); ok {
		details(b, escape(reason), escape(message))
	} else if r.Reason != "" {
		fmt.Fprintf(b, "%s\n\n", escape(r.Reason))
	}
}

// details writes a folded block: summary visible, the message on a click.
// Both are escaped by the caller.
func details(b *strings.Builder, summary, message string) {
	fmt.Fprintf(b, "<details><summary>%s</summary>\n\n%s\n\n</details>\n\n", summary, message)
}

// escape keeps a reason, which may quote an error of the cluster, from
// breaking the Markdown of the comment or hiding text in it.
func escape(s string) string {
	s = truncate(s, 300)
	return strings.NewReplacer("<", "&lt;", ">", "&gt;", "|", "\\|", "\n", " ", "`", "'",
		"[", "\\[", "]", "\\]").Replace(s)
}
