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
	"fmt"

	"k8s.io/apimachinery/pkg/api/errors"
	"k8s.io/apimachinery/pkg/runtime"
	ctrl "sigs.k8s.io/controller-runtime"
	"sigs.k8s.io/controller-runtime/pkg/client"
	logf "sigs.k8s.io/controller-runtime/pkg/log"

	computev1 "github.com/vinit-jpl/k8s-ec2-operator/api/v1"
)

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

	l.Info("Reconciling EC2Instance", "Name", ec2Instance.Name)
	fmt.Println("I got a request for an ec2 instance in the namespace", req.NamespacedName)
	fmt.Println("Instance type is", ec2Instance.Spec.InstanceType)
	fmt.Println("Ami ID is ", ec2Instance.Spec.AMIID)
	fmt.Println("Subnet is ", ec2Instance.Spec.Subnet)
	fmt.Println("Tags are", ec2Instance.Spec.Tags)
	fmt.Println("Storage is ", ec2Instance.Spec.Storage)
	l.Info("Reconciled EC2Instance", "Name", ec2Instance.Name)

	return ctrl.Result{}, nil
}

// SetupWithManager sets up the controller with the Manager.
func (r *EC2InstanceReconciler) SetupWithManager(mgr ctrl.Manager) error {
	return ctrl.NewControllerManagedBy(mgr).
		For(&computev1.EC2Instance{}).
		Named("ec2instance").
		Complete(r)
}
