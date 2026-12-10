// Copyright 2026 The Vesper Authors
// SPDX-License-Identifier: Apache-2.0

package v1alpha1

import (
	"fmt"
	"regexp"
	"time"

	"k8s.io/apimachinery/pkg/api/resource"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/runtime"
)

const (
	// DefaultTTL is the ttl of a preview whose spec has none. The API server
	// fills it in (the default of spec.ttl), so it only matters for objects
	// it did not see.
	DefaultTTL = 24 * time.Hour
	// MaxTTL is the longest ttl the API server accepts (ADR-0004): it bounds
	// the whole life of a preview, extensions included.
	MaxTTL = 168 * time.Hour
)

// SingleComponentName is the name of the one component of a preview that
// gives image instead of components (ADR-0008). Its objects keep the names
// they had before components existed.
const SingleComponentName = "app"

// MaxComponents is the largest number of components of a preview; keep it
// equal to the MaxItems marker of spec.components.
const MaxComponents = 10

// PreviewEnvironmentSpec is the preview a user asks for: which images to run,
// how, and for how long. It gives either image, for a preview of one
// application, or components, for several services (ADR-0008).
// +kubebuilder:validation:XValidation:rule="has(self.image) || has(self.components)",message="give image, for one application, or components"
// +kubebuilder:validation:XValidation:rule="!has(self.components) || (!has(self.image) && !has(self.env) && (!has(self.port) || self.port == 8080) && (!has(self.replicas) || self.replicas == 1))",message="with components, set image, port, replicas and env in each component, not at the top of spec"
// +kubebuilder:validation:XValidation:rule="(!has(self.env) || self.env.all(e, !has(e.valueFrom) || (has(self.generatedSecrets) && e.valueFrom.generatedSecret in self.generatedSecrets))) && (!has(self.components) || self.components.all(c, !has(c.env) || c.env.all(e, !has(e.valueFrom) || (has(self.generatedSecrets) && e.valueFrom.generatedSecret in self.generatedSecrets))))",message="valueFrom.generatedSecret must name an entry of spec.generatedSecrets"
type PreviewEnvironmentSpec struct {
	// image is the container image to run, pinned with a tag other than
	// "latest" or with a digest, for example ghcr.io/acme/app:pr-42 or
	// ghcr.io/acme/app@sha256:<64 hex characters>. A preview must show exactly
	// the code it was created for, and a moving tag would not. Required unless
	// components is set.
	// +optional
	// +kubebuilder:validation:MinLength=1
	// +kubebuilder:validation:MaxLength=512
	// +kubebuilder:validation:XValidation:rule="self.matches('^([a-z0-9]([a-z0-9-]*[a-z0-9])?([.][a-z0-9]([a-z0-9-]*[a-z0-9])?)*(:[0-9]+)?/)?[a-z0-9]+(([._]|__|-+)[a-z0-9]+)*(/[a-z0-9]+(([._]|__|-+)[a-z0-9]+)*)*(:[A-Za-z0-9_][A-Za-z0-9_.-]{0,127})?(@sha256:[a-f0-9]{64})?$')",message="image must be a valid image reference in lowercase, such as ghcr.io/acme/app:pr-42"
	// +kubebuilder:validation:XValidation:rule="self.matches('@sha256:[a-f0-9]{64}$') || (self.matches(':[A-Za-z0-9_][A-Za-z0-9_.-]{0,127}$') && !self.endsWith(':latest'))",message="image must be pinned with a tag other than latest, or with a digest"
	Image string `json:"image,omitempty"`

	// components are the services of the preview, such as a frontend, an API
	// and a database, each from its own image. Exactly one is exposed: it
	// gets the URL of the preview. The others are reached inside the preview
	// by their name, for example http://api:8080. At most 10, with unique
	// names. Not with image, port, replicas or env, which each component
	// sets for itself.
	// +optional
	// +listType=map
	// +listMapKey=name
	// +kubebuilder:validation:MinItems=1
	// +kubebuilder:validation:MaxItems=10
	// +kubebuilder:validation:XValidation:rule="self.filter(c, has(c.expose) && c.expose).size() == 1",message="exactly one component must have expose: true"
	Components []Component `json:"components,omitempty"`

	// port is the port the container listens on. Defaults to 8080.
	// +optional
	// +kubebuilder:default=8080
	// +kubebuilder:validation:Minimum=1
	// +kubebuilder:validation:Maximum=65535
	Port int32 `json:"port,omitempty"`

	// replicas is the number of pods to run. Defaults to 1, at most 5.
	// +optional
	// +kubebuilder:default=1
	// +kubebuilder:validation:Minimum=1
	// +kubebuilder:validation:Maximum=5
	Replicas int32 `json:"replicas,omitempty"`

	// ttl is how long the preview lives after its creation, as a duration such
	// as "24h" or "90m", between 1m and 168h (7 days). Defaults to 24h. When it
	// has passed, the preview is deleted. Raise it to extend the preview: the
	// total lifetime stays within 168h.
	// +optional
	// +kubebuilder:default="24h"
	// +kubebuilder:validation:Type=string
	// +kubebuilder:validation:XValidation:rule="self.matches('^([0-9]+([.][0-9]+)?(h|m|s))+$') && duration(self) >= duration('1m') && duration(self) <= duration('168h')",message="ttl must be a duration such as 24h or 90m, between 1m and 168h"
	TTL *metav1.Duration `json:"ttl,omitempty"`

	// env sets environment variables in the container. Names are unique.
	// Values are stored in plain text in the object: do not put secrets here;
	// take them from generatedSecrets with valueFrom.
	// +optional
	// +listType=map
	// +listMapKey=name
	// +kubebuilder:validation:MaxItems=64
	Env []EnvVar `json:"env,omitempty"`

	// generatedSecrets names secret values, such as a database password,
	// that the operator generates for the preview: 32 random letters and
	// digits each, created once and kept in the Secret generated-secrets of
	// the preview namespace until the preview is deleted. An environment
	// variable reads one with valueFrom.generatedSecret. No value is ever
	// written in the spec. Names are unique keys of a Secret, such as
	// postgres-password; at most 16.
	// +optional
	// +listType=set
	// +kubebuilder:validation:MaxItems=16
	// +kubebuilder:validation:items:MinLength=1
	// +kubebuilder:validation:items:MaxLength=253
	// +kubebuilder:validation:items:Pattern=`^[-._a-zA-Z0-9]+$`
	// +kubebuilder:validation:items:XValidation:rule="self != '.' && self != '..'",message="a generated secret cannot be named . or .."
	GeneratedSecrets []string `json:"generatedSecrets,omitempty"`

	// imagePullSecret names a Secret of the namespace of this preview that
	// holds the credentials of a private registry. The operator copies it
	// into the preview namespace and every pod pulls its images with it; it
	// is never mounted in a container. The Secret must be of type
	// kubernetes.io/dockerconfigjson and carry the label
	// vesper.eventide.dev/image-pull: "true", so that naming a Secret is not
	// enough to have it copied. Give it read-only credentials.
	// +optional
	// +kubebuilder:validation:MinLength=1
	// +kubebuilder:validation:MaxLength=253
	// +kubebuilder:validation:Pattern=`^[a-z0-9]([-a-z0-9]*[a-z0-9])?([.][a-z0-9]([-a-z0-9]*[a-z0-9])?)*$`
	ImagePullSecret string `json:"imagePullSecret,omitempty"`
}

// MaxGeneratedSecrets is the most generated secrets a preview may have. Keep
// it equal to the MaxItems marker of spec.generatedSecrets.
const MaxGeneratedSecrets = 16

// Component is one service of a preview: one image, run by a Deployment of
// its own and reached through a Service named after it (ADR-0008).
type Component struct {
	// name of the component, a DNS label such as web, api or postgres. The
	// other components reach it at this name, inside the preview.
	// +required
	// +kubebuilder:validation:MinLength=1
	// +kubebuilder:validation:MaxLength=63
	// +kubebuilder:validation:Pattern=`^[a-z]([-a-z0-9]*[a-z0-9])?$`
	Name string `json:"name"`

	// image is the container image of the component, pinned with a tag other
	// than "latest" or with a digest, as spec.image.
	// +required
	// +kubebuilder:validation:MinLength=1
	// +kubebuilder:validation:MaxLength=512
	// +kubebuilder:validation:XValidation:rule="self.matches('^([a-z0-9]([a-z0-9-]*[a-z0-9])?([.][a-z0-9]([a-z0-9-]*[a-z0-9])?)*(:[0-9]+)?/)?[a-z0-9]+(([._]|__|-+)[a-z0-9]+)*(/[a-z0-9]+(([._]|__|-+)[a-z0-9]+)*)*(:[A-Za-z0-9_][A-Za-z0-9_.-]{0,127})?(@sha256:[a-f0-9]{64})?$')",message="image must be a valid image reference in lowercase, such as ghcr.io/acme/app:pr-42"
	// +kubebuilder:validation:XValidation:rule="self.matches('@sha256:[a-f0-9]{64}$') || (self.matches(':[A-Za-z0-9_][A-Za-z0-9_.-]{0,127}$') && !self.endsWith(':latest'))",message="image must be pinned with a tag other than latest, or with a digest"
	Image string `json:"image"`

	// port is the port the component listens on. Defaults to 8080.
	// +optional
	// +kubebuilder:default=8080
	// +kubebuilder:validation:Minimum=1
	// +kubebuilder:validation:Maximum=65535
	Port int32 `json:"port,omitempty"`

	// replicas is the number of pods of the component. Defaults to 1, at
	// most 5.
	// +optional
	// +kubebuilder:default=1
	// +kubebuilder:validation:Minimum=1
	// +kubebuilder:validation:Maximum=5
	Replicas int32 `json:"replicas,omitempty"`

	// env sets environment variables in the container of the component.
	// Names are unique. Values are stored in plain text in the object: do not
	// put secrets here; take them from spec.generatedSecrets with valueFrom.
	// +optional
	// +listType=map
	// +listMapKey=name
	// +kubebuilder:validation:MaxItems=64
	Env []EnvVar `json:"env,omitempty"`

	// expose gives this component the URL of the preview. Exactly one
	// component of a preview is exposed; the others are only reachable
	// inside it.
	// +optional
	Expose bool `json:"expose,omitempty"`

	// runAsUser is the user ID the container of the component runs as, for
	// an image that starts as root by default, such as the official postgres
	// image (999). The preview namespace refuses root, so it is at least 1.
	// Unset, the user of the image applies.
	// +optional
	// +kubebuilder:validation:Minimum=1
	// +kubebuilder:validation:Maximum=2147483647
	RunAsUser *int64 `json:"runAsUser,omitempty"`

	// volumes are directories the component can write to, such as the data
	// of a database. Each one is empty when the pod starts and is deleted
	// with the pod: its data does not survive a new pod. Paths are unique.
	// The operator bounds the sum of their sizes for the whole preview.
	// +optional
	// +listType=map
	// +listMapKey=path
	// +kubebuilder:validation:MaxItems=5
	Volumes []Volume `json:"volumes,omitempty"`
}

// MaxVolumes is the most volumes a component may have. Keep it equal to the
// MaxItems marker of Component.Volumes.
const MaxVolumes = 5

// Volume is an empty directory mounted in the container of a component.
type Volume struct {
	// path is where the directory is mounted in the container, an absolute
	// path such as /var/lib/postgresql/data.
	// +required
	// +kubebuilder:validation:MinLength=2
	// +kubebuilder:validation:MaxLength=256
	// +kubebuilder:validation:Pattern=`^(/[A-Za-z0-9._-]+)+$`
	// +kubebuilder:validation:XValidation:rule="!self.split('/').exists(p, p == '.' || p == '..')",message="path must not contain . or .. elements"
	Path string `json:"path"`

	// sizeLimit is the most data the directory may hold, in Mi or Gi, such
	// as 512Mi or 1Gi. Past it, the pod is evicted.
	// +required
	// +kubebuilder:validation:MaxLength=8
	// +kubebuilder:validation:Pattern=`^[1-9][0-9]{0,5}(Mi|Gi)$`
	SizeLimit string `json:"sizeLimit"`
}

// Size returns sizeLimit as a quantity. The schema accepts only a positive
// number of Mi or Gi; anything else, from an object the API server did not
// validate, is an error.
func (v Volume) Size() (resource.Quantity, error) {
	if !sizeLimitPattern.MatchString(v.SizeLimit) {
		return resource.Quantity{}, fmt.Errorf("sizeLimit %q of volume %s is not a size in Mi or Gi, such as 1Gi",
			v.SizeLimit, v.Path)
	}
	return resource.ParseQuantity(v.SizeLimit)
}

// sizeLimitPattern is the pattern of Volume.SizeLimit in the schema.
var sizeLimitPattern = regexp.MustCompile(`^[1-9][0-9]{0,5}(Mi|Gi)$`)

// ComponentList returns the components of the preview: spec.components, or,
// for a spec that gives image, one exposed component named app with the
// image, port, replicas and env of the spec. Code that runs a preview reads
// this list, so that it handles both forms the same way.
func (s *PreviewEnvironmentSpec) ComponentList() []Component {
	if len(s.Components) > 0 {
		return s.Components
	}
	return []Component{{
		Name:     SingleComponentName,
		Image:    s.Image,
		Port:     s.Port,
		Replicas: s.Replicas,
		Env:      s.Env,
		Expose:   true,
	}}
}

// EnvVar is an environment variable set in the preview's container.
// +kubebuilder:validation:XValidation:rule="!(has(self.value) && has(self.valueFrom))",message="set value or valueFrom, not both"
type EnvVar struct {
	// name of the variable, for example LOG_LEVEL.
	// +required
	// +kubebuilder:validation:MinLength=1
	// +kubebuilder:validation:MaxLength=256
	// +kubebuilder:validation:Pattern=`^[A-Za-z_][A-Za-z0-9_]*$`
	Name string `json:"name"`

	// value of the variable. Empty by default.
	// +optional
	// +kubebuilder:validation:MaxLength=4096
	Value string `json:"value,omitempty"`

	// valueFrom takes the value from a secret the operator generates for the
	// preview, instead of value.
	// +optional
	ValueFrom *EnvVarSource `json:"valueFrom,omitempty"`
}

// EnvVarSource is where the value of an environment variable comes from.
type EnvVarSource struct {
	// generatedSecret is the name of an entry of spec.generatedSecrets: the
	// variable holds its value.
	// +required
	// +kubebuilder:validation:MinLength=1
	// +kubebuilder:validation:MaxLength=253
	// +kubebuilder:validation:Pattern=`^[-._a-zA-Z0-9]+$`
	GeneratedSecret string `json:"generatedSecret"`
}

// Phase summarizes the state of a preview in one word. The conditions hold
// the details.
// +kubebuilder:validation:Enum=Pending;Ready;Failed;Expired
type Phase string

const (
	// PhasePending means the preview is being set up.
	PhasePending Phase = "Pending"
	// PhaseReady means the application of the preview is running.
	PhaseReady Phase = "Ready"
	// PhaseFailed means a problem blocks the preview. The conditions say which.
	PhaseFailed Phase = "Failed"
	// PhaseExpired means the TTL has passed and the preview is being deleted.
	PhaseExpired Phase = "Expired"
)

// Condition types of a preview.
const (
	// ConditionReady sums up the preview: True when its application is
	// running and reachable. When it is False, its reason says what blocks.
	ConditionReady = "Ready"
	// ConditionAvailable is True when every replica of the application runs
	// the requested image.
	ConditionAvailable = "Available"
	// ConditionExpired is True once the ttl of the preview has passed.
	ConditionExpired = "Expired"
)

// Reasons of the conditions of a preview, and of the events of the same name.
const (
	// ReasonProvisioning means the operator is setting up the preview, or
	// its application is starting (Ready, Available).
	ReasonProvisioning = "Provisioning"
	// ReasonDeploymentAvailable means every replica of the application, of
	// each component, runs the requested image, behind its Service (Ready,
	// Available).
	ReasonDeploymentAvailable = "DeploymentAvailable"
	// ReasonPodsRejected means the API server rejects the pods of the
	// preview, for example because its ResourceQuota is full. The message
	// gives the error (Ready, Available).
	ReasonPodsRejected = "PodsRejected"
	// ReasonImagePullFailed means a pod of the preview cannot pull its
	// image: a tag that does not exist, a private registry, a typo. The
	// message gives the error of the kubelet (Ready, Available).
	ReasonImagePullFailed = "ImagePullFailed"
	// ReasonCrashLooping means the application of the preview exits again
	// and again, and Kubernetes waits longer before each restart. The
	// message gives its last exit code (Ready, Available).
	ReasonCrashLooping = "CrashLooping"
	// ReasonRolloutStuck means the application made no progress for the
	// progress deadline of its Deployment, 10 minutes, for a cause the pods
	// do not tell as ImagePullFailed or CrashLooping (Ready, Available).
	ReasonRolloutStuck = "RolloutStuck"
	// ReasonNamespaceConflict means the namespace the preview needs exists and
	// was not created by Vesper for this preview. Vesper leaves it untouched
	// (Ready, Available).
	ReasonNamespaceConflict = "NamespaceConflict"
	// ReasonReconcileError means the operator failed to set up the preview,
	// for example because an object it needs exists and is not Vesper's. The
	// message gives the error, and the operator retries (Ready).
	ReasonReconcileError = "ReconcileError"
	// ReasonVolumesTooLarge means the volumes of the preview, times the
	// replicas of their components, take more disk than the operator allows
	// (Ready, Available).
	ReasonVolumesTooLarge = "VolumesTooLarge"
	// ReasonImagePullSecretInvalid means spec.imagePullSecret names a Secret
	// that is missing, not of type kubernetes.io/dockerconfigjson, or
	// without the label vesper.eventide.dev/image-pull: "true" (Ready,
	// Available).
	ReasonImagePullSecretInvalid = "ImagePullSecretInvalid"
	// ReasonExpired means the ttl of the preview has passed: it is being
	// deleted (Ready).
	ReasonExpired = "Expired"
	// ReasonTTLNotReached means the ttl has not passed. The message gives the
	// expiry (Expired is False).
	ReasonTTLNotReached = "TTLNotReached"
	// ReasonTTLPassed means the ttl has passed (Expired is True).
	ReasonTTLPassed = "TTLPassed"
)

// PreviewEnvironmentStatus is the state of a preview as observed by the
// operator. Only the operator writes it, through the status subresource.
type PreviewEnvironmentStatus struct {
	// phase summarizes the state of the preview: Pending, Ready, Failed or
	// Expired.
	// +optional
	Phase Phase `json:"phase,omitempty"`

	// namespace is the namespace the operator created for the preview, where
	// its application runs, for example vesper-team-a-pr-42-3f9c2a1b. It is
	// set once the namespace exists; look there for the pods, logs and events
	// of the preview.
	// +optional
	// +kubebuilder:validation:MaxLength=63
	Namespace string `json:"namespace,omitempty"`

	// url is the address where the preview can be reached.
	// +optional
	// +kubebuilder:validation:MaxLength=2048
	URL string `json:"url,omitempty"`

	// internalURL is the address of the preview inside the cluster: its
	// Service, for example http://app.vesper-team-a-pr-42-3f9c2a1b.svc.cluster.local.
	// It is not reachable from outside the cluster.
	// +optional
	// +kubebuilder:validation:MaxLength=2048
	InternalURL string `json:"internalURL,omitempty"`

	// expiresAt is when the preview will be deleted: its creation time plus
	// its ttl.
	// +optional
	ExpiresAt *metav1.Time `json:"expiresAt,omitempty"`

	// observedGeneration is the metadata.generation of the spec this status
	// reflects. When it is lower than metadata.generation, the operator has
	// not processed the latest change yet.
	// +optional
	// +kubebuilder:validation:Minimum=0
	ObservedGeneration int64 `json:"observedGeneration,omitempty"`

	// conditions describe the state of the preview in detail: "Ready" sums
	// it up, "Available" says whether its application runs, and "Expired"
	// whether its ttl has passed. Each condition has a status (True, False or
	// Unknown), a machine-readable reason and a human-readable message.
	// +listType=map
	// +listMapKey=type
	// +optional
	Conditions []metav1.Condition `json:"conditions,omitempty"`

	// components is the state of each component of the preview, in spec
	// order. A preview that gives image has one component, app.
	// +listType=map
	// +listMapKey=name
	// +kubebuilder:validation:MaxItems=10
	// +optional
	Components []ComponentStatus `json:"components,omitempty"`
}

// ComponentStatus is the state of one component of a preview.
type ComponentStatus struct {
	// name of the component.
	// +required
	// +kubebuilder:validation:MinLength=1
	// +kubebuilder:validation:MaxLength=63
	Name string `json:"name"`

	// ready is true when the Deployment of the component is available.
	// +required
	Ready bool `json:"ready"`

	// reason says, in one word, why the component is not ready, such as
	// Provisioning, ImagePullFailed, CrashLooping or RolloutStuck. Empty when
	// it is ready.
	// +optional
	// +kubebuilder:validation:MaxLength=1024
	Reason string `json:"reason,omitempty"`

	// message explains reason. Empty when the component is ready.
	// +optional
	// +kubebuilder:validation:MaxLength=32768
	Message string `json:"message,omitempty"`
}

// +kubebuilder:object:root=true
// +kubebuilder:subresource:status
// +kubebuilder:resource:shortName=pe
// +kubebuilder:validation:XValidation:rule="self.metadata.name.size() <= 63",message="name must be at most 63 characters: it is used as a label value on the objects of the preview"
// +kubebuilder:printcolumn:name="Phase",type=string,JSONPath=`.status.phase`
// +kubebuilder:printcolumn:name="URL",type=string,JSONPath=`.status.url`
// +kubebuilder:printcolumn:name="Expires",type=string,JSONPath=`.status.expiresAt`
// +kubebuilder:printcolumn:name="Age",type=date,JSONPath=`.metadata.creationTimestamp`
// +kubebuilder:printcolumn:name="Image",type=string,JSONPath=`.spec.image`,priority=1
// +kubebuilder:printcolumn:name="TTL",type=string,JSONPath=`.spec.ttl`,priority=1
// +kubebuilder:printcolumn:name="Runs In",type=string,JSONPath=`.status.namespace`,priority=1
// +kubebuilder:printcolumn:name="Internal URL",type=string,JSONPath=`.status.internalURL`,priority=1

// PreviewEnvironment is a temporary environment that runs one container
// image, for example the build of a pull request, until its TTL expires.
type PreviewEnvironment struct {
	metav1.TypeMeta `json:",inline"`

	// metadata is a standard object metadata
	// +optional
	metav1.ObjectMeta `json:"metadata,omitzero"`

	// spec defines the desired state of PreviewEnvironment
	// +required
	Spec PreviewEnvironmentSpec `json:"spec"`

	// status defines the observed state of PreviewEnvironment
	// +optional
	Status PreviewEnvironmentStatus `json:"status,omitzero"`
}

// +kubebuilder:object:root=true

// PreviewEnvironmentList contains a list of PreviewEnvironment
type PreviewEnvironmentList struct {
	metav1.TypeMeta `json:",inline"`
	metav1.ListMeta `json:"metadata,omitzero"`
	Items           []PreviewEnvironment `json:"items"`
}

func init() {
	SchemeBuilder.Register(func(s *runtime.Scheme) error {
		s.AddKnownTypes(SchemeGroupVersion, &PreviewEnvironment{}, &PreviewEnvironmentList{})
		return nil
	})
}
