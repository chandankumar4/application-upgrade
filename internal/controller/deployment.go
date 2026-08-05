/*
Copyright 2026.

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

package controller

import (
	"context"
	"strings"

	appsv1 "k8s.io/api/apps/v1"
	corev1 "k8s.io/api/core/v1"
	"k8s.io/apimachinery/pkg/api/errors"
	"k8s.io/client-go/util/retry"
	"sigs.k8s.io/controller-runtime/pkg/client"

	jobsv1alpha1 "job.example.com/job-upgrade-operator/api/v1alpha1"
)

// setAnnotationUpgradeState records the current rollout phase on the deployment for visibility and debugging.
func setAnnotationUpgradeState(deployment *appsv1.Deployment, state string) {
	if deployment.Annotations == nil {
		deployment.Annotations = map[string]string{}
	}
	deployment.Annotations[jobsv1alpha1.DeploymentAnnotationUpgradeState] = state
}

// deploymentReady checks whether the deployment has successfully rolled out and is healthy.
func deploymentReady(d *appsv1.Deployment) (bool, error) {
	for _, cond := range d.Status.Conditions {
		if cond.Type == appsv1.DeploymentProgressing && cond.Reason == "ProgressDeadlineExceeded" {
			return false, errors.NewTimeoutError("Deployment progress deadline exceeded", 0)
		}
		if cond.Type == appsv1.DeploymentAvailable && cond.Status != corev1.ConditionTrue {
			return false, nil
		}
	}
	if d.Generation != d.Status.ObservedGeneration {
		return false, nil
	}
	if d.Status.UpdatedReplicas != *d.Spec.Replicas {
		return false, nil
	}
	if d.Status.ReadyReplicas != *d.Spec.Replicas {
		return false, nil
	}
	if d.Status.AvailableReplicas != *d.Spec.Replicas {
		return false, nil
	}
	if d.Status.UnavailableReplicas != 0 {
		return false, nil
	}
	return true, nil
}

// updateDeployment updates the deployment with the new target version and records the current rollout phase in the annotations.
// It will only update the annotation if the targetVersion is empty, allowing for a rollback or other state changes without changing the version.
func (r *ApplicationUpgradeReconciler) updateDeployment(ctx context.Context, name, namespace, targetVersion, annotation string) error {
	return retry.RetryOnConflict(retry.DefaultRetry, func() error {
		deployment := &appsv1.Deployment{}
		err := r.Get(ctx, client.ObjectKey{Name: name, Namespace: namespace}, deployment)
		if err != nil {
			return err
		}
		setAnnotationUpgradeState(deployment, annotation)

		// Update the deployment only if the targetVersion is not empty
		if targetVersion != "" {
			// Update deployment labels
			if deployment.Labels != nil {
				deployment.Labels[jobsv1alpha1.DeploymentLabelUpgradeVersion] = targetVersion
			}
			// Update pod template labels
			if deployment.Spec.Template.Labels != nil {
				deployment.Spec.Template.Labels[jobsv1alpha1.DeploymentLabelUpgradeVersion] = targetVersion
			}
			container := &deployment.Spec.Template.Spec.Containers[0]
			// Update image tag
			imageParts := strings.Split(container.Image, ":")
			container.Image = imageParts[0] + ":" + targetVersion

			// Update APP_VERSION env
			for j := range container.Env {
				if container.Env[j].Name == "APP_VERSION" {
					container.Env[j].Value = targetVersion
					break
				}
			}
		}

		return r.Update(ctx, deployment)
	})
}
