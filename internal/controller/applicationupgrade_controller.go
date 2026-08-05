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
	"time"

	appsv1 "k8s.io/api/apps/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/runtime"
	ctrl "sigs.k8s.io/controller-runtime"
	"sigs.k8s.io/controller-runtime/pkg/client"
	logf "sigs.k8s.io/controller-runtime/pkg/log"

	jobsv1alpha1 "job.example.com/job-upgrade-operator/api/v1alpha1"
)

// ApplicationUpgradeReconciler reconciles a ApplicationUpgrade object
type ApplicationUpgradeReconciler struct {
	client.Client
	Scheme *runtime.Scheme
}

// +kubebuilder:rbac:groups=*,resources=*,verbs=*

// Reconcile is part of the main kubernetes reconciliation loop which aims to
// move the current state of the cluster closer to the desired state.
func (r *ApplicationUpgradeReconciler) Reconcile(ctx context.Context, req ctrl.Request) (ctrl.Result, error) {
	log := logf.FromContext(ctx)
	log.Info("Reconciling ApplicationUpgrade", "name", req.Name, "namespace", req.Namespace)

	// fetch applicationUpgrade instance
	applicationUpgrade := &jobsv1alpha1.ApplicationUpgrade{}
	if err := r.Get(ctx, req.NamespacedName, applicationUpgrade); err != nil {
		log.Info("Failed to fetch ApplicationUpgrade", "name", req.Name, "namespace", req.Namespace, "error", err)
		return ctrl.Result{}, client.IgnoreNotFound(err)
	}

	// The reconcile loop uses a simple state machine:
	// 1. A finished or failed upgrade is left alone once the latest generation has already been observed.
	// 2. A new generation triggers a fresh upgrade sequence when the previous one is complete or has not started yet.
	// 3. An in-progress upgrade continues from its current phase until it reaches completion or failure.
	latestGenerationProcessed := applicationUpgrade.Generation == applicationUpgrade.Status.ObservedGeneration
	upgradeFinished := applicationUpgrade.Status.Phase == jobsv1alpha1.PhaseCompleted ||
		applicationUpgrade.Status.Phase == jobsv1alpha1.PhaseFailed
	switch {
	case latestGenerationProcessed && upgradeFinished:
		// if the latest generation has been processed and the upgrade has finished, we don't need to do anything
		log.Info("Upgrade has already been processed and finished, no further action required", "name", applicationUpgrade.Name)
		return ctrl.Result{}, nil

	case !latestGenerationProcessed && (upgradeFinished || applicationUpgrade.Status.Phase == ""):
		// Start processing the new generation.
		return ctrl.Result{}, r.updateStatus(ctx, applicationUpgrade, jobsv1alpha1.PhasePending, metav1.ConditionTrue, jobsv1alpha1.ConditionTypeProgressing, "UpgradeStarted", "Starting upgrade process")
	}

	// Move through the upgrade phases in order: worker rollout, API rollout, and final completion.
	switch applicationUpgrade.Status.Phase {
	case jobsv1alpha1.PhasePending:
		log.Info("Upgrade is pending, starting upgrade process", "name", applicationUpgrade.Name)
		return r.reconcileWorkers(ctx, applicationUpgrade)

	case jobsv1alpha1.PhaseUpgradingWorkers:
		log.Info("Waiting for worker deployment rollout to complete", "name", applicationUpgrade.Name)
		return r.WaitForWorkers(ctx, applicationUpgrade)

	case jobsv1alpha1.PhaseUpgradingAPI:
		log.Info("Upgrading API deployment", "name", applicationUpgrade.Name)
		return r.reconcileAPI(ctx, applicationUpgrade)

	case jobsv1alpha1.PhaseWaitingForAPIReady:
		log.Info("Waiting for API deployment rollout to complete", "name", applicationUpgrade.Name)
		return r.WaitForAPI(ctx, applicationUpgrade)

	case jobsv1alpha1.PhaseCompleted:
		log.Info("Upgrade completed successfully", "name", applicationUpgrade.Name)
		return ctrl.Result{}, nil

	case jobsv1alpha1.PhaseFailed:
		log.Info("Upgrade is in failed phase", "name", applicationUpgrade.Name)
		return ctrl.Result{}, nil
	}

	return ctrl.Result{}, nil
}

// reconcileWorkers handles the worker deployment upgrade phase, ensuring that the worker deployment is updated to the target version and monitoring its rollout status.
// It updates the ApplicationUpgrade status to reflect the current phase and readiness of the worker deployment.
func (r *ApplicationUpgradeReconciler) reconcileWorkers(ctx context.Context, upgrade *jobsv1alpha1.ApplicationUpgrade) (ctrl.Result, error) {
	log := logf.FromContext(ctx)
	log.Info("Reconciling worker deployment", "name", upgrade.Name, "worker", upgrade.Spec.WorkerRef.Name, "namespace", upgrade.Spec.WorkerRef.Namespace)

	// Apply the worker-side upgrade first so the new image is rolled out before the API is touched.
	if err := r.updateDeployment(ctx, upgrade.Spec.WorkerRef.Name, upgrade.Spec.WorkerRef.Namespace, upgrade.Spec.WorkerRef.Version, jobsv1alpha1.DeploymentAnnotationUpgradeStateUpgrading); err != nil {
		return ctrl.Result{}, err
	}

	log.Info("Transitioning upgrade phase to worker rollout", "name", upgrade.Name)
	if err := r.updateStatus(ctx, upgrade, jobsv1alpha1.PhaseUpgradingWorkers, metav1.ConditionFalse, jobsv1alpha1.ConditionTypeWorkerReady, "WorkersUpgradeStarted", "Starting worker upgrade process"); err != nil {
		return ctrl.Result{}, err
	}

	return ctrl.Result{RequeueAfter: 5 * time.Second}, nil
}

// WaitForWorkers monitors the rollout status of the worker deployment, checking if it has successfully rolled out and is healthy.
// It updates the ApplicationUpgrade status accordingly, marking the worker deployment as complete or failed based on its readiness.
func (r *ApplicationUpgradeReconciler) WaitForWorkers(ctx context.Context, upgrade *jobsv1alpha1.ApplicationUpgrade) (ctrl.Result, error) {
	log := logf.FromContext(ctx)
	log.Info("Checking worker deployment readiness", "name", upgrade.Name, "worker", upgrade.Spec.WorkerRef.Name)

	worker := &appsv1.Deployment{}
	err := r.Get(ctx, client.ObjectKey{Name: upgrade.Spec.WorkerRef.Name, Namespace: upgrade.Spec.WorkerRef.Namespace}, worker)
	if err != nil {
		return ctrl.Result{}, err
	}

	isDeploymentReady, err := deploymentReady(worker)
	if err != nil {
		// Mark the phase as failed if the deployment is not progressing due to a timeout or other error
		log.Error(err, "Worker deployment is not progressing", "name", upgrade.Name, "worker", worker.Name)
		if err := r.updateDeployment(ctx, worker.GetName(), worker.GetNamespace(), "", jobsv1alpha1.DeploymentAnnotationUpgradeStateFailed); err != nil {
			return ctrl.Result{}, err
		}
		return ctrl.Result{}, nil
	}

	if !isDeploymentReady {
		log.Info("Worker deployment is not ready yet", "name", upgrade.Name, "worker", worker.Name)
		return ctrl.Result{RequeueAfter: 5 * time.Second}, nil
	}
	log.Info("Worker deployment is ready, transitioning to API upgrade", "name", upgrade.Name)

	// Mark the worker deployment as complete once the rollout has become healthy.
	if err := r.updateDeployment(ctx, worker.GetName(), worker.GetNamespace(), "", jobsv1alpha1.DeploymentAnnotationUpgradeStateCompleted); err != nil {
		return ctrl.Result{}, err
	}

	return ctrl.Result{}, r.updateStatus(ctx, upgrade, jobsv1alpha1.PhaseUpgradingAPI, metav1.ConditionTrue, jobsv1alpha1.ConditionTypeWorkerReady, "WorkersUpgradeCompleted", "Worker upgrade process completed successfully")
}

// reconcileAPI handles the API deployment upgrade phase, ensuring that the API deployment is updated to the target version and monitoring its rollout status.
// It updates the ApplicationUpgrade status to reflect the current phase and readiness of the API deployment.
func (r *ApplicationUpgradeReconciler) reconcileAPI(ctx context.Context, upgrade *jobsv1alpha1.ApplicationUpgrade) (ctrl.Result, error) {
	log := logf.FromContext(ctx)
	log.Info("Reconciling API deployment", "name", upgrade.Name, "api", upgrade.Spec.APIRef.Name, "namespace", upgrade.Spec.APIRef.Namespace)

	// Start the API upgrade only after the worker rollout has been confirmed.
	if err := r.updateDeployment(ctx, upgrade.Spec.APIRef.Name, upgrade.Spec.APIRef.Namespace, upgrade.Spec.APIRef.Version, jobsv1alpha1.DeploymentAnnotationUpgradeStateUpgrading); err != nil {
		return ctrl.Result{}, err
	}

	log.Info("Transitioning upgrade phase to API rollout", "name", upgrade.Name)
	if err := r.updateStatus(ctx, upgrade, jobsv1alpha1.PhaseWaitingForAPIReady, metav1.ConditionFalse, jobsv1alpha1.ConditionTypeAPIReady, "APIUpgradeStarted", "Starting API upgrade process"); err != nil {
		return ctrl.Result{}, err
	}

	return ctrl.Result{RequeueAfter: 5 * time.Second}, nil
}

// WaitForAPI monitors the rollout status of the API deployment, checking if it has successfully rolled out and is healthy.
// It updates the ApplicationUpgrade status accordingly, marking the API deployment as complete or failed based on its readiness.
func (r *ApplicationUpgradeReconciler) WaitForAPI(ctx context.Context, upgrade *jobsv1alpha1.ApplicationUpgrade) (ctrl.Result, error) {
	log := logf.FromContext(ctx)
	log.Info("Checking API deployment readiness", "name", upgrade.Name, "api", upgrade.Spec.APIRef.Name)

	api := &appsv1.Deployment{}
	err := r.Get(ctx, client.ObjectKey{Name: upgrade.Spec.APIRef.Name, Namespace: upgrade.Spec.APIRef.Namespace}, api)
	if err != nil {
		return ctrl.Result{}, err
	}

	isDeploymentReady, err := deploymentReady(api)
	if err != nil {
		// Update the deployment annotation to indicate that the upgrade has failed due to a timeout
		log.Error(err, "API deployment is not progressing", "name", upgrade.Name, "api", api.Name)
		if err := r.updateStatus(ctx, upgrade, jobsv1alpha1.PhaseFailed, metav1.ConditionFalse, jobsv1alpha1.ConditionTypeAPIReady, "APIUpgradeFailed", "API upgrade process failed"); err != nil {
			return ctrl.Result{}, err
		}
		if err := r.updateDeployment(ctx, api.GetName(), api.GetNamespace(), "", jobsv1alpha1.DeploymentAnnotationUpgradeStateFailed); err != nil {
			return ctrl.Result{}, err
		}
		return ctrl.Result{}, err
	}

	if !isDeploymentReady {
		log.Info("API deployment is not ready yet", "name", upgrade.Name, "api", api.Name)
		return ctrl.Result{RequeueAfter: 5 * time.Second}, nil
	}

	// Mark the API deployment as complete once it reaches the expected healthy state.
	if err := r.updateDeployment(ctx, api.GetName(), api.GetNamespace(), "", jobsv1alpha1.DeploymentAnnotationUpgradeStateCompleted); err != nil {
		return ctrl.Result{}, err
	}

	log.Info("API deployment is ready, completing upgrade", "name", upgrade.Name)
	return ctrl.Result{}, r.updateStatus(ctx, upgrade, jobsv1alpha1.PhaseCompleted, metav1.ConditionTrue, jobsv1alpha1.ConditionTypeAPIReady, "APIUpgradeCompleted", "API upgrade process completed successfully")
}

// SetupWithManager sets up the controller with the Manager.
func (r *ApplicationUpgradeReconciler) SetupWithManager(mgr ctrl.Manager) error {
	return ctrl.NewControllerManagedBy(mgr).
		For(&jobsv1alpha1.ApplicationUpgrade{}).
		Named("applicationupgrade").
		Complete(r)
}
