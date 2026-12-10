# API Reference

## Packages
- [vesper.eventide.dev/v1alpha1](#vespereventidedevv1alpha1)


## vesper.eventide.dev/v1alpha1

Package v1alpha1 contains API Schema definitions for the vesper v1alpha1 API group.

### Resource Types
- [PreviewEnvironment](#previewenvironment)
- [PreviewSource](#previewsource)



#### Component



Component is one service of a preview: one image, run by a Deployment of
its own and reached through a Service named after it (ADR-0008).



_Appears in:_
- [PreviewEnvironmentSpec](#previewenvironmentspec)

| Field | Description | Default | Validation |
| --- | --- | --- | --- |
| `name` _string_ | name of the component, a DNS label such as web, api or postgres. The<br />other components reach it at this name, inside the preview. |  | MaxLength: 63 <br />MinLength: 1 <br />Pattern: `^[a-z]([-a-z0-9]*[a-z0-9])?$` <br />Required: \{\} <br /> |
| `image` _string_ | image is the container image of the component, pinned with a tag other<br />than "latest" or with a digest, as spec.image. |  | MaxLength: 512 <br />MinLength: 1 <br />Required: \{\} <br /> |
| `port` _integer_ | port is the port the component listens on. Defaults to 8080. | 8080 | Maximum: 65535 <br />Minimum: 1 <br />Optional: \{\} <br /> |
| `replicas` _integer_ | replicas is the number of pods of the component. Defaults to 1, at<br />most 5. | 1 | Maximum: 5 <br />Minimum: 1 <br />Optional: \{\} <br /> |
| `env` _[EnvVar](#envvar) array_ | env sets environment variables in the container of the component.<br />Names are unique. Values are stored in plain text in the object: do not<br />put secrets here; take them from spec.generatedSecrets with valueFrom. |  | MaxItems: 64 <br />Optional: \{\} <br /> |
| `expose` _boolean_ | expose gives this component the URL of the preview. Exactly one<br />component of a preview is exposed; the others are only reachable<br />inside it. |  | Optional: \{\} <br /> |
| `runAsUser` _integer_ | runAsUser is the user ID the container of the component runs as, for<br />an image that starts as root by default, such as the official postgres<br />image (999). The preview namespace refuses root, so it is at least 1.<br />Unset, the user of the image applies. |  | Maximum: 2.147483647e+09 <br />Minimum: 1 <br />Optional: \{\} <br /> |
| `volumes` _[Volume](#volume) array_ | volumes are directories the component can write to, such as the data<br />of a database. Each one is empty when the pod starts and is deleted<br />with the pod: its data does not survive a new pod. Paths are unique.<br />The operator bounds the sum of their sizes for the whole preview. |  | MaxItems: 5 <br />Optional: \{\} <br /> |


#### ComponentStatus



ComponentStatus is the state of one component of a preview.



_Appears in:_
- [PreviewEnvironmentStatus](#previewenvironmentstatus)

| Field | Description | Default | Validation |
| --- | --- | --- | --- |
| `name` _string_ | name of the component. |  | MaxLength: 63 <br />MinLength: 1 <br />Required: \{\} <br /> |
| `ready` _boolean_ | ready is true when the Deployment of the component is available. |  | Required: \{\} <br /> |
| `reason` _string_ | reason says, in one word, why the component is not ready, such as<br />Provisioning, ImagePullFailed, CrashLooping or RolloutStuck. Empty when<br />it is ready. |  | MaxLength: 1024 <br />Optional: \{\} <br /> |
| `message` _string_ | message explains reason. Empty when the component is ready. |  | MaxLength: 32768 <br />Optional: \{\} <br /> |


#### ComponentTemplate



ComponentTemplate is a component of the previews of a source: a
Component whose image is a template. A template with {{sha}} follows the
commits of the pull request; one without it is a fixed image, such as a
database, pinned with a tag other than latest.



_Appears in:_
- [PreviewDefaults](#previewdefaults)

| Field | Description | Default | Validation |
| --- | --- | --- | --- |
| `name` _string_ | name of the component, a DNS label such as web, api or postgres. The<br />other components reach it at this name, inside the preview. |  | MaxLength: 63 <br />MinLength: 1 <br />Pattern: `^[a-z]([-a-z0-9]*[a-z0-9])?$` <br />Required: \{\} <br /> |
| `image` _string_ | image is the image of the component, as a template: \{\{number\}\} is<br />replaced by the number of the pull request, and \{\{sha\}\} by its head<br />commit, for example ghcr.io/acme/api:pr-\{\{number\}\}-\{\{sha\}\}. Without<br />\{\{sha\}\}, it is a fixed image such as postgres:17.2. It must give a<br />valid image reference pinned with a tag other than latest. |  | MaxLength: 512 <br />MinLength: 1 <br />Required: \{\} <br /> |
| `port` _integer_ | port is the port the component listens on. Defaults to 8080. | 8080 | Maximum: 65535 <br />Minimum: 1 <br />Optional: \{\} <br /> |
| `replicas` _integer_ | replicas is the number of pods of the component. Defaults to 1, at<br />most 5. | 1 | Maximum: 5 <br />Minimum: 1 <br />Optional: \{\} <br /> |
| `env` _[EnvVar](#envvar) array_ | env sets environment variables in the container of the component.<br />Their values are readable by anyone who can read this source: no<br />secrets. A secret comes from defaults.generatedSecrets, with<br />valueFrom.generatedSecret. |  | MaxItems: 64 <br />Optional: \{\} <br /> |
| `expose` _boolean_ | expose gives this component the URL of the preview. Exactly one<br />component is exposed. |  | Optional: \{\} <br /> |
| `runAsUser` _integer_ | runAsUser is the user ID the container of the component runs as, as<br />in a PreviewEnvironment. |  | Maximum: 2.147483647e+09 <br />Minimum: 1 <br />Optional: \{\} <br /> |
| `volumes` _[Volume](#volume) array_ | volumes are empty directories the component can write to, as in a<br />PreviewEnvironment. |  | MaxItems: 5 <br />Optional: \{\} <br /> |


#### EnvVar



EnvVar is an environment variable set in the preview's container.



_Appears in:_
- [Component](#component)
- [ComponentTemplate](#componenttemplate)
- [PreviewDefaults](#previewdefaults)
- [PreviewEnvironmentSpec](#previewenvironmentspec)

| Field | Description | Default | Validation |
| --- | --- | --- | --- |
| `name` _string_ | name of the variable, for example LOG_LEVEL. |  | MaxLength: 256 <br />MinLength: 1 <br />Pattern: `^[A-Za-z_][A-Za-z0-9_]*$` <br />Required: \{\} <br /> |
| `value` _string_ | value of the variable. Empty by default. |  | MaxLength: 4096 <br />Optional: \{\} <br /> |
| `valueFrom` _[EnvVarSource](#envvarsource)_ | valueFrom takes the value from a secret the operator generates for the<br />preview, instead of value. |  | Optional: \{\} <br /> |


#### EnvVarSource



EnvVarSource is where the value of an environment variable comes from.



_Appears in:_
- [EnvVar](#envvar)

| Field | Description | Default | Validation |
| --- | --- | --- | --- |
| `generatedSecret` _string_ | generatedSecret is the name of an entry of spec.generatedSecrets: the<br />variable holds its value. |  | MaxLength: 253 <br />MinLength: 1 <br />Pattern: `^[-._a-zA-Z0-9]+$` <br />Required: \{\} <br /> |


#### ForkPolicy

_Underlying type:_ _string_

ForkPolicy chooses whether pull requests from forks get a preview.

_Validation:_
- Enum: [Deny RequireLabel]

_Appears in:_
- [PreviewSourceSpec](#previewsourcespec)

| Field | Description |
| --- | --- |
| `Deny` | ForkDeny gives no preview to pull requests from forks.<br /> |
| `RequireLabel` | ForkRequireLabel gives one once someone with write access to the<br />repository adds the label preview.<br /> |


#### Phase

_Underlying type:_ _string_

Phase summarizes the state of a preview in one word. The conditions hold
the details.

_Validation:_
- Enum: [Pending Ready Failed Expired]

_Appears in:_
- [PreviewEnvironmentStatus](#previewenvironmentstatus)

| Field | Description |
| --- | --- |
| `Pending` | PhasePending means the preview is being set up.<br /> |
| `Ready` | PhaseReady means the application of the preview is running.<br /> |
| `Failed` | PhaseFailed means a problem blocks the preview. The conditions say which.<br /> |
| `Expired` | PhaseExpired means the TTL has passed and the preview is being deleted.<br /> |


#### PreviewDefaults



PreviewDefaults are the settings of the previews of a source, with the
bounds of a PreviewEnvironment.



_Appears in:_
- [PreviewSourceSpec](#previewsourcespec)

| Field | Description | Default | Validation |
| --- | --- | --- | --- |
| `components` _[ComponentTemplate](#componenttemplate) array_ | components are the services of each preview, as in a<br />PreviewEnvironment, with an image template each instead of an image.<br />At least one template contains \{\{sha\}\}, and exactly one component is<br />exposed. Not with image, nor with port, replicas or env in defaults. |  | MaxItems: 10 <br />MinItems: 1 <br />Optional: \{\} <br /> |
| `generatedSecrets` _string array_ | generatedSecrets names secret values, such as a database password,<br />that the operator generates for each preview of this source, as<br />spec.generatedSecrets of a PreviewEnvironment: created once per<br />preview, kept across its commits, and deleted with it. The env of a<br />component reads one with valueFrom.generatedSecret. Only the names<br />are in the source; no value is ever written in it, in the pull<br />request or in its comment. Names are unique keys of a Secret, such as<br />postgres-password; at most 16. |  | MaxItems: 16 <br />items:MaxLength: 253 <br />items:MinLength: 1 <br />items:Pattern: `^[-._a-zA-Z0-9]+$` <br />items:XValidation: \{self != '.' && self != '..' a generated secret cannot be named . or ..    <nil>\} <br />Optional: \{\} <br /> |
| `imagePullSecret` _string_ | imagePullSecret names a Secret of spec.namespace that holds the<br />credentials of a private registry, for the images of each preview of<br />this source: its spec.imagePullSecret. The Secret must be of type<br />kubernetes.io/dockerconfigjson and carry the label<br />vesper.eventide.dev/image-pull: "true". Give it read-only credentials<br />of a machine account. |  | MaxLength: 253 <br />MinLength: 1 <br />Pattern: `^[a-z0-9]([-a-z0-9]*[a-z0-9])?([.][a-z0-9]([-a-z0-9]*[a-z0-9])?)*$` <br />Optional: \{\} <br /> |
| `port` _integer_ | port is the port the application listens on, inside its container. | 8080 | Maximum: 65535 <br />Minimum: 1 <br />Optional: \{\} <br /> |
| `replicas` _integer_ | replicas is the number of pods of each preview. | 1 | Maximum: 5 <br />Minimum: 1 <br />Optional: \{\} <br /> |
| `ttl` _[Duration](https://kubernetes.io/docs/reference/generated/kubernetes-api/v1.37/#duration-v1-meta)_ | ttl is how long a preview lives after the last commit of its pull<br />request, from 1m to 168h. | 24h | Type: string <br />Optional: \{\} <br /> |
| `env` _[EnvVar](#envvar) array_ | env are environment variables given to each preview. Their values are<br />readable by anyone who can read this source: no secrets. valueFrom is<br />not supported here: secrets go in the env of components, from<br />generatedSecrets. |  | MaxItems: 64 <br />Optional: \{\} <br /> |


#### PreviewEnvironment



PreviewEnvironment is a temporary environment that runs one container
image, for example the build of a pull request, until its TTL expires.





| Field | Description | Default | Validation |
| --- | --- | --- | --- |
| `apiVersion` _string_ | `vesper.eventide.dev/v1alpha1` | | |
| `kind` _string_ | `PreviewEnvironment` | | |
| `metadata` _[ObjectMeta](https://kubernetes.io/docs/reference/generated/kubernetes-api/v1.37/#objectmeta-v1-meta)_ | Refer to Kubernetes API documentation for fields of `metadata`. |  | Optional: \{\} <br /> |
| `spec` _[PreviewEnvironmentSpec](#previewenvironmentspec)_ | spec defines the desired state of PreviewEnvironment |  | Required: \{\} <br /> |
| `status` _[PreviewEnvironmentStatus](#previewenvironmentstatus)_ | status defines the observed state of PreviewEnvironment |  | Optional: \{\} <br /> |


#### PreviewEnvironmentSpec



PreviewEnvironmentSpec is the preview a user asks for: which images to run,
how, and for how long. It gives either image, for a preview of one
application, or components, for several services (ADR-0008).



_Appears in:_
- [PreviewEnvironment](#previewenvironment)

| Field | Description | Default | Validation |
| --- | --- | --- | --- |
| `image` _string_ | image is the container image to run, pinned with a tag other than<br />"latest" or with a digest, for example ghcr.io/acme/app:pr-42 or<br />ghcr.io/acme/app@sha256:<64 hex characters>. A preview must show exactly<br />the code it was created for, and a moving tag would not. Required unless<br />components is set. |  | MaxLength: 512 <br />MinLength: 1 <br />Optional: \{\} <br /> |
| `components` _[Component](#component) array_ | components are the services of the preview, such as a frontend, an API<br />and a database, each from its own image. Exactly one is exposed: it<br />gets the URL of the preview. The others are reached inside the preview<br />by their name, for example http://api:8080. At most 10, with unique<br />names. Not with image, port, replicas or env, which each component<br />sets for itself. |  | MaxItems: 10 <br />MinItems: 1 <br />Optional: \{\} <br /> |
| `port` _integer_ | port is the port the container listens on. Defaults to 8080. | 8080 | Maximum: 65535 <br />Minimum: 1 <br />Optional: \{\} <br /> |
| `replicas` _integer_ | replicas is the number of pods to run. Defaults to 1, at most 5. | 1 | Maximum: 5 <br />Minimum: 1 <br />Optional: \{\} <br /> |
| `ttl` _[Duration](https://kubernetes.io/docs/reference/generated/kubernetes-api/v1.37/#duration-v1-meta)_ | ttl is how long the preview lives after its creation, as a duration such<br />as "24h" or "90m", between 1m and 168h (7 days). Defaults to 24h. When it<br />has passed, the preview is deleted. Raise it to extend the preview: the<br />total lifetime stays within 168h. | 24h | Type: string <br />Optional: \{\} <br /> |
| `env` _[EnvVar](#envvar) array_ | env sets environment variables in the container. Names are unique.<br />Values are stored in plain text in the object: do not put secrets here;<br />take them from generatedSecrets with valueFrom. |  | MaxItems: 64 <br />Optional: \{\} <br /> |
| `generatedSecrets` _string array_ | generatedSecrets names secret values, such as a database password,<br />that the operator generates for the preview: 32 random letters and<br />digits each, created once and kept in the Secret generated-secrets of<br />the preview namespace until the preview is deleted. An environment<br />variable reads one with valueFrom.generatedSecret. No value is ever<br />written in the spec. Names are unique keys of a Secret, such as<br />postgres-password; at most 16. |  | MaxItems: 16 <br />items:MaxLength: 253 <br />items:MinLength: 1 <br />items:Pattern: `^[-._a-zA-Z0-9]+$` <br />items:XValidation: \{self != '.' && self != '..' a generated secret cannot be named . or ..    <nil>\} <br />Optional: \{\} <br /> |
| `imagePullSecret` _string_ | imagePullSecret names a Secret of the namespace of this preview that<br />holds the credentials of a private registry. The operator copies it<br />into the preview namespace and every pod pulls its images with it; it<br />is never mounted in a container. The Secret must be of type<br />kubernetes.io/dockerconfigjson and carry the label<br />vesper.eventide.dev/image-pull: "true", so that naming a Secret is not<br />enough to have it copied. Give it read-only credentials. |  | MaxLength: 253 <br />MinLength: 1 <br />Pattern: `^[a-z0-9]([-a-z0-9]*[a-z0-9])?([.][a-z0-9]([-a-z0-9]*[a-z0-9])?)*$` <br />Optional: \{\} <br /> |


#### PreviewEnvironmentStatus



PreviewEnvironmentStatus is the state of a preview as observed by the
operator. Only the operator writes it, through the status subresource.



_Appears in:_
- [PreviewEnvironment](#previewenvironment)

| Field | Description | Default | Validation |
| --- | --- | --- | --- |
| `phase` _[Phase](#phase)_ | phase summarizes the state of the preview: Pending, Ready, Failed or<br />Expired. |  | Enum: [Pending Ready Failed Expired] <br />Optional: \{\} <br /> |
| `namespace` _string_ | namespace is the namespace the operator created for the preview, where<br />its application runs, for example vesper-team-a-pr-42-3f9c2a1b. It is<br />set once the namespace exists; look there for the pods, logs and events<br />of the preview. |  | MaxLength: 63 <br />Optional: \{\} <br /> |
| `url` _string_ | url is the address where the preview can be reached. |  | MaxLength: 2048 <br />Optional: \{\} <br /> |
| `internalURL` _string_ | internalURL is the address of the preview inside the cluster: its<br />Service, for example http://app.vesper-team-a-pr-42-3f9c2a1b.svc.cluster.local.<br />It is not reachable from outside the cluster. |  | MaxLength: 2048 <br />Optional: \{\} <br /> |
| `expiresAt` _[Time](https://kubernetes.io/docs/reference/generated/kubernetes-api/v1.37/#time-v1-meta)_ | expiresAt is when the preview will be deleted: its creation time plus<br />its ttl. |  | Optional: \{\} <br /> |
| `observedGeneration` _integer_ | observedGeneration is the metadata.generation of the spec this status<br />reflects. When it is lower than metadata.generation, the operator has<br />not processed the latest change yet. |  | Minimum: 0 <br />Optional: \{\} <br /> |
| `conditions` _[Condition](https://kubernetes.io/docs/reference/generated/kubernetes-api/v1.37/#condition-v1-meta) array_ | conditions describe the state of the preview in detail: "Ready" sums<br />it up, "Available" says whether its application runs, and "Expired"<br />whether its ttl has passed. Each condition has a status (True, False or<br />Unknown), a machine-readable reason and a human-readable message. |  | Optional: \{\} <br /> |
| `components` _[ComponentStatus](#componentstatus) array_ | components is the state of each component of the preview, in spec<br />order. A preview that gives image has one component, app. |  | MaxItems: 10 <br />Optional: \{\} <br /> |


#### PreviewSource



PreviewSource allows a GitHub repository to have previews of its pull
requests. It is cluster-scoped: an administrator of the cluster creates
it, not the teams, since it lets a repository run code on the cluster.





| Field | Description | Default | Validation |
| --- | --- | --- | --- |
| `apiVersion` _string_ | `vesper.eventide.dev/v1alpha1` | | |
| `kind` _string_ | `PreviewSource` | | |
| `metadata` _[ObjectMeta](https://kubernetes.io/docs/reference/generated/kubernetes-api/v1.37/#objectmeta-v1-meta)_ | Refer to Kubernetes API documentation for fields of `metadata`. |  | Optional: \{\} <br /> |
| `spec` _[PreviewSourceSpec](#previewsourcespec)_ | spec is the repository and the settings of its previews |  | Required: \{\} <br /> |


#### PreviewSourceSpec



PreviewSourceSpec allows a GitHub repository to have previews of its pull
requests, and says how to build them (ADR-0007). It gives either image,
for previews of one application, or defaults.components, for several
services (ADR-0008).



_Appears in:_
- [PreviewSource](#previewsource)

| Field | Description | Default | Validation |
| --- | --- | --- | --- |
| `repository` _string_ | repository is the GitHub repository, as <owner>/<name>, for example<br />acme/app. GitHub compares it without case. |  | MaxLength: 140 <br />Pattern: `^[A-Za-z0-9]([A-Za-z0-9-]\{0,37\}[A-Za-z0-9])?/[A-Za-z0-9._-]\{1,100\}$` <br />Required: \{\} <br /> |
| `image` _string_ | image is the image of a pull request, as a template: \{\{number\}\} is<br />replaced by the number of the pull request, and \{\{sha\}\} by its head<br />commit, for example ghcr.io/acme/app:pr-\{\{number\}\}-\{\{sha\}\}. It must<br />contain \{\{sha\}\}, so that each commit has an image of its own, and give<br />a valid image reference pinned with a tag other than latest. Required<br />unless defaults.components is set. |  | MaxLength: 512 <br />MinLength: 1 <br />Optional: \{\} <br /> |
| `buildWorkflow` _string_ | buildWorkflow is the file name of the GitHub Actions workflow that<br />builds the images, for example preview.yml: a preview switches to the<br />images of a commit once a run of this workflow succeeds on it, all<br />components together. Empty when the images are pushed before the pull<br />request event. |  | MaxLength: 100 <br />Pattern: `^[A-Za-z0-9._-]+[.]ya?ml$` <br />Optional: \{\} <br /> |
| `namespace` _string_ | namespace is where the PreviewEnvironment objects of this source are<br />created. Each of them still runs in a namespace of its own. |  | MaxLength: 63 <br />Pattern: `^[a-z0-9]([-a-z0-9]*[a-z0-9])?$` <br />Required: \{\} <br /> |
| `trigger` _[Trigger](#trigger)_ | trigger chooses which pull requests get a preview: All, every pull<br />request, and the label no-preview stops one; Label, only the pull<br />requests with the label preview. | All | Enum: [All Label] <br />Optional: \{\} <br /> |
| `forkPullRequests` _[ForkPolicy](#forkpolicy)_ | forkPullRequests chooses whether pull requests from forks get a<br />preview: Deny, never; RequireLabel, once someone with write access to<br />the repository adds the label preview. Their code is not reviewed. | Deny | Enum: [Deny RequireLabel] <br />Optional: \{\} <br /> |
| `defaults` _[PreviewDefaults](#previewdefaults)_ | defaults are the settings of the previews of this source. | \{  \} | Optional: \{\} <br /> |


#### Trigger

_Underlying type:_ _string_

Trigger chooses which pull requests of a repository get a preview.

_Validation:_
- Enum: [All Label]

_Appears in:_
- [PreviewSourceSpec](#previewsourcespec)

| Field | Description |
| --- | --- |
| `All` | TriggerAll gives every pull request a preview; the label no-preview<br />stops one.<br /> |
| `Label` | TriggerLabel gives a preview only to the pull requests with the label<br />preview.<br /> |


#### Volume



Volume is an empty directory mounted in the container of a component.



_Appears in:_
- [Component](#component)
- [ComponentTemplate](#componenttemplate)

| Field | Description | Default | Validation |
| --- | --- | --- | --- |
| `path` _string_ | path is where the directory is mounted in the container, an absolute<br />path such as /var/lib/postgresql/data. |  | MaxLength: 256 <br />MinLength: 2 <br />Pattern: `^(/[A-Za-z0-9._-]+)+$` <br />Required: \{\} <br /> |
| `sizeLimit` _string_ | sizeLimit is the most data the directory may hold, in Mi or Gi, such<br />as 512Mi or 1Gi. Past it, the pod is evicted. |  | MaxLength: 8 <br />Pattern: `^[1-9][0-9]\{0,5\}(Mi\|Gi)$` <br />Required: \{\} <br /> |


