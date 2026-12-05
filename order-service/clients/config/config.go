package config

import (
	"net/http"
	"strings"
	"time"
)

type ClientConfig struct {
	client               *http.Client
	baseURL              string
	signatureKey         string
	internalSignatureKey string
}

type IClientConfig interface {
	Client() *http.Client
	BaseURL() string
	SignatureKey() string
	InternalSignatureKey() string
}

type Option func(*ClientConfig)

func NewClientConfig(options ...Option) IClientConfig {
	clientConfig := &ClientConfig{
		client: &http.Client{
			Timeout: 10 * time.Second,
		},
	}
	for _, option := range options {
		option(clientConfig)
	}
	return clientConfig
}

func (c *ClientConfig) Client() *http.Client {
	return c.client
}

func (c *ClientConfig) BaseURL() string {
	return c.baseURL
}

func (c *ClientConfig) SignatureKey() string {
	return c.signatureKey
}

func (c *ClientConfig) InternalSignatureKey() string {
	return c.internalSignatureKey
}

func WithBaseURL(baseURL string) Option {
	return func(c *ClientConfig) {
		c.baseURL = strings.TrimRight(strings.TrimSpace(baseURL), "/")
	}
}

func WithSignatureKey(signatureKey string) Option {
	return func(c *ClientConfig) {
		c.signatureKey = signatureKey
	}
}

func WithInternalSignatureKey(internalSignatureKey string) Option {
	return func(c *ClientConfig) {
		c.internalSignatureKey = internalSignatureKey
	}
}
