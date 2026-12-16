package common

import (
	"context"
	"fmt"

	"github.com/openshift/library-go/pkg/operator/resource/resourcemerge"
	storagev1 "k8s.io/api/storage/v1"
	"k8s.io/apimachinery/pkg/api/equality"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	storageclientv1 "k8s.io/client-go/kubernetes/typed/storage/v1"
)

// ApplyStorageClass applies the given StorageClass to the cluster if it does not already exist or is different
// Returns the StorageClass as it exists in the cluster, whether it was created or updated, and any error that occurred.
func ApplyStorageClass(ctx context.Context, client storageclientv1.StorageClassesGetter, required *storagev1.StorageClass) (*storagev1.StorageClass, bool, error) {
	existing, err := client.StorageClasses().Get(ctx, required.Name, metav1.GetOptions{})
	if apierrors.IsNotFound(err) {
		actual, err := client.StorageClasses().Create(ctx, required, metav1.CreateOptions{})
		return actual, true, err
	}
	if err != nil {
		return nil, false, err
	}

	// refuse to adopt a StorageClass not created by LSO (no owner labels); otherwise a CR
	// could claim (and later delete) pre-existing cluster-scoped StorageClasses.
	// Sharing between LSO-owned CRs with the same SC name is still allowed.
	if !hasOwnerLabels(existing.Labels) {
		return nil, false, fmt.Errorf("storageclass %q already exists and was not created by the local-storage-operator", required.Name)
	}

	changed := false
	resourcemerge.EnsureObjectMeta(&changed, &existing.ObjectMeta, required.ObjectMeta)

	if !equality.Semantic.DeepEqual(required.MountOptions, existing.MountOptions) {
		changed = true
		existing.MountOptions = required.MountOptions
	}

	if !equality.Semantic.DeepEqual(existing.AllowedTopologies, required.AllowedTopologies) {
		changed = true
		existing.AllowedTopologies = required.AllowedTopologies
	}

	if !changed {
		return existing, false, nil
	}
	actual, err := client.StorageClasses().Update(ctx, existing, metav1.UpdateOptions{})
	return actual, true, err
}

// hasOwnerLabels reports whether the labels mark an LSO-created object. The kind label is not
// required: StorageClasses created by releases before it was introduced only have name and namespace.
func hasOwnerLabels(l map[string]string) bool {
	for _, k := range []string{OwnerNamespaceLabel, OwnerNameLabel} {
		if l[k] == "" {
			return false
		}
	}
	return true
}
