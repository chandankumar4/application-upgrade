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

package v1alpha1

import (
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/runtime"
)

const (
	DeploymentAnnotationUpgradeState = "upgrade.job.io/state"
	DeploymentLabelUpgradeVersion    = "app.kubernetes.io/version"
)

const (
	DeploymentAnnotationUpgradeStateUpgrading = "Upgrading"
	DeploymentAnnotationUpgradeStateCompleted = "Completed"
	DeploymentAnnotationUpgradeStateFailed    = "Failed"
)

type UpgradePhase string

const (
	// PhasePending indicates that the upgrade operation
	// is pending and has not started yet
	PhasePending UpgradePhase = "Pending"
	// PhaseUpgradingWorkers indicates that the upgrade
	// operation is currently upgrading the worker component
	PhaseUpgradingWorkers UpgradePhase = "UpgradingWorkers"
	// PhaseUpgradingAPI indicates that the upgrade
	// operation is currently upgrading the API component
	PhaseUpgradingAPI UpgradePhase = "UpgradingAPI"
	// PhaseWaitingForAPIReady indicates that the upgrade
	// operation is waiting for the API component to be ready after the upgrade
	PhaseWaitingForAPIReady UpgradePhase = "WaitingForAPIReady"
	// PhaseCompleted indicates that the upgrade
	// operation has completed successfully
	PhaseCompleted UpgradePhase = "Completed"
	// PhaseFailed indicates that the upgrade operation has failed
	PhaseFailed UpgradePhase = "Failed"
)

type ConditionType string

const (
	// ConditionTypeWorkerReady indicates that the worker component is ready
	ConditionTypeWorkerReady ConditionType = "WorkerReady"
	// ConditionTypeAPIReady indicates that the API component is ready
	ConditionTypeAPIReady ConditionType = "APIReady"
	// ConditionTypeProgressing indicates that the upgrade operation is in progress
	ConditionTypeProgressing ConditionType = "Progressing"
)

// ApplicationUpgradeSpec defines the desired state of ApplicationUpgrade
type ApplicationUpgradeSpec struct {
	// INSERT ADDITIONAL SPEC FIELDS - desired state of cluster
	// Important: Run "make" to regenerate code after modifying this file
	// The following markers will use OpenAPI v3 schema to validate the value
	// More info: https://book.kubebuilder.io/reference/markers/crd-validation.html

	// WorkerRef contains the value related to worker(Component B) like name, namespace and Image
	WorkerRef ComponentReference `json:"workerRef"`
	// APIRef contains the value related to API(Component A) like name, namespace and Image
	APIRef ComponentReference `json:"apiRef"`
}

type ComponentReference struct {
	// Name is the name of the component
	Name string `json:"name"`
	// Namespace is the namespace of the component
	Namespace string `json:"namespace"`
	// Version is the target version of the component to upgrade to.
	Version string `json:"version"`
}

// ApplicationUpgradeStatus defines the observed state of ApplicationUpgrade.
type ApplicationUpgradeStatus struct {
	// Phase contains high-level lifecycle state of the upgrade
	// Pending, UpgradingWorkers, WaitingForWorkerReady, UpgradingAPI, WaitingForAPIReady, Completed or Failed
	Phase UpgradePhase `json:"phase"`
	// ObservedGeneration is the most recent generation observed by the controller. It corresponds to the generation of the most recently observed ApplicationUpgrade object.
	ObservedGeneration int64 `json:"observedGeneration"`
	// StartTime is the time when the upgrade operation started
	StartTime metav1.Time `json:"startTime"`
	// CompletionTime is the time when the upgrade operation completed
	CompletionTime *metav1.Time `json:"completionTime,omitempty"`
	// conditions represent the current state of the ApplicationUpgrade resource.
	// Each condition has a unique type and reflects the status of a specific aspect of the resource.
	//
	// Standard condition types include:
	// - "Available": the resource is fully functional
	// - "Progressing": the resource is being created or updated
	// - "Degraded": the resource failed to reach or maintain its desired state
	//
	// The status of each condition is one of True, False, or Unknown.
	// +listType=map
	// +listMapKey=type
	// +optional
	Conditions []metav1.Condition `json:"conditions,omitempty"`
}

// +kubebuilder:object:root=true
// +kubebuilder:subresource:status

// ApplicationUpgrade is the Schema for the applicationupgrades API
type ApplicationUpgrade struct {
	metav1.TypeMeta `json:",inline"`

	// metadata is a standard object metadata
	// +optional
	metav1.ObjectMeta `json:"metadata,omitempty"`

	// spec defines the desired state of ApplicationUpgrade
	// +required
	Spec ApplicationUpgradeSpec `json:"spec"`

	// status defines the observed state of ApplicationUpgrade
	// +optional
	Status ApplicationUpgradeStatus `json:"status,omitempty"`
}

// +kubebuilder:object:root=true

// ApplicationUpgradeList contains a list of ApplicationUpgrade
type ApplicationUpgradeList struct {
	metav1.TypeMeta `json:",inline"`
	metav1.ListMeta `json:"metadata,omitzero"`
	Items           []ApplicationUpgrade `json:"items"`
}

func init() {
	SchemeBuilder.Register(func(s *runtime.Scheme) error {
		s.AddKnownTypes(SchemeGroupVersion, &ApplicationUpgrade{}, &ApplicationUpgradeList{})
		return nil
	})
}
