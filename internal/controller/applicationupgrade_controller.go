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
	corev1 "k8s.io/api/core/v1"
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
// TODO(user): Modify the Reconcile function to compare the state specified by
// the ApplicationUpgrade object against the actual cluster state, and then
// perform operations to make the cluster state reflect the state specified by
// the user.
//
// For more details, check Reconcile and its Result here:
// - https://pkg.go.dev/sigs.k8s.io/controller-runtime@v0.24.1/pkg/reconcile
func (r *ApplicationUpgradeReconciler) Reconcile(ctx context.Context, req ctrl.Request) (ctrl.Result, error) {
	log := logf.FromContext(ctx)
	log.Info("Reconciling ApplicationUpgrade", "name", req.Name, "namespace", req.Namespace)

	// fetch applicationUpgrade instance
	applicationUpgrade := &jobsv1alpha1.ApplicationUpgrade{}
	if err := r.Get(ctx, req.NamespacedName, applicationUpgrade); err != nil {
		log.Info("Failed to fetch ApplicationUpgrade", "name", req.Name, "namespace", req.Namespace, "error", err)
		return ctrl.Result{}, client.IgnoreNotFound(err)
	}

	// It will validate three conditions:
	// 1. If the latest generation has been processed and the upgrade has finished, we don't need to do anything
	// 2. If the latest generation has not been processed and the upgrade has finished or is in an empty phase, we will start processing the new generation.
	// 3. If the latest generation has been processed and the upgrade is still in progress, we will continue processing the current phase.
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
		return ctrl.Result{}, r.updateStatus(ctx, applicationUpgrade, jobsv1alpha1.PhasePending)
	}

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

func (r *ApplicationUpgradeReconciler) reconcileWorkers(ctx context.Context, upgrade *jobsv1alpha1.ApplicationUpgrade) (ctrl.Result, error) {
	log := logf.FromContext(ctx)
	log.Info("Reconciling worker deployment", "name", upgrade.Name, "worker", upgrade.Spec.WorkerRef.Name, "namespace", upgrade.Spec.WorkerRef.Namespace)

	worker := &appsv1.Deployment{}
	err := r.Get(ctx, client.ObjectKey{Name: upgrade.Spec.WorkerRef.Name, Namespace: upgrade.Spec.WorkerRef.Namespace}, worker)
	if err != nil {
		return ctrl.Result{}, err
	}

	targetImage := upgrade.Spec.WorkerRef.Image
	// check if the worker deployment is not already using the target image
	if worker.Spec.Template.Spec.Containers[0].Image != targetImage {
		log.Info("Updating worker deployment image", "name", upgrade.Name, "worker", worker.Name, "image", targetImage)
		worker.Spec.Template.Spec.Containers[0].Image = targetImage
		if err := r.Update(ctx, worker); err != nil {
			return ctrl.Result{}, err
		}
	} else {
		log.Info("Worker deployment already uses the target image", "name", upgrade.Name, "worker", worker.Name, "image", targetImage)
	}

	log.Info("Transitioning upgrade phase to worker rollout", "name", upgrade.Name)
	if err := r.updateStatus(ctx, upgrade, jobsv1alpha1.PhaseUpgradingWorkers); err != nil {
		return ctrl.Result{}, err
	}

	return ctrl.Result{RequeueAfter: 5 * time.Second}, nil
}

func (r *ApplicationUpgradeReconciler) WaitForWorkers(ctx context.Context, upgrade *jobsv1alpha1.ApplicationUpgrade) (ctrl.Result, error) {
	log := logf.FromContext(ctx)
	log.Info("Checking worker deployment readiness", "name", upgrade.Name, "worker", upgrade.Spec.WorkerRef.Name)

	worker := &appsv1.Deployment{}
	err := r.Get(ctx, client.ObjectKey{Name: upgrade.Spec.WorkerRef.Name, Namespace: upgrade.Spec.WorkerRef.Namespace}, worker)
	if err != nil {
		return ctrl.Result{}, err
	}

	if !deploymentReady(worker) {
		log.Info("Worker deployment is not ready yet", "name", upgrade.Name, "worker", worker.Name)
		return ctrl.Result{RequeueAfter: 5 * time.Second}, nil
	}
	log.Info("Worker deployment is ready, transitioning to API upgrade", "name", upgrade.Name)

	return ctrl.Result{}, r.updateStatus(ctx, upgrade, jobsv1alpha1.PhaseUpgradingAPI)
}

func deploymentReady(d *appsv1.Deployment) bool {
	if d.Generation != d.Status.ObservedGeneration {
		return false
	}
	if d.Status.UpdatedReplicas != *d.Spec.Replicas {
		return false
	}
	if d.Status.ReadyReplicas != *d.Spec.Replicas {
		return false
	}
	if d.Status.AvailableReplicas != *d.Spec.Replicas {
		return false
	}
	for _, cond := range d.Status.Conditions {
		if cond.Type == appsv1.DeploymentProgressing && cond.Status != corev1.ConditionTrue {
			return false
		}
		if cond.Type == appsv1.DeploymentAvailable && cond.Status != corev1.ConditionTrue {
			return false
		}
	}
	return true
}

func (r *ApplicationUpgradeReconciler) reconcileAPI(ctx context.Context, upgrade *jobsv1alpha1.ApplicationUpgrade) (ctrl.Result, error) {
	log := logf.FromContext(ctx)
	log.Info("Reconciling API deployment", "name", upgrade.Name, "api", upgrade.Spec.APIRef.Name, "namespace", upgrade.Spec.APIRef.Namespace)

	api := &appsv1.Deployment{}
	err := r.Get(ctx, client.ObjectKey{Name: upgrade.Spec.APIRef.Name, Namespace: upgrade.Spec.APIRef.Namespace}, api)
	if err != nil {
		return ctrl.Result{}, err
	}

	targetImage := upgrade.Spec.APIRef.Image
	// check if the api deployment is not already using the target image
	if api.Spec.Template.Spec.Containers[0].Image != targetImage {
		log.Info("Updating API deployment image", "name", upgrade.Name, "api", api.Name, "image", targetImage)
		api.Spec.Template.Spec.Containers[0].Image = targetImage
		if err := r.Update(ctx, api); err != nil {
			return ctrl.Result{}, err
		}
	} else {
		log.Info("API deployment already uses the target image", "name", upgrade.Name, "api", api.Name, "image", targetImage)
	}

	log.Info("Transitioning upgrade phase to API rollout", "name", upgrade.Name)
	if err := r.updateStatus(ctx, upgrade, jobsv1alpha1.PhaseWaitingForAPIReady); err != nil {
		return ctrl.Result{}, err
	}

	return ctrl.Result{RequeueAfter: 5 * time.Second}, nil
}

func (r *ApplicationUpgradeReconciler) WaitForAPI(ctx context.Context, upgrade *jobsv1alpha1.ApplicationUpgrade) (ctrl.Result, error) {
	log := logf.FromContext(ctx)
	log.Info("Checking API deployment readiness", "name", upgrade.Name, "api", upgrade.Spec.APIRef.Name)

	api := &appsv1.Deployment{}
	err := r.Get(ctx, client.ObjectKey{Name: upgrade.Spec.APIRef.Name, Namespace: upgrade.Spec.APIRef.Namespace}, api)
	if err != nil {
		return ctrl.Result{}, err
	}

	if !deploymentReady(api) {
		log.Info("API deployment is not ready yet", "name", upgrade.Name, "api", api.Name)
		return ctrl.Result{RequeueAfter: 5 * time.Second}, nil
	}

	log.Info("API deployment is ready, completing upgrade", "name", upgrade.Name)
	return ctrl.Result{}, r.updateStatus(ctx, upgrade, jobsv1alpha1.PhaseCompleted)
}

// SetupWithManager sets up the controller with the Manager.
func (r *ApplicationUpgradeReconciler) SetupWithManager(mgr ctrl.Manager) error {
	return ctrl.NewControllerManagedBy(mgr).
		For(&jobsv1alpha1.ApplicationUpgrade{}).
		Named("applicationupgrade").
		Complete(r)
}
