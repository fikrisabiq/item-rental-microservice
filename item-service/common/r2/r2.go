package r2

import (
	"bytes"
	"context"
	"fmt"
	"net/http"
	"strings"
	"time"

	"github.com/aws/aws-sdk-go-v2/aws"
	awsConfig "github.com/aws/aws-sdk-go-v2/config"
	"github.com/aws/aws-sdk-go-v2/credentials"
	"github.com/aws/aws-sdk-go-v2/service/s3"
	"github.com/sirupsen/logrus"
)

type R2Config struct {
	AccountID       string
	AccessKeyID     string
	SecretAccessKey string
	BucketName      string
	PublicURL       string
}

type R2Client struct {
	config R2Config
	client *s3.Client
}

type IR2Client interface {
	UploadFile(ctx context.Context, filename string, data []byte) (string, error)
	DeleteFile(ctx context.Context, key string) error
	ExtractObjectKey(fileURL string) (string, bool)
}

func NewR2Client(cfg R2Config) (IR2Client, error) {
	awsCfg, err := awsConfig.LoadDefaultConfig(
		context.Background(),
		awsConfig.WithCredentialsProvider(
			credentials.NewStaticCredentialsProvider(cfg.AccessKeyID, cfg.SecretAccessKey, ""),
		),
		awsConfig.WithRegion("auto"),
	)
	if err != nil {
		logrus.Errorf("failed to load cloudflare r2 config: %v", err)
		return nil, err
	}

	endpoint := fmt.Sprintf("https://%s.r2.cloudflarestorage.com", cfg.AccountID)
	s3Client := s3.NewFromConfig(awsCfg, func(o *s3.Options) {
		o.BaseEndpoint = aws.String(endpoint)
		o.UsePathStyle = true
	})

	return &R2Client{
		config: cfg,
		client: s3Client,
	}, nil
}

func (r *R2Client) UploadFile(ctx context.Context, filename string, data []byte) (string, error) {
	if r.config.AccountID == "" || r.config.AccessKeyID == "" || r.config.SecretAccessKey == "" || r.config.BucketName == "" {
		return "", fmt.Errorf("cloudflare r2 is not configured")
	}
	if strings.TrimSpace(r.config.PublicURL) == "" {
		return "", fmt.Errorf("cloudflare r2 publicURL is not configured")
	}

	const timeoutInSeconds = 60

	uploadCtx, cancel := context.WithTimeout(ctx, time.Duration(timeoutInSeconds)*time.Second)
	defer cancel()

	cleanKey := strings.TrimLeft(filename, "/")
	contentType := http.DetectContentType(data)

	_, err := r.client.PutObject(uploadCtx, &s3.PutObjectInput{
		Bucket:      aws.String(r.config.BucketName),
		Key:         aws.String(cleanKey),
		Body:        bytes.NewReader(data),
		ContentType: aws.String(contentType),
	})
	if err != nil {
		logrus.Errorf("failed to upload file to cloudflare r2: %v", err)
		return "", err
	}

	return fmt.Sprintf("%s/%s", strings.TrimRight(strings.TrimSpace(r.config.PublicURL), "/"), cleanKey), nil
}

func (r *R2Client) DeleteFile(ctx context.Context, key string) error {
	if r.config.AccountID == "" || r.config.AccessKeyID == "" || r.config.SecretAccessKey == "" || r.config.BucketName == "" {
		return fmt.Errorf("cloudflare r2 is not configured")
	}

	const timeoutInSeconds = 30

	deleteCtx, cancel := context.WithTimeout(ctx, time.Duration(timeoutInSeconds)*time.Second)
	defer cancel()

	cleanKey := strings.TrimLeft(key, "/")
	if cleanKey == "" {
		return nil
	}
	_, err := r.client.DeleteObject(deleteCtx, &s3.DeleteObjectInput{
		Bucket: aws.String(r.config.BucketName),
		Key:    aws.String(cleanKey),
	})
	if err != nil {
		logrus.Errorf("failed to delete file from cloudflare r2: %v", err)
		return err
	}

	return nil
}

func (r *R2Client) ExtractObjectKey(fileURL string) (string, bool) {
	trimmed := strings.TrimSpace(fileURL)
	if trimmed == "" {
		return "", false
	}

	if r.config.PublicURL != "" {
		prefix := strings.TrimRight(r.config.PublicURL, "/") + "/"
		if strings.HasPrefix(trimmed, prefix) {
			key := strings.TrimLeft(strings.TrimPrefix(trimmed, prefix), "/")
			return key, key != ""
		}
	}

	if r.config.AccountID != "" && r.config.BucketName != "" {
		prefix := fmt.Sprintf("https://%s.r2.cloudflarestorage.com/%s/", r.config.AccountID, r.config.BucketName)
		if strings.HasPrefix(trimmed, prefix) {
			key := strings.TrimLeft(strings.TrimPrefix(trimmed, prefix), "/")
			return key, key != ""
		}
	}

	return "", false
}
