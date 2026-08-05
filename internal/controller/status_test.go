package controller

import (
	"context"
	"testing"

	"k8s.io/apimachinery/pkg/api/meta"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/runtime"
	"sigs.k8s.io/controller-runtime/pkg/client/fake"

	jobsv1alpha1 "job.example.com/job-upgrade-operator/api/v1alpha1"
)

func TestUpdateStatusSetsPhaseConditionAndTimestamps(t *testing.T) {
	scheme := runtime.NewScheme()
	if err := jobsv1alpha1.AddToScheme(scheme); err != nil {
		t.Fatalf("failed to add scheme: %v", err)
	}

	upgrade := &jobsv1alpha1.ApplicationUpgrade{
		ObjectMeta: metav1.ObjectMeta{
			Name:       "demo",
			Namespace:  "default",
			Generation: 3,
		},
	}

	client := fake.NewClientBuilder().
		WithScheme(scheme).
		WithStatusSubresource(upgrade).
		WithObjects(upgrade).
		Build()

	reconciler := &ApplicationUpgradeReconciler{Client: client, Scheme: scheme}

	err := reconciler.updateStatus(
		context.Background(),
		upgrade,
		jobsv1alpha1.PhaseCompleted,
		metav1.ConditionTrue,
		jobsv1alpha1.ConditionTypeProgressing,
		"UpgradeCompleted",
		"Upgrade finished successfully",
	)
	if err != nil {
		t.Fatalf("updateStatus returned error: %v", err)
	}

	if upgrade.Status.Phase != jobsv1alpha1.PhaseCompleted {
		t.Fatalf("expected phase %q, got %q", jobsv1alpha1.PhaseCompleted, upgrade.Status.Phase)
	}

	if upgrade.Status.ObservedGeneration != upgrade.Generation {
		t.Fatalf("expected observed generation %d, got %d", upgrade.Generation, upgrade.Status.ObservedGeneration)
	}

	if upgrade.Status.StartTime.IsZero() {
		t.Fatal("expected start time to be set")
	}

	if upgrade.Status.CompletionTime == nil || upgrade.Status.CompletionTime.IsZero() {
		t.Fatal("expected completion time to be set")
	}

	condition := meta.FindStatusCondition(upgrade.Status.Conditions, string(jobsv1alpha1.ConditionTypeProgressing))
	if condition == nil {
		t.Fatal("expected status condition to be present")
	}

	if condition.Status != metav1.ConditionTrue {
		t.Fatalf("expected condition status %q, got %q", metav1.ConditionTrue, condition.Status)
	}

	if condition.Reason != "UpgradeCompleted" {
		t.Fatalf("expected condition reason %q, got %q", "UpgradeCompleted", condition.Reason)
	}

	if condition.Message != "Upgrade finished successfully" {
		t.Fatalf("expected condition message %q, got %q", "Upgrade finished successfully", condition.Message)
	}
}

func TestUpdateComponentCondition(t *testing.T) {
	scheme := runtime.NewScheme()
	if err := jobsv1alpha1.AddToScheme(scheme); err != nil {
		t.Fatalf("failed to add scheme: %v", err)
	}

	reconciler := &ApplicationUpgradeReconciler{Scheme: scheme}
	upgrade := &jobsv1alpha1.ApplicationUpgrade{}

	reconciler.updateComponentCondition(upgrade, metav1.ConditionFalse, jobsv1alpha1.ConditionTypeWorkerReady, "WorkerNotReady", "worker not ready")
	condition := meta.FindStatusCondition(upgrade.Status.Conditions, string(jobsv1alpha1.ConditionTypeWorkerReady))
	if condition == nil {
		t.Fatal("expected status condition to be created")
	}

	reconciler.updateComponentCondition(upgrade, metav1.ConditionTrue, jobsv1alpha1.ConditionTypeWorkerReady, "WorkerReady", "worker ready")
	updatedCondition := meta.FindStatusCondition(upgrade.Status.Conditions, string(jobsv1alpha1.ConditionTypeWorkerReady))
	if updatedCondition == nil {
		t.Fatal("expected status condition to be present after update")
	}

	if updatedCondition.Status != metav1.ConditionTrue {
		t.Fatalf("expected updated condition status %q, got %q", metav1.ConditionTrue, updatedCondition.Status)
	}

	if updatedCondition.Reason != "WorkerReady" {
		t.Fatalf("expected updated condition reason %q, got %q", "WorkerReady", updatedCondition.Reason)
	}
}
