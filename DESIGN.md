# Kubernetes Operator Design for Job Processing System Upgrade

## Overview
This operator manages upgrades for a job processing platform consisting of two components:

- **Component A** - Job API
- **Component B** - Job Worker

### Constraints
- **Component B** must be upgraded before **component A**
- API depends on workers through an internal HTTP API.
- Users intract only with the API.
- The operator should expose the upgrade progress and status.

# Goals
- **CRD**: managing application upgrades.
- **Controller**: Reconcile the desired and current cluster state.
- **Upgrade** flow: Dependency based upgrade flows.
- **Status** Management: Realtime status tracing during upgrade.
- **Error** Handling: Reliable error handling through retries, (WIP: rollback).
- **Technology**: Technologies used for building better maintainability and scalability.
- **Testing**: Comprehensive testing strategy covering unit, integration and end-to-end scenarios.

# High-Level Architecture
```
            User
             |
             v
    Kubectl apply upgrade.yaml
             |
             v
    ApplicationUpgrade CR
             |
             v
watches via controller-runtime
             |
             v
    Upgrade Controller
             |
    ---------------------
    |                   |
    v                   v
Component B        Component A
```

# Custom Resource Definition(CRD)

## Kind
```yaml
apiVersion: jobs.example.com/v1alpha1
kind: ApplicationUpgrade
```

## Spec
The `spec` contains the **desired state**
```go
type ApplicationUpgradeSpec struct {
    // WorkerRef contains the value related to worker(Component B) like name, namespace and Image
    WorkerRef ComponentReference `json:"workerRef"`
    // APIRef contains the value related to API(Component A) like name, namespace and Image
    APIRef ComponentReference `json:"apiRef"`
}
```

```go
type ComponentReference struct {
    // Name is the name of the component
    Name string `json:"name"`
    // Namespace is the namespace of the component
    Namespace string `json:"namespace"`
    // Image is the container image of the component on which the upgrade will be performed
    Image string `json:"image"`
}
```

## Status
```go
type ApplicationUpgradeStatus struct {
    // Phase contains high-level lifecycle state of the upgrade
    // Pending, UpgradingWorkers, waitingForWorkerReady, UpgradingAPI, WaitingForAPIReady, Completed or Failed
    Phase string `json:"phase"`
    // ObservedGeneration is the most recent generation observed by the controller. It corresponds to the generation of the most recently observed ApplicationUpgrade object.
    ObservedGeneration int64 `json:"observedGeneration"`
    // WorkerStatus contains the status of the worker component
    WorkerStatus ComponentStatus `json:"workerStatus"`
    // APIStatus contains the status of the API component
    APIStatus ComponentStatus `json:"apiStatus"`
    // StartTime is the time when the upgrade operation started
    StartTime metav1.Time `json:"startTime"`
    // CompletionTime is the time when the upgrade operation completed
    CompletionTime *metav1.Time `json:"completionTime"`
    // Conditions contains the list of conditions for the upgrade operation, such as whether the upgrade is in progress, completed, or failed
    Conditions []metav1.Condition `json:"conditions"`
}
```

```go
type ComponentStatus struct {
    // Version string is the version of the component that is currently running
    Version string `json:"version"`
    // Phase string is the current phase of the component upgrade, such as "Pending", "Upgrading", "Waiting", "Completed" or "Failed"
    Phase string `json:"phase"`
    // Ready bool indicates whether the component is ready to serve requests
    Ready bool `json:"ready"`
    // Message string is an optional message providing additional information about the component's status, such as error messages or progress updates
    Message string `json:"message,omitempty"`
}
```

## Example CR
```yaml
apiVersion: jobs.example.com/v1alpha1
kind: ApplicationUpgrade
metadata:
    name: job-processing-upgrade
spec:
    workerRef:
        name: job-worker
        namespace: job-processing
        image: job-worker:v2.0.0
    apiRef:
        name: job-api
        namespace: job-processing
        image: job-api:v2.0.0
```

# Controller Design
The controller is responsible for reconciling the desired state defined in the `ApplicationUpgrade` CR with the actual state of the cluster. It will manage the upgrade process for both components, ensuring that the upgrade of **Component B** (Job Worker) is completed before proceeding to upgrade **Component A** (Job API).

The controller is implemented using the kubernetes reconciliation model, It watches:
- `ApplicationUpgrade` CR
- `Deployment` of both components

Whenever any watched resource changes, the controller will trigger the reconciliation process to ensure that the desired state is achieved.

## Reconciliation Architecture
```
            Read CR
               |
               v
       Check current phase
               |
               v
Compare desired state with current state
               |
               v
  Execute upgrade steps based on phase
               |
               v
      Update status and conditions
               |
               v
        Requeue if necessary
```

## Determining current state vs desired state

Desired State:
- Image specified in the CR for both components

Current State:
- Image currently running in the Deployment of both components
- Deployment generation and status (ready replicas, updated replicas)

# Upgrade Orchestration Flow
## Step1: Update the Deployment of **Component B** with the new image specified in the CR.
## Step2: Monitor the Deployment status to ensure that the new pods are running and ready.
    Ready Means:
    - Deployment Available=true
    - Deployment Progressing=true
    - UpdatedReplicas == Replicas
    - ReadyReplicas == Replicas
    - AvailableReplicas == Replicas
    - Status.ObservedGeneration == Metadata.Generation
    - Version of the new pods matches the image specified in the CR
## Step3: Wait for **Component B** to be ready before proceeding to upgrade **Component A**.
    - On each reconcile loop, check the status of **Component B** Deployment and update the `ApplicationUpgrade` CR status accordingly.
    - If **Component B** is still upgrading, set the `Phase` to `UpgradingWorkers`.
    - Once **Component B** is ready, proceed to upgrade **Component A**.
## Step4: Upgrade API Deployment, update image and wait for the new pods to be ready.
    - Update the status of the `ApplicationUpgrade` CR to reflect the current phase and steps about API upgrade.
    - Ready status is similar to **Component B**.
## Step5: Failures and retries
    - If any step fails, retry the operation with exponential backoff.
    - If the maximum number of retries is reached, set the `Phase` to `Failed` and update the `Conditions` to indicate failure.

# Status Management
## Phases
| Phase | Description |
|-------|-------------|
| Pending | The upgrade operation has been initiated but not yet started. |
| UpgradingWorkers | The upgrade operation is currently upgrading the worker component. |
| WaitingForWorkerReady | The upgrade operation is waiting for the worker component to be ready. |
| UpgradingAPI | The upgrade operation is currently upgrading the API component. |
| WaitingForAPIReady | The upgrade operation is waiting for the API component to be ready. |
| Completed | The upgrade operation has been successfully completed. |
| Failed | The upgrade operation has failed. |

## Conditions
Following kubernetes conditions will be tracked.
```
Ready
Progressing
WorkerReady
APIReady
UpgradeSucceeded
UpgradeFailed
```
Example:
```yaml
status:
    phase: UpgradingWorkers
    conditions:
    - type: WorkerReady
      status: "False"
      reason: "PodsNotReady"
    - type: APIReady
      status: "False"
      reason: "PodsNotReady"
    - type: Progressing
      status: "True"
      reason: "UpgradingWorkers"
    - type: UpgradeSucceeded
      status: "True"
      reason: "UpgradeCompleted"
    - type: UpgradeFailed
      status: "True"
      reason: "UpgradingWorkersFailed"
```

## Progress Communication

Users can inspect progress using:
- `kubectl get applicationupgrade <name> -o yaml`

Detailed status:
- `kubectl describe applicationupgrade <name>`

Note: The operator will also emit events for each significant step in the upgrade process.

# Error Handling Strategy
## Considered failure
- Invalid CR
- Deployment not found
- Image pull error
- Readiness probe failure
- CrashLoopBackOff
- Operator restart
- CR update conflict
- user deletes the CR during upgrade
- User deletes the Deployment during upgrade

## Retries
- Exponential backoff
- RequeueAfter for polling rollout status

Permanent Errors: Status updated to `Failed` and no further retries will be attempted.

## Operator Crash Recovery
The operator will persist the state of the upgrade operation in the `ApplicationUpgrade` CR status. Upon restart, the operator will read the status and resume the upgrade process from where it left off.

# Technology & Library choices
### Kubebuilder
For scaffolding the operator project and generating CRDs.

##### Why did you choose these over alternatives?
- It's official kubernetes-recommended framework for building operators.
- Provides production-ready scaffolding for APIs, controllers, CRDs, RBAC, and webhooks.
- Reduce boilerplate code, allowing developers to focus on business logic.
- Follow kubernetes best practices and conventions, ensuring compatibility with the Kubernetes ecosystem.
- Easier to maintain and extend as the operator evolves.

Alternative: Build the operator directly with client-go

### Controller-runtime
For building the controller logic and managing the reconciliation loop.
##### Why did you choose these over alternatives?
- Offers built-in resource watches, caching, event handling, rate-limited queues, and leader election.
- Simplifies the development of controllers by providing abstractions for common patterns and best practices.

Alternative: Custom reconciliation logic using client-go informers and workqueues.

### Zap logging
For structured logging and better observability.

##### Why did you choose these over alternatives?
- Native integration with kubebuilder and controller-runtime.
- High-performance, structured JSON logging suitable for kubernetes environments.
- Supports configurable log levels(Debug, Info, Warn, Error) for development and production environments.
- Allow contextual logging by attaching metadata such as the upgrade's name, namespace, phase, and reconciliation ID.

## Trade-offs
- **Kubebuilder**: It enforces a predefined project structure and development pattern, while this improves consistency and maintainability, it offers limited flexibility than building an operator from scratch using client-go. Developer must also understand kubebuilder's code generation and project layout.
- **Controller-runtime**: It abstracts many kubernetes internals, So developers have less direct control over informers, caches, and API interactions.
- **Zap logging**: While structured logging is beneficial for observability, it may introduce additional complexity in log parsing and analysis compared to simple text logs. Developers must also be familiar with structured logging concepts and best practices.

# Testing Approach
## Unit Testing
Mock Kubernetes client.
Tests:
- Phase transitions
- Desired vs current state comparisons
- Readiness logic
- Status updates and condition management
- Error handling and retry logic

## Integration Testing
- Use a real Kubernetes cluster (e.g., Kind, Minikube) to test the operator's behavior in a realistic environment.
- CRD installation
- Reconciliation logic
- Deployment updates and readiness checks
- Status updates and condition management
- Failure handling

## End-to-End Testing ?