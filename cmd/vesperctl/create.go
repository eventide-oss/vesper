// Copyright 2026 The Vesper Authors
// SPDX-License-Identifier: Apache-2.0

package main

import (
	"errors"
	"fmt"
	"io"
	"os"
	"strings"
	"time"

	"github.com/spf13/cobra"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/runtime"
	"sigs.k8s.io/yaml"

	vesperv1alpha1 "github.com/eventide-oss/vesper/api/v1alpha1"
)

// createOptions are the flags of `vesperctl create`.
type createOptions struct {
	image          string
	port, replicas int32
	ttl            time.Duration
	env            []string
	// imagePullSecret names the Secret that holds the credentials of a
	// private registry.
	imagePullSecret string
	// file is the path of a YAML file holding the spec, or - for stdin.
	file   string
	dryRun bool
}

// specFlags are the flags that describe the spec; -f replaces them all.
var specFlags = []string{"image", "port", "replicas", "ttl", "env", "image-pull-secret"}

func newCreateCmd(factory clientFactory) *cobra.Command {
	var o createOptions

	cmd := &cobra.Command{
		Use:   "create <name> (--image <image> | -f <file>)",
		Short: "Create a preview environment",
		Long: "Create a preview environment in the current namespace. The operator then\n" +
			"runs it in a namespace of its own; follow it with `vesperctl get`.\n\n" +
			"A preview of one image is described with flags. A preview of several\n" +
			"components, such as a frontend, an API and a database, is described in a\n" +
			"YAML file given with -f: the spec of the preview (components, ttl,\n" +
			"generatedSecrets, imagePullSecret), without apiVersion, kind or metadata. -f - reads it from\n" +
			"stdin. -f cannot be combined with the flags of the spec.\n\n" +
			"vesperctl checks the form of the flags and of the file; the API server\n" +
			"checks their values (port, replicas, ttl, image) and its errors are shown\n" +
			"as they are.\n\n" +
			"A private image is pulled with --image-pull-secret, the name of a Secret\n" +
			"of the namespace of the preview, of type kubernetes.io/dockerconfigjson and\n" +
			"with the label vesper.eventide.dev/image-pull=true. The operator copies it\n" +
			"into the preview; vesperctl never reads it.",
		Example: "  vesperctl create pr-42 --image ghcr.io/acme/app:pr-42\n" +
			"  vesperctl create pr-42 --image ghcr.io/acme/app:pr-42 --port 3000 --ttl 48h --env LOG_LEVEL=debug\n" +
			"  vesperctl create pr-42 --image ghcr.io/acme/private:pr-42 --image-pull-secret registry-acme\n" +
			"  vesperctl create pr-42 -f stack.yaml\n" +
			"  vesperctl create pr-42 --image ghcr.io/acme/app:pr-42 --dry-run > preview.yaml",
		Args: nameArg,
		RunE: func(cmd *cobra.Command, args []string) error {
			return runCreate(cmd, factory, args[0], o)
		},
	}
	f := cmd.Flags()
	f.StringVar(&o.image, "image", "",
		"container image to run, pinned with a tag other than latest or a digest (required)")
	f.Int32Var(&o.port, "port", 0, "port the application listens on (default 8080, set by the API server)")
	f.Int32Var(&o.replicas, "replicas", 0, "number of pods to run (default 1, set by the API server)")
	f.DurationVar(&o.ttl, "ttl", 0, "time to live, such as 2h or 90m, from the creation (default 24h)")
	f.StringArrayVar(&o.env, "env", nil, "environment variable of the application, as KEY=VALUE (repeatable)")
	f.StringVar(&o.imagePullSecret, "image-pull-secret", "",
		"Secret of the namespace that holds the credentials of a private registry")
	f.StringVarP(&o.file, "file", "f", "",
		"YAML file holding the spec of the preview, such as its components, or - for stdin")
	f.BoolVar(&o.dryRun, "dry-run", false, "print the preview environment as YAML instead of creating it")
	return cmd
}

func runCreate(cmd *cobra.Command, factory clientFactory, name string, o createOptions) error {
	namespace, err := factory.Namespace()
	if err != nil {
		return err
	}
	obj, err := newPreviewObject(cmd, namespace, name, o)
	if err != nil {
		return err
	}
	if o.dryRun {
		out, err := yaml.Marshal(obj.Object)
		if err != nil {
			return err
		}
		_, err = cmd.OutOrStdout().Write(out)
		return err
	}

	client, err := factory.DynamicClient()
	if err != nil {
		return err
	}
	_, err = client.Resource(previewEnvironmentGVR).Namespace(namespace).
		Create(cmd.Context(), obj, metav1.CreateOptions{})
	if err != nil {
		return createError(err, namespace, name)
	}
	_, err = fmt.Fprintf(cmd.OutOrStdout(),
		"preview environment %q created in namespace %q\nFollow it with: vesperctl get %s -n %s\n",
		name, namespace, name, namespace)
	return err
}

// newPreviewObject builds the PreviewEnvironment the flags describe. It
// checks their form only; the API server checks their values. Flags that
// were not given stay unset, so that the API server applies its defaults.
func newPreviewObject(cmd *cobra.Command, namespace, name string, o createOptions) (*unstructured.Unstructured, error) {
	var spec vesperv1alpha1.PreviewEnvironmentSpec
	var err error
	if cmd.Flags().Changed("file") {
		spec, err = specFromFile(cmd, o.file)
	} else {
		spec, err = specFromFlags(cmd, o)
	}
	if err != nil {
		return nil, err
	}

	preview := &vesperv1alpha1.PreviewEnvironment{
		TypeMeta:   metav1.TypeMeta{APIVersion: vesperv1alpha1.GroupVersion.String(), Kind: "PreviewEnvironment"},
		ObjectMeta: metav1.ObjectMeta{Namespace: namespace, Name: name},
		Spec:       spec,
	}
	content, err := runtime.DefaultUnstructuredConverter.ToUnstructured(preview)
	if err != nil {
		return nil, err
	}
	return &unstructured.Unstructured{Object: content}, nil
}

// specFromFile reads the spec from the YAML file path, or from stdin for -.
// The decoding is strict: an unknown field, such as a misspelled one, is an
// error rather than silently dropped. The values are checked by the API
// server.
func specFromFile(cmd *cobra.Command, path string) (vesperv1alpha1.PreviewEnvironmentSpec, error) {
	var spec vesperv1alpha1.PreviewEnvironmentSpec
	for _, name := range specFlags {
		if cmd.Flags().Changed(name) {
			return spec, &usageError{fmt.Errorf("-f cannot be combined with --%s: "+
				"describe the whole spec in the file", name)}
		}
	}
	if path == "" {
		return spec, &usageError{errors.New("-f needs a file name, or - for stdin")}
	}

	var data []byte
	var err error
	if path == "-" {
		path = "stdin"
		data, err = io.ReadAll(cmd.InOrStdin())
	} else {
		data, err = os.ReadFile(path) //nolint:gosec // the path is the file the user names with -f
	}
	if err != nil {
		return spec, fmt.Errorf("read the spec: %w", err)
	}
	if strings.TrimSpace(string(data)) == "" {
		return spec, &invalidError{fmt.Errorf("%s is empty: it must hold the spec of the preview", path)}
	}
	if err := yaml.UnmarshalStrict(data, &spec); err != nil {
		hint := ""
		if strings.Contains(err.Error(), `"apiVersion"`) || strings.Contains(err.Error(), `"spec"`) {
			hint = " (the file holds only the spec: the name comes from the command line)"
		}
		return spec, &invalidError{fmt.Errorf("%s is not a valid spec%s: %s", path, hint, yamlCause(err))}
	}
	return spec, nil
}

// yamlCause drops the prefixes the YAML library adds to the error, which
// name its internal steps rather than the mistake in the file.
func yamlCause(err error) string {
	msg := err.Error()
	for _, prefix := range []string{"error unmarshaling JSON: ", "while decoding JSON: ", "json: "} {
		msg = strings.TrimPrefix(msg, prefix)
	}
	return msg
}

// specFromFlags builds the spec of a preview of one image from the flags.
func specFromFlags(cmd *cobra.Command, o createOptions) (vesperv1alpha1.PreviewEnvironmentSpec, error) {
	flags := cmd.Flags()
	if o.image == "" {
		return vesperv1alpha1.PreviewEnvironmentSpec{},
			&usageError{errors.New("--image is required, or -f with a file for a preview of several components")}
	}
	spec := vesperv1alpha1.PreviewEnvironmentSpec{Image: o.image}
	// 0 would be dropped from the object and replaced by the default: refuse
	// it rather than ignore it.
	if flags.Changed("port") {
		if o.port <= 0 {
			return spec, &usageError{fmt.Errorf("--port must be a positive number, got %d", o.port)}
		}
		spec.Port = o.port
	}
	if flags.Changed("replicas") {
		if o.replicas <= 0 {
			return spec, &usageError{fmt.Errorf("--replicas must be a positive number, got %d", o.replicas)}
		}
		spec.Replicas = o.replicas
	}
	if flags.Changed("ttl") {
		spec.TTL = &metav1.Duration{Duration: o.ttl}
	}
	if flags.Changed("image-pull-secret") {
		if o.imagePullSecret == "" {
			return spec, &usageError{errors.New("--image-pull-secret needs the name of a Secret")}
		}
		spec.ImagePullSecret = o.imagePullSecret
	}
	for _, kv := range o.env {
		key, value, ok := strings.Cut(kv, "=")
		if !ok || key == "" {
			return spec, &usageError{fmt.Errorf("--env must be KEY=VALUE, got %q", kv)}
		}
		spec.Env = append(spec.Env, vesperv1alpha1.EnvVar{Name: key, Value: value})
	}
	return spec, nil
}

// createError explains the errors a user can act on.
func createError(err error, namespace, name string) error {
	var status apierrors.APIStatus
	errors.As(err, &status)
	switch {
	case apierrors.IsAlreadyExists(err):
		return fmt.Errorf("preview environment %q already exists in namespace %q: delete it first, "+
			"or choose another name", name, namespace)
	case apierrors.IsInvalid(err) && status != nil:
		return &invalidError{fmt.Errorf("the API server rejected the preview environment: %s",
			invalidCauses(status.Status()))}
	case apierrors.IsNotFound(err) && status != nil:
		// A missing namespace and a missing CRD both answer 404.
		if details := status.Status().Details; details != nil && details.Kind == "namespaces" {
			return fmt.Errorf("namespace %q not found: create it, or choose another with --namespace", namespace)
		}
		return errCRDNotInstalled
	}
	return apiError(err, fmt.Sprintf("create preview environment %q in namespace %q", name, namespace))
}

// invalidCauses lists the field errors of a 422 answer, or its message when
// it has none.
func invalidCauses(s metav1.Status) string {
	if s.Details == nil || len(s.Details.Causes) == 0 {
		return s.Message
	}
	causes := make([]string, 0, len(s.Details.Causes))
	for _, c := range s.Details.Causes {
		if c.Field == "" || strings.HasPrefix(c.Message, c.Field) {
			causes = append(causes, c.Message)
			continue
		}
		causes = append(causes, c.Field+": "+c.Message)
	}
	return strings.Join(causes, "; ")
}
