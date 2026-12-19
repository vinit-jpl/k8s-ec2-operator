package controller

import (
	"context"
	"errors"
	"os"
	"strings"
	"time"

	"github.com/aws/aws-sdk-go-v2/config"
	"github.com/aws/aws-sdk-go-v2/credentials"
	"github.com/aws/aws-sdk-go-v2/service/ec2"
)

const awsConfigurationRequeueAfter = 5 * time.Minute

var (
	// ErrAWSCredentialsMissing is returned when AWS_ACCESS_KEY_ID or AWS_SECRET_ACCESS_KEY is unset.
	ErrAWSCredentialsMissing = errors.New("AWS_ACCESS_KEY_ID and AWS_SECRET_ACCESS_KEY must be set in the operator environment")
	// ErrAWSRegionMissing is returned when the EC2Instance spec does not include a region.
	ErrAWSRegionMissing = errors.New("spec.region is required")
)

// IsAWSConfigurationError reports errors that will not succeed without changing configuration.
func IsAWSConfigurationError(err error) bool {
	return errors.Is(err, ErrAWSCredentialsMissing) || errors.Is(err, ErrAWSRegionMissing)
}

func validateAWSPrereqs(region string) error {
	if strings.TrimSpace(region) == "" {
		return ErrAWSRegionMissing
	}
	if os.Getenv("AWS_ACCESS_KEY_ID") == "" || os.Getenv("AWS_SECRET_ACCESS_KEY") == "" {
		return ErrAWSCredentialsMissing
	}
	return nil
}

func awsClient(region string) (*ec2.Client, error) {
	if err := validateAWSPrereqs(region); err != nil {
		return nil, err
	}

	accessKeyID := os.Getenv("AWS_ACCESS_KEY_ID")
	secretAccessKey := os.Getenv("AWS_SECRET_ACCESS_KEY")

	cfg, err := config.LoadDefaultConfig(
		context.TODO(),
		config.WithRegion(region),
		config.WithCredentialsProvider(credentials.NewStaticCredentialsProvider(accessKeyID, secretAccessKey, "")),
	)
	if err != nil {
		return nil, err
	}

	return ec2.NewFromConfig(cfg), nil
}