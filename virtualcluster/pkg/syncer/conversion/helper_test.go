/*
Copyright 2021 The Kubernetes Authors.
Copyright 2026 The Myriplane Authors.

This product is based on cluster-api-provider-nested, originally developed by
The Kubernetes Authors (https://github.com/kubernetes-sigs/cluster-api-provider-nested),
the last version that was distributed under the Apache License, Version 2.0.

Licensed under the Apache License, Version 2.0 (the "License");
you may not use this file except in compliance with the License.
You may obtain a copy of the License at

    http://www.apache.org/licenses/LICENSE-2.0

Unless required by applicable law or agreed to in writing, software
distributed under the License is distributed on an "AS IS" BASIS,
WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
See the License for the specific language governing permissions and
limitations under the License.
*/

package conversion

import (
	"testing"

	"github.com/myriplane/cluster-api-provider-nested/virtualcluster/pkg/apis/tenancy/v1alpha1"
	"github.com/myriplane/cluster-api-provider-nested/virtualcluster/pkg/syncer/constants"
	"github.com/myriplane/cluster-api-provider-nested/virtualcluster/pkg/syncer/util/featuregate"
	v1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
)

func TestToClusterKey(t *testing.T) {
	for _, tt := range []struct {
		name        string
		vc          *v1alpha1.VirtualCluster
		expectedKey string
	}{
		{
			name: "normal vc",
			vc: &v1alpha1.VirtualCluster{
				ObjectMeta: metav1.ObjectMeta{
					Name:      "name",
					Namespace: "ns",
					UID:       "d64ea0c0-91f8-46f5-8643-c0cab32ab0cd",
				},
			},
			expectedKey: "ns-fd1b34-name",
		},
	} {
		t.Run(tt.name, func(tc *testing.T) {
			key := ToClusterKey(tt.vc)
			if key != tt.expectedKey {
				tc.Errorf("expected key %s, got %s", tt.expectedKey, key)
			}
		})
	}
}

func TestApplyTenantLabels(t *testing.T) {
	cm := &v1.ConfigMap{
		ObjectMeta: metav1.ObjectMeta{
			Name:      "cm",
			Namespace: "default",
			Labels: map[string]string{
				"keep": "me",
			},
		},
	}

	vc := &v1alpha1.VirtualCluster{
		ObjectMeta: metav1.ObjectMeta{
			Name:      "vc",
			Namespace: "ns",
		},
		Spec: v1alpha1.VirtualClusterSpec{
			TenantName: "tenant-a",
		},
	}

	applyTenantLabels(cm, vc)

	if cm.Labels["keep"] != "me" {
		t.Fatalf("expected existing labels to be preserved")
	}
	if cm.Labels[constants.LabelTenantName] != "tenant-a" {
		t.Fatalf("expected %s to be %q, got %q", constants.LabelTenantName, "tenant-a", cm.Labels[constants.LabelTenantName])
	}

	// Historical behavior: if tenant name is empty, do not set the label.
	vc.Spec.TenantName = ""
	delete(cm.Labels, constants.LabelTenantName)
	applyTenantLabels(cm, vc)
	if _, ok := cm.Labels[constants.LabelTenantName]; ok {
		t.Fatalf("expected %s to be unset when tenantName is empty", constants.LabelTenantName)
	}
}

func TestIsControlPlaneService(t *testing.T) {
	type args struct {
		service *v1.Service
		cluster string
	}
	tests := []struct {
		name           string
		args           args
		featureEnabled bool
		want           bool
	}{
		{
			"TestDefaultKubernetesService",
			args{
				&v1.Service{ObjectMeta: metav1.ObjectMeta{Namespace: "test-default", Name: "kubernetes"}},
				"test",
			},
			false,
			true,
		},
		{
			"TestDefaultNginxService",
			args{
				&v1.Service{ObjectMeta: metav1.ObjectMeta{Namespace: "test-default", Name: "nginx"}},
				"test",
			},
			false,
			false,
		},
		{
			"TestClusterAPIServiceSVC",
			args{
				&v1.Service{ObjectMeta: metav1.ObjectMeta{Namespace: "test", Name: "apiserver-svc"}},
				"test",
			},
			true,
			true,
		},
		{
			"TestDefaultNginx",
			args{
				&v1.Service{ObjectMeta: metav1.ObjectMeta{Namespace: "test", Name: "nginx"}},
				"test",
			},
			true,
			false,
		},
	}
	for _, tt := range tests {
		// Flip feature gate on and off
		gates := map[string]bool{featuregate.SuperClusterServiceNetwork: tt.featureEnabled}
		featuregate.DefaultFeatureGate, _ = featuregate.NewFeatureGate(gates)

		t.Run(tt.name, func(t *testing.T) {
			if got := IsControlPlaneService(tt.args.service, tt.args.cluster); got != tt.want {
				t.Errorf("IsControlPlaneService() = %v, want %v", got, tt.want)
			}
		})
	}
}
