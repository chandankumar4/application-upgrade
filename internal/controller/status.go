package controller

import (
	"context"

	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"

	jobsv1alpha1 "job.example.com/job-upgrade-operator/api/v1alpha1"
)

func (r *ApplicationUpgradeReconciler) updateStatus(ctx context.Context, upgrade *jobsv1alpha1.ApplicationUpgrade,
	phase jobsv1alpha1.UpgradePhase) error {

	if upgrade.Status.StartTime.IsZero() {
		upgrade.Status.StartTime = metav1.Now()
	}

	upgrade.Status.Phase = phase
	upgrade.Status.ObservedGeneration = upgrade.Generation

	if phase == jobsv1alpha1.PhaseCompleted || phase == jobsv1alpha1.PhaseFailed {
		now := metav1.Now()
		upgrade.Status.CompletionTime = &now
	}

	return r.Status().Update(ctx, upgrade)
}
