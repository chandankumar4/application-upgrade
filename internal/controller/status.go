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

	"k8s.io/apimachinery/pkg/api/meta"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"

	jobsv1alpha1 "job.example.com/job-upgrade-operator/api/v1alpha1"
)

func (r *ApplicationUpgradeReconciler) updateStatus(
	ctx context.Context,
	upgrade *jobsv1alpha1.ApplicationUpgrade,
	phase jobsv1alpha1.UpgradePhase,
	status metav1.ConditionStatus,
	conditionType jobsv1alpha1.ConditionType,
	reason, message string,
) error {

	if upgrade.Status.StartTime.IsZero() {
		upgrade.Status.StartTime = metav1.Now()
	}

	upgrade.Status.Phase = phase
	upgrade.Status.ObservedGeneration = upgrade.Generation

	if phase == jobsv1alpha1.PhaseCompleted || phase == jobsv1alpha1.PhaseFailed {
		now := metav1.Now()
		upgrade.Status.CompletionTime = &now
	}
	r.updateComponentCondition(upgrade, status, conditionType, reason, message)

	return r.Status().Update(ctx, upgrade)
}

func (r *ApplicationUpgradeReconciler) updateComponentCondition(upgrade *jobsv1alpha1.ApplicationUpgrade, status metav1.ConditionStatus, conditionType jobsv1alpha1.ConditionType, reason, message string) {
	meta.SetStatusCondition(&upgrade.Status.Conditions, metav1.Condition{
		Type:    string(conditionType),
		Status:  status,
		Reason:  reason,
		Message: message,
	})
}
