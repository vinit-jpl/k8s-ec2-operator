package controller

import (
	"context"
	"fmt"
	"time"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/service/ec2"
	ec2types "github.com/aws/aws-sdk-go-v2/service/ec2/types"
	computev1 "github.com/vinit-jpl/k8s-ec2-operator/api/v1"
	"sigs.k8s.io/controller-runtime/pkg/log"
)

func createEc2instance(ec2Instance *computev1.EC2Instance) (createdInstanceInfo *computev1.CreatedInstanceInfo, err error) {

	l := log.Log.WithName("createEc2Instance")

	l.Info("=== STARTING EC2 INSTANCE CREATION ===",
		"ami", ec2Instance.Spec.AMIID,
		"instanceType", ec2Instance.Spec.InstanceType,
		"region", ec2Instance.Spec.Region)

	//create the client for ec2 instance
	ec2Client, err := awsClient(ec2Instance.Spec.Region)
	if err != nil {
		return nil, err
	}

	// create the input from the run instances
	runInput := &ec2.RunInstancesInput{
		ImageId:      aws.String(ec2Instance.Spec.AMIID),
		InstanceType: ec2types.InstanceType(ec2Instance.Spec.InstanceType),
		KeyName:      aws.String(ec2Instance.Spec.KeyPair),
		SubnetId:     aws.String(ec2Instance.Spec.Subnet),
		MinCount:     aws.Int32(1),
		MaxCount:     aws.Int32(1),
		TagSpecifications: []ec2types.TagSpecification{
			{
				ResourceType: ec2types.ResourceTypeInstance,
				Tags:         ec2InstanceTags(ec2Instance),
			},
		},
	}

	l.Info("=== CALLING AWS RUNINSTANCES API ===")
	// run the instances
	result, err := ec2Client.RunInstances(context.TODO(), runInput)
	if err != nil {
		l.Error(err, "Failed to create EC2 instance")
		return nil, fmt.Errorf("Failed to create EC2 instance: %w", err)
	}

	if len(result.Instances) == 0 {
		l.Error(nil, "No instances returned in RunInstancesOutput")
		// return nil, fmt.Errorf("No instances returned in RunInstancesOutput")
		fmt.Println("No instances returned in RunInstancesOutput")
		return nil, nil
	}

	/*
		till here, the instance is created and we have
		instance id, private dns and ip, instance type and image id
	*/

	inst := result.Instances[0]
	l.Info("=== EC2 INSTANCE CREATED SUCCESSSFULLY", "INSTANCE ID", *inst.InstanceId)

	// now we need to wait for the instance to be running and then get the public ip and dns
	l.Info("=== WAITING FOR THE ISNTANCE TO BE RUNNING ===")

	runWaiter := ec2.NewInstanceRunningWaiter(ec2Client)
	maxWaitTime := 3 * time.Minute

	err = runWaiter.Wait(context.TODO(), &ec2.DescribeInstancesInput{
		InstanceIds: []string{*inst.InstanceId},
	}, maxWaitTime)

	if err != nil {
		l.Error(err, "Failed to wait for instance to be running")
		return nil, fmt.Errorf("Failed to wait for instance to be running: %w", err)
	}

	/*
		After creating the instance, we waited and now we describe to
		1. get the public ip and dns as it takes some time for it
		2. getting the state of the instance

		we do this so we can send the instance's state to the status of the custom resource

	*/

	l.Info("=== CALLING AWS DescribeInstances API TO GET THE INSTANCE DETAILS ===")
	describeInput := &ec2.DescribeInstancesInput{
		InstanceIds: []string{*inst.InstanceId},
	}

	describeResult, err := ec2Client.DescribeInstances(context.TODO(), describeInput)
	if err != nil {
		l.Error(err, "Failed to describe the EC2 instance")
		return nil, fmt.Errorf("Failed to describe the EC2 isntance: %w", err)
	}

	fmt.Println("Describe result", "public ip", *describeResult.Reservations[0].Instances[0].PublicDnsName, "state", describeResult.Reservations[0].Instances[0].State.Name)

	/*
		you get "invalid memory address or nil pointer dereference" here if any of the following are true
		- result.Instances is nil or length 0
		- any of the pointer fields (eg: PublicIpAddress, PrivateIpAddress etc) are nil

		to avoid this always check for nil and length before dereferencing:
	*/

	// wait for a bit to allow instances field to be populated
	fmt.Printf("Private IP of the instance: %v", derefString(inst.PrivateIpAddress))
	fmt.Printf("stateof the instance %v", describeResult.Reservations[0].Instances[0].State.Name)
	fmt.Printf("Private DNS of the instance: %v", derefString(inst.PrivateDnsName))
	fmt.Printf("Instance ID of the instance: %v", derefString(inst.InstanceId))
	fmt.Printf("Instance type of the instance: %v", inst.InstanceType)
	fmt.Printf("Image ID of the instance: %v", derefString(inst.ImageId))
	fmt.Printf("Key name of the instance: %v", derefString(inst.KeyName))

	// block until the instance is running
	//blockUntilInstanceRunning(ctx, ec2Instance.Status.InstanceID, ec2Instance)

	// get the instance details safely (public IP/DNS might be nil for private subnets)
	instance := describeResult.Reservations[0].Instances[0]
	createdInstanceInfo = &computev1.CreatedInstanceInfo{
		InstanceID: *inst.InstanceId,
		State:      string(instance.State.Name),
		/*
			we dereference the string pointer here because the aws sdk returns fields like publicIpAddress as *string
			this is to distinguish between an empty string and a missing value(nil). To safely get the actual string
			we use the deferSttring helper, which returns the string if the pointer is not nil, or "<nil>" otherwise.

		*/
		PublicIP:   derefString(instance.PublicIpAddress),
		PrivateIP:  derefString(instance.PrivateIpAddress),
		PublicDNS:  derefString(instance.PublicDnsName),
		PrivateDNS: derefString(instance.PrivateDnsName),
	}

	l.Info("=== EC2 INSTANCE CREATION COMPLETED === ",
		"instanceID", createdInstanceInfo.InstanceID,
		"state", createdInstanceInfo.State,
		"publicIP", createdInstanceInfo.PublicIP)

	return createdInstanceInfo, nil

}

func derefString(str *string) string {
	if str != nil {
		return *str
	}

	return "<nil>"
}

// ec2InstanceTags builds EC2 tags for RunInstances. The AWS console "Name" column uses the Name tag.
func ec2InstanceTags(ec2Instance *computev1.EC2Instance) []ec2types.Tag {
	tagMap := map[string]string{"Name": ec2Instance.Name}
	for k, v := range ec2Instance.Spec.Tags {
		tagMap[k] = v
	}
	tags := make([]ec2types.Tag, 0, len(tagMap))
	for k, v := range tagMap {
		tags = append(tags, ec2types.Tag{
			Key:   aws.String(k),
			Value: aws.String(v),
		})
	}
	return tags
}
