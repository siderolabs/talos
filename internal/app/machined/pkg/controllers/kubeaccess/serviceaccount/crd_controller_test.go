// This Source Code Form is subject to the terms of the Mozilla Public
// License, v. 2.0. If a copy of the MPL was not distributed with this
// file, You can obtain one at http://mozilla.org/MPL/2.0/.

package serviceaccount_test

import (
	"bytes"
	"context"
	"sync/atomic"
	"testing"
	"time"

	"github.com/siderolabs/crypto/x509"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.uber.org/zap/zaptest"
	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/apimachinery/pkg/runtime/schema"
	"k8s.io/apimachinery/pkg/types"
	dynamicfake "k8s.io/client-go/dynamic/fake"
	kubefake "k8s.io/client-go/kubernetes/fake"
	k8stesting "k8s.io/client-go/testing"

	"github.com/siderolabs/talos/internal/app/machined/pkg/controllers/kubeaccess/serviceaccount"
	clientconfig "github.com/siderolabs/talos/pkg/machinery/client/config"
	"github.com/siderolabs/talos/pkg/machinery/constants"
)

const (
	testNamespace = "tenant"
	testName      = "tenant-talos"
)

var talosSAGVR = schema.GroupVersionResource{
	Group:    constants.ServiceAccountResourceGroup,
	Version:  constants.ServiceAccountResourceVersion,
	Resource: constants.ServiceAccountResourcePlural,
}

type testEnv struct {
	kubeClient *kubefake.Clientset
}

func setup(t *testing.T, kubeReactors ...k8stesting.ReactionFunc) *testEnv {
	t.Helper()

	ca, err := x509.NewSelfSignedCertificateAuthority(x509.ECDSA(true), x509.NotAfter(time.Now().Add(time.Hour*24)))
	require.NoError(t, err)

	talosCA := x509.NewCertificateAndKeyFromCertificateAuthority(ca)

	talosSA := &unstructured.Unstructured{}
	talosSA.SetAPIVersion(talosSAGVR.GroupVersion().String())
	talosSA.SetKind(constants.ServiceAccountResourceKind)
	talosSA.SetNamespace(testNamespace)
	talosSA.SetName(testName)
	talosSA.SetUID(types.UID("4e5b6c1a-1d0e-4d3c-9b8a-2f6e7d8c9b0a"))
	require.NoError(t, unstructured.SetNestedStringSlice(talosSA.Object, []string{"os:reader"}, "spec", "roles"))

	dynClient := dynamicfake.NewSimpleDynamicClientWithCustomListKinds(
		runtime.NewScheme(),
		map[schema.GroupVersionResource]string{talosSAGVR: constants.ServiceAccountResourceKind + "List"},
		talosSA,
	)

	kubeClient := kubefake.NewClientset()

	for _, reactor := range kubeReactors {
		kubeClient.PrependReactor("*", "*", reactor)
	}

	ctrl, err := serviceaccount.NewCRDControllerWithClients(
		talosCA,
		kubeClient,
		dynClient,
		[]string{testNamespace},
		[]string{"os:reader"},
		zaptest.NewLogger(t),
	)
	require.NoError(t, err)

	ctx, cancel := context.WithCancel(t.Context())
	errCh := make(chan error, 1)

	go func() {
		errCh <- ctrl.Run(ctx, 1)
	}()

	t.Cleanup(func() {
		cancel()

		require.NoError(t, <-errCh)
	})

	return &testEnv{
		kubeClient: kubeClient,
	}
}

// assertValidSecret waits for the controller to (re)generate the secret with a valid talosconfig.
func (env *testEnv) assertValidSecret(t *testing.T) {
	t.Helper()

	assert.EventuallyWithT(t, func(collect *assert.CollectT) {
		secret, err := env.kubeClient.CoreV1().Secrets(testNamespace).Get(t.Context(), testName, metav1.GetOptions{})
		if !assert.NoError(collect, err) {
			return
		}

		cfg, err := clientconfig.ReadFrom(bytes.NewReader(secret.Data[constants.TalosconfigFilename]))
		if !assert.NoError(collect, err) {
			return
		}

		talosconfigCtx := cfg.Contexts[cfg.Context]
		if !assert.NotNil(collect, talosconfigCtx) {
			return
		}

		assert.NotEmpty(collect, talosconfigCtx.Crt)
		assert.NotEmpty(collect, talosconfigCtx.Key)
	}, 10*time.Second, 10*time.Millisecond)
}

// TestTamperedSecret verifies that the controller regenerates a secret tampered with by a Kubernetes user (and doesn't panic).
func TestTamperedSecret(t *testing.T) {
	t.Parallel()

	for _, test := range []struct {
		name   string
		tamper func(*corev1.Secret)
	}{
		{
			name: "missing context",
			tamper: func(secret *corev1.Secret) {
				secret.Data = map[string][]byte{constants.TalosconfigFilename: []byte("context: x\n")}
			},
		},
		{
			name: "invalid talosconfig",
			tamper: func(secret *corev1.Secret) {
				secret.Data = map[string][]byte{constants.TalosconfigFilename: []byte("{")}
			},
		},
		{
			name: "no data",
			tamper: func(secret *corev1.Secret) {
				secret.Data = nil
			},
		},
	} {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()

			env := setup(t)

			env.assertValidSecret(t)

			secret, err := env.kubeClient.CoreV1().Secrets(testNamespace).Get(t.Context(), testName, metav1.GetOptions{})
			require.NoError(t, err)

			test.tamper(secret)
			secret.ResourceVersion = "tampered"

			_, err = env.kubeClient.CoreV1().Secrets(testNamespace).Update(t.Context(), secret, metav1.UpdateOptions{})
			require.NoError(t, err)

			env.assertValidSecret(t)
		})
	}
}

// TestSyncPanic verifies that a panic while syncing a service account is retried instead of crashing the process.
func TestSyncPanic(t *testing.T) {
	t.Parallel()

	var panicked atomic.Bool

	env := setup(t, func(action k8stesting.Action) (bool, runtime.Object, error) {
		if action.GetVerb() == "create" && action.GetResource().Resource == "secrets" && panicked.CompareAndSwap(false, true) {
			panic("injected panic")
		}

		return false, nil, nil
	})

	env.assertValidSecret(t)

	assert.True(t, panicked.Load())
}
