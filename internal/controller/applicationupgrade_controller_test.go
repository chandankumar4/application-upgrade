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

	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
	appsv1 "k8s.io/api/apps/v1"
	corev1 "k8s.io/api/core/v1"
	"k8s.io/apimachinery/pkg/api/errors"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/types"
	"k8s.io/apimachinery/pkg/util/intstr"
	"sigs.k8s.io/controller-runtime/pkg/log"
	"sigs.k8s.io/controller-runtime/pkg/reconcile"

	jobsv1alpha1 "job.example.com/job-upgrade-operator/api/v1alpha1"
)

var _ = Describe("ApplicationUpgrade Controller", func() {
	Context("When reconciling a resource", func() {
		const (
			resourceName      = "job-worker"
			resourceNamespace = "default"
		)

		ctx := context.Background()

		typeNamespacedName := types.NamespacedName{
			Name:      resourceName,
			Namespace: resourceNamespace,
		}
		applicationupgrade := &jobsv1alpha1.ApplicationUpgrade{}

		BeforeEach(func() {
			By("Ensuring the job-worker deployment exist before the test")
			workerDeployment := &appsv1.Deployment{
				ObjectMeta: metav1.ObjectMeta{
					Name:      "job-worker",
					Namespace: "default",
					Labels: map[string]string{
						"app":                       "job-worker",
						"app.kubernetes.io/name":    "job-worker",
						"app.kubernetes.io/version": "1.30",
					},
				},
				Spec: appsv1.DeploymentSpec{
					Replicas:                int32Ptr(1),
					ProgressDeadlineSeconds: int32Ptr(30),
					Selector: &metav1.LabelSelector{
						MatchLabels: map[string]string{"app": "job-worker"},
					},
					Template: corev1.PodTemplateSpec{
						ObjectMeta: metav1.ObjectMeta{
							Labels: map[string]string{
								"app":                       "job-worker",
								"app.kubernetes.io/name":    "job-worker",
								"app.kubernetes.io/version": "1.30",
							},
						},
						Spec: corev1.PodSpec{
							Containers: []corev1.Container{{
								Name:            "job-worker",
								Image:           "nginx:1.30",
								ImagePullPolicy: corev1.PullIfNotPresent,
								Env: []corev1.EnvVar{{
									Name:  "APP_VERSION",
									Value: "1.30",
								}},
								ReadinessProbe: &corev1.Probe{
									ProbeHandler: corev1.ProbeHandler{
										HTTPGet: &corev1.HTTPGetAction{
											Path: "/",
											Port: intstr.IntOrString{IntVal: 80},
										},
									},
									InitialDelaySeconds: 5,
									PeriodSeconds:       5,
								},
								LivenessProbe: &corev1.Probe{
									ProbeHandler: corev1.ProbeHandler{
										HTTPGet: &corev1.HTTPGetAction{
											Path: "/",
											Port: intstr.IntOrString{IntVal: 80},
										},
									},
									InitialDelaySeconds: 10,
									PeriodSeconds:       10,
								},
							}},
						},
					},
				},
			}
			Expect(k8sClient.Create(ctx, workerDeployment)).To(Succeed())

			By("Ensuring the job-api deployment exist before the test")
			apiDeployment := &appsv1.Deployment{
				ObjectMeta: metav1.ObjectMeta{
					Name:      "job-api",
					Namespace: "default",
					Labels: map[string]string{
						"app":                       "job-api",
						"app.kubernetes.io/name":    "job-api",
						"app.kubernetes.io/version": "1.30",
					},
				},
				Spec: appsv1.DeploymentSpec{
					Replicas: int32Ptr(1),
					Selector: &metav1.LabelSelector{
						MatchLabels: map[string]string{"app": "job-api"},
					},
					Template: corev1.PodTemplateSpec{
						ObjectMeta: metav1.ObjectMeta{
							Labels: map[string]string{
								"app":                       "job-api",
								"app.kubernetes.io/name":    "job-api",
								"app.kubernetes.io/version": "1.30",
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
			Expect(k8sClient.Create(ctx, apiDeployment)).To(Succeed())

			By("creating the custom resource for the Kind ApplicationUpgrade")
			err := k8sClient.Get(ctx, typeNamespacedName, applicationupgrade)
			if err != nil && errors.IsNotFound(err) {
				resource := &jobsv1alpha1.ApplicationUpgrade{
					ObjectMeta: metav1.ObjectMeta{
						Name:      resourceName,
						Namespace: resourceNamespace,
					},
					Spec: jobsv1alpha1.ApplicationUpgradeSpec{
						WorkerRef: jobsv1alpha1.ComponentReference{
							Name:      "job-worker",
							Version:   "1.31",
							Namespace: "default",
						},
						APIRef: jobsv1alpha1.ComponentReference{
							Name:      "job-api",
							Version:   "1.31",
							Namespace: "default",
						},
					},
				}
				Expect(k8sClient.Create(ctx, resource)).To(Succeed())
			}
		})

		AfterEach(func() {
			// TODO(user): Cleanup logic after each test, like removing the resource instance.
			resource := &jobsv1alpha1.ApplicationUpgrade{}
			err := k8sClient.Get(ctx, typeNamespacedName, resource)
			Expect(err).NotTo(HaveOccurred())

			By("Cleanup the specific resource instance ApplicationUpgrade")
			Expect(k8sClient.Delete(ctx, resource)).To(Succeed())
		})
		It("should successfully reconcile the resource", func() {
			By("Reconciling the created resource in a background loop")
			controllerReconciler := &ApplicationUpgradeReconciler{
				Client: k8sClient,
				Scheme: k8sClient.Scheme(),
			}

			stopCh := make(chan struct{})
			defer close(stopCh)

			go func() {
				for {
					select {
					case <-stopCh:
						return
					default:
						_, _ = controllerReconciler.Reconcile(ctx, reconcile.Request{NamespacedName: typeNamespacedName})
						time.Sleep(500 * time.Millisecond)
					}
				}
			}()

			// validate that the worker deployment eventually reflects the new version
			workerDeployment := &appsv1.Deployment{}
			Eventually(func() string {
				err := k8sClient.Get(ctx, types.NamespacedName{Name: "job-worker", Namespace: "default"}, workerDeployment)
				if err != nil {
					return ""
				}
				log.FromContext(ctx).Info("workerDeployment:", "deployment", workerDeployment)
				return workerDeployment.Spec.Template.Spec.Containers[0].Image
			}, 10*time.Second, 500*time.Millisecond).Should(Equal("nginx:1.31"))
		})
	})
})

func int32Ptr(i int32) *int32 {
	return &i
}
