package controller

import (
	"context"
	"testing"

	appsv1 "k8s.io/api/apps/v1"
	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/runtime"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/client/fake"

	jobsv1alpha1 "job.example.com/job-upgrade-operator/api/v1alpha1"
)

func TestDeploymentReady(t *testing.T) {
	replicas := int32(1)
	d := &appsv1.Deployment{
		ObjectMeta: metav1.ObjectMeta{Generation: 1},
		Spec:       appsv1.DeploymentSpec{Replicas: &replicas},
		Status: appsv1.DeploymentStatus{
			ObservedGeneration: 1,
			UpdatedReplicas:    1,
			ReadyReplicas:      1,
			AvailableReplicas:  1,
			Conditions: []appsv1.DeploymentCondition{{
				Type:    appsv1.DeploymentProgressing,
				Status:  corev1.ConditionFalse,
				Reason:  "ImagePullBackOff",
				Message: "Back-off pulling image",
			}},
		},
	}

	ready, err := deploymentReady(d)
	if ready {
		t.Fatal("expected deployment to be reported as not ready")
	}
	if err == nil {
		t.Fatal("expected deployment readiness check to return an error for a bad image rollout")
	}
}

func TestUpdateDeployment(t *testing.T) {
	scheme := runtime.NewScheme()
	if err := appsv1.AddToScheme(scheme); err != nil {
		t.Fatalf("failed to add appsv1 scheme: %v", err)
	}
	if err := jobsv1alpha1.AddToScheme(scheme); err != nil {
		t.Fatalf("failed to add jobsv1alpha1 scheme: %v", err)
	}

	deployment := &appsv1.Deployment{
		ObjectMeta: metav1.ObjectMeta{
			Name:      "job-api",
			Namespace: "default",
			Labels: map[string]string{
				"app": "job-api",
			},
		},
		Spec: appsv1.DeploymentSpec{
			Template: corev1.PodTemplateSpec{
				ObjectMeta: metav1.ObjectMeta{
					Labels: map[string]string{
						"app": "job-api",
					},
				},
				Spec: corev1.PodSpec{
					Containers: []corev1.Container{{
						Name:  "job-api",
						Image: "nginx:1.30",
						Env: []corev1.EnvVar{{
							Name:  "APP_VERSION",
							Value: "1.30",
						}},
					}},
				},
			},
		},
	}

	fakeClient := fake.NewClientBuilder().WithScheme(scheme).WithObjects(deployment).Build()
	reconciler := &ApplicationUpgradeReconciler{Client: fakeClient, Scheme: scheme}

	// Add annotation map to deployment
	if deployment.Annotations == nil {
		deployment.Annotations = make(map[string]string)
	}

	err := reconciler.updateDeployment(context.Background(), "job-api", "default", "1.30",
		jobsv1alpha1.DeploymentAnnotationUpgradeStateUpgrading,
	)
	if err != nil {
		t.Fatalf("updateDeployment returned error: %v", err)
	}

	updated := &appsv1.Deployment{}
	if err := fakeClient.Get(context.Background(), client.ObjectKey{Name: "job-api", Namespace: "default"}, updated); err != nil {
		t.Fatalf("failed to fetch updated deployment: %v", err)
	}

	if got := updated.Annotations[jobsv1alpha1.DeploymentAnnotationUpgradeState]; got != jobsv1alpha1.DeploymentAnnotationUpgradeStateUpgrading {
		t.Fatalf("expected annotation %q, got %q", jobsv1alpha1.DeploymentAnnotationUpgradeStateUpgrading, got)
	}

	if got := updated.Labels[jobsv1alpha1.DeploymentLabelUpgradeVersion]; got != "1.30" {
		t.Fatalf("expected deployment label %q, got %q", "1.30", got)
	}

	if got := updated.Spec.Template.Labels[jobsv1alpha1.DeploymentLabelUpgradeVersion]; got != "1.30" {
		t.Fatalf("expected pod template label %q, got %q", "1.30", got)
	}

	if got := updated.Spec.Template.Spec.Containers[0].Image; got != "nginx:1.30" {
		t.Fatalf("expected container image %q, got %q", "nginx:1.30", got)
	}

	if got := updated.Spec.Template.Spec.Containers[0].Env[0].Value; got != "1.30" {
		t.Fatalf("expected APP_VERSION env value %q, got %q", "1.30", got)
	}
}
