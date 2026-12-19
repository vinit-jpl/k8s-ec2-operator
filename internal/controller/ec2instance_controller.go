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
	stderrors "errors"
	"time"

	"k8s.io/apimachinery/pkg/api/errors"
	"k8s.io/apimachinery/pkg/runtime"
	ctrl "sigs.k8s.io/controller-runtime"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/controller/controllerutil"
	logf "sigs.k8s.io/controller-runtime/pkg/log"

	computev1 "github.com/vinit-jpl/k8s-ec2-operator/api/v1"
)

const ec2InstanceFinalizer = "ec2instance.compute.cloude.com"

// EC2InstanceReconciler reconciles a EC2Instance object
type EC2InstanceReconciler struct {
	client.Client
	Scheme *runtime.Scheme
}

// +kubebuilder:rbac:groups=compute.cloud.com,resources=ec2instances,verbs=get;list;watch;create;update;patch;delete
// +kubebuilder:rbac:groups=compute.cloud.com,resources=ec2instances/status,verbs=get;update;patch
// +kubebuilder:rbac:groups=compute.cloud.com,resources=ec2instances/finalizers,verbs=update

// Reconcile is part of the main kubernetes reconciliation loop which aims to
// move the current state of the cluster closer to the desired state.
// TODO(user): Modify the Reconcile function to compare the state specified by
// the EC2Instance object against the actual cluster state, and then
// perform operations to make the cluster state reflect the state specified by
// the user.
//
// For more details, check Reconcile and its Result here:
// - https://pkg.go.dev/sigs.k8s.io/controller-runtime@v0.25.0/pkg/reconcile
func (r *EC2InstanceReconciler) Reconcile(ctx context.Context, req ctrl.Request) (ctrl.Result, error) {
	l := logf.FromContext(ctx)

	// TODO(user): your logic here
	/*
		Create a new instance of the EC2Instance struct to hold the data retrieved from the kubernetes API.
		This struct will be populated with the current state of the EC2Instance resource specified by the request.
	*/
	l.Info("=== RECONCILE LOOP STARTED ===", "NAMESPACE", req.Namespace, "NAME", req.Name)
	ec2Instance := &computev1.EC2Instance{}

	// retrieve the EC2Instance resource from the Kubernetes API server using the provided request's namespaced name.
	if err := r.Get(ctx, req.NamespacedName, ec2Instance); err != nil {
		if errors.IsNotFound(err) {
			l.Info("Instance Deleted. No need to reconcile")
			return ctrl.Result{}, nil
		}
		// kubernetes will retry with backoff
		return ctrl.Result{}, err
	}

	if !ec2Instance.DeletionTimestamp.IsZero() {
		return r.reconcileDelete(ctx, ec2Instance)
	}

	// check if we already have an instance id in status
	if ec2Instance.Status.InstanceID != "" {
		l.Info("Requested object already exists in Kubernetes. Not creating a new instance", "instanceID", ec2Instance.Status.InstanceID)

		// Instance already exists, verify it's still running
		instanceExist, instanceState, err := checkEC2InstanceExists(ctx, ec2Instance.Status.InstanceID, ec2Instance)
		if err != nil {
			if IsAWSConfigurationError(err) {
				return r.reportAWSConfigurationError(ctx, ec2Instance, err)
			}
			// insstance might be terminated, clear status and recreate
			ec2Instance.Status.InstanceID = ""
			ec2Instance.Status.State = ""
			ec2Instance.Status.PublicIP = ""
			ec2Instance.Status.PrivateIP = ""
			ec2Instance.Status.PublicDNS = ""
			ec2Instance.Status.PrivateDNS = ""
			return ctrl.Result{Requeue: true}, r.Status().Update(ctx, ec2Instance)
		}

		if !instanceExist {
			l.Info("Instance does not exist or is not running", "instanceID", ec2Instance.Status.InstanceID)
			ec2Instance.Status.State = "Unknown"
			ec2Instance.Status.PublicIP = ""
			r.Status().Update(ctx, ec2Instance)
			return ctrl.Result{}, nil
		}
		if instanceExist && ec2Instance.Status.State == "Unknown" {
			l.Info("Found a running Instance", "instanceID", ec2Instance.Status.InstanceID)
			ec2Instance.Status.State = string(instanceState.State.Name)
			ec2Instance.Status.PublicIP = *instanceState.PublicIpAddress
			r.Status().Update(ctx, ec2Instance)
			return ctrl.Result{}, nil
		}

		return ctrl.Result{}, nil
	}

	l.Info("Creating new instance")
	/*
		1. add finalizers when you create an object in kubernets.

		2. A Kubernetes finalizer is a safeguard key in a resource's metadata
		that prevents Kubernetes from deleting the object until specific cleanup tasks are finished.
		It acts as a pre-delete hook so controllers can cleanly tear down dependent or
		external infrastructure before the record disappears from the cluster.
	*/
	if !controllerutil.ContainsFinalizer(ec2Instance, ec2InstanceFinalizer) {
		controllerutil.AddFinalizer(ec2Instance, ec2InstanceFinalizer)
		if err := r.Update(ctx, ec2Instance); err != nil {
			l.Error(err, "Failed to add finalizer")
			return ctrl.Result{}, err
		}
		return ctrl.Result{}, nil
	}

	createdInstanceInfo, err := createEc2instance(ec2Instance)
	if err != nil {
		if IsAWSConfigurationError(err) {
			return r.reportAWSConfigurationError(ctx, ec2Instance, err)
		}
		l.Error(err, "Failed to create EC2 instance")
		return ctrl.Result{RequeueAfter: time.Minute}, nil
	}

	l.Info("=== ABOUT TO UPDATE STATUS - This will trigger reconcile loop again ===",
		"instanceID", createdInstanceInfo.InstanceID,
		"state", createdInstanceInfo.State)

	ec2Instance.Status.InstanceID = createdInstanceInfo.InstanceID
	ec2Instance.Status.State = createdInstanceInfo.State
	ec2Instance.Status.PublicIP = createdInstanceInfo.PublicIP
	ec2Instance.Status.PrivateIP = createdInstanceInfo.PrivateIP
	ec2Instance.Status.PublicDNS = createdInstanceInfo.PublicDNS
	ec2Instance.Status.PrivateDNS = createdInstanceInfo.PrivateDNS

	// The Reconcile function must return a ctrl.Result and an error.
	// Returning ctrl.Result{} with nil error means the reconciliation was successful
	// and no requeue is requested. If an error is returned, the controller will
	// automatically requeue the request for another attempt.
	// Sends Requeue ( bool ) and RequeueAfter ( time.Duration ).
	//return ctrl.Result{}, nil

	err = r.Status().Update(ctx, ec2Instance)
	if err != nil {
		l.Error(err, "Failed to update status")
		// Kubernetes will retry with backoff
		return ctrl.Result{}, err
	}

	l.Info("=== STATUS UPDATED - Reconcile loop will be triggered again ===")
	// Kubernetes will not retry - done, wait for next event
	return ctrl.Result{RequeueAfter: 1 * time.Second}, nil
}

func (r *EC2InstanceReconciler) reconcileDelete(ctx context.Context, ec2Instance *computev1.EC2Instance) (ctrl.Result, error) {
	l := logf.FromContext(ctx)
	l.Info("EC2Instance is being deleted")
	if ec2Instance.Status.InstanceID != "" {
		_, err := deleteEc2Instance(ctx, ec2Instance)
		if err != nil {
			if IsAWSConfigurationError(err) {
				l.Info("Could not terminate EC2 instance in AWS; removing finalizer because external cleanup cannot run", "reason", err.Error())
			} else {
				l.Error(err, "Failed to delete EC2 instance in AWS")
				return ctrl.Result{RequeueAfter: time.Minute}, nil
			}
		}
	}
	controllerutil.RemoveFinalizer(ec2Instance, ec2InstanceFinalizer)
	if err := r.Update(ctx, ec2Instance); err != nil {
		l.Error(err, "Failed to remove finalizer")
		return ctrl.Result{}, err
	}
	return ctrl.Result{}, nil
}

func (r *EC2InstanceReconciler) reportAWSConfigurationError(ctx context.Context, ec2Instance *computev1.EC2Instance, err error) (ctrl.Result, error) {
	if err == nil {
		return ctrl.Result{}, nil
	}
	if !stderrors.Is(err, ErrAWSCredentialsMissing) && !stderrors.Is(err, ErrAWSRegionMissing) {
		return ctrl.Result{}, err
	}
	logf.FromContext(ctx).Info("AWS configuration incomplete; will retry later", "reason", err.Error())
	ec2Instance.Status.State = "ConfigurationError"
	if statusErr := r.Status().Update(ctx, ec2Instance); statusErr != nil {
		logf.FromContext(ctx).Error(statusErr, "Failed to update status")
	}
	return ctrl.Result{RequeueAfter: awsConfigurationRequeueAfter}, nil
}

// SetupWithManager sets up the controller with the Manager.
func (r *EC2InstanceReconciler) SetupWithManager(mgr ctrl.Manager) error {
	return ctrl.NewControllerManagedBy(mgr).
		For(&computev1.EC2Instance{}).
		Named("ec2instance").
		Complete(r)
}
