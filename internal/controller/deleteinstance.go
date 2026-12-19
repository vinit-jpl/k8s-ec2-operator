package controller

import (
	"context"
	"time"

	"github.com/aws/aws-sdk-go-v2/service/ec2"
	computev1 "github.com/vinit-jpl/k8s-ec2-operator/api/v1"
	"sigs.k8s.io/controller-runtime/pkg/log"
)

func deleteEc2Instance(ctx context.Context, ec2Instance *computev1.EC2Instance) (bool, error) {

	l := log.FromContext(ctx)

	if ec2Instance.Status.InstanceID == "" {
		l.Info("No EC2 instance ID in status; skipping AWS terminate")
		return true, nil
	}
	
	l.Info("Deleting EC2 Instance", "Instance ID", ec2Instance.Status.InstanceID)

	// create the client for ec2 instance
	ec2Client, err := awsClient(ec2Instance.Spec.Region)
	if err != nil {
		return false, err
	}

	// terminate the instance
	terminateResult, err := ec2Client.TerminateInstances(ctx, &ec2.TerminateInstancesInput{
		InstanceIds: []string{ec2Instance.Status.InstanceID},
	})

	if err != nil {
		l.Error(err, "Failed to terminate EC2 instance")
		return false, err
	}

	l.Info("Instance termination initiated",
		"instanceID", ec2Instance.Status.InstanceID,
		"currentState", terminateResult.TerminatingInstances[0].CurrentState.Name)

	// Use the AWS SDK v2 waiter to efficiently wait for instance termination
	// The waiter uses exponential backoff and is more efficient than manual polling
	waiter := ec2.NewInstanceTerminatedWaiter(ec2Client)

	// Configure waiter options
	maxWaitTime := 5 * time.Minute // Maximum time to wait for termination
	waitParams := &ec2.DescribeInstancesInput{
		InstanceIds: []string{ec2Instance.Status.InstanceID},
	}

	l.Info("Waiting for instance to be terminated",
		"instanceID", ec2Instance.Status.InstanceID,
		"maxWaitTime", maxWaitTime)

	// Wait for the instance to be terminated
	err = waiter.Wait(ctx, waitParams, maxWaitTime)

	if err != nil {
		l.Error(err, "Failed while waiting for instance termination",
			"instanceID", ec2Instance.Status.InstanceID)
		return false, err
	}

	l.Info("EC2 instance successfully terminated", "instanceID", ec2Instance.Status.InstanceID)
	return true, nil

}
