package kafka

import (
	"errors"
	"sync"
	"time"

	"github.com/IBM/sarama"
	"github.com/sirupsen/logrus"
	configApp "payment-service/config"
)

type Kafka struct {
	brokers  []string
	mu       sync.RWMutex
	producer sarama.SyncProducer
	closed   bool
}

type IKafka interface {
	ProduceMessage(string, []byte) error
	ProduceMessageWithKey(string, string, []byte) error
	Close() error
}

func NewKafkaProducer(brokers []string) IKafka {
	return &Kafka{
		brokers: brokers,
	}
}

func (k *Kafka) getOrCreateProducer() (sarama.SyncProducer, error) {
	k.mu.RLock()
	if k.closed {
		k.mu.RUnlock()
		return nil, errors.New("kafka producer is closed")
	}
	if k.producer != nil {
		p := k.producer
		k.mu.RUnlock()
		return p, nil
	}
	k.mu.RUnlock()

	k.mu.Lock()
	defer k.mu.Unlock()

	if k.closed {
		return nil, errors.New("kafka producer is closed")
	}
	if k.producer != nil {
		return k.producer, nil
	}

	config := sarama.NewConfig()
	config.Producer.Return.Successes = true
	config.Producer.RequiredAcks = sarama.WaitForAll
	maxRetry := configApp.Config.Kafka.MaxRetry
	if maxRetry <= 0 {
		maxRetry = 3
	}
	config.Producer.Retry.Max = maxRetry
	if configApp.Config.Kafka.TimeoutInMS > 0 {
		timeout := time.Duration(configApp.Config.Kafka.TimeoutInMS) * time.Millisecond
		config.Net.DialTimeout = timeout
		config.Net.ReadTimeout = timeout
		config.Net.WriteTimeout = timeout
	}

	producer, err := sarama.NewSyncProducer(k.brokers, config)
	if err != nil {
		logrus.Errorf("Failed to create producer: %v", err)
		return nil, err
	}
	k.producer = producer
	return producer, nil
}

func (k *Kafka) resetProducer(failed sarama.SyncProducer) {
	k.mu.Lock()
	if k.producer == failed && failed != nil {
		k.producer = nil
		k.mu.Unlock()
		if err := failed.Close(); err != nil {
			logrus.Errorf("Failed to close producer: %v", err)
		}
		return
	}
	k.mu.Unlock()
}

func (k *Kafka) ProduceMessage(topic string, data []byte) error {
	return k.ProduceMessageWithKey(topic, "", data)
}

func (k *Kafka) ProduceMessageWithKey(topic, key string, data []byte) error {
	if len(k.brokers) == 0 {
		return errors.New("kafka brokers are not configured")
	}
	if topic == "" {
		return errors.New("kafka topic is required")
	}

	producer, err := k.getOrCreateProducer()
	if err != nil {
		return err
	}

	message := &sarama.ProducerMessage{
		Topic:   topic,
		Headers: nil,
		Value:   sarama.ByteEncoder(data),
	}
	if key != "" {
		message.Key = sarama.StringEncoder(key)
	}

	partition, offset, err := producer.SendMessage(message)
	if err != nil {
		logrus.Errorf("Failed to produce message to kafka: %v", err)
		k.resetProducer(producer)
		return err
	}

	logrus.Infof("Message is stored in topic(%s)/partition(%d)/offset(%d)", topic, partition, offset)
	return nil
}

func (k *Kafka) Close() error {
	k.mu.Lock()
	k.closed = true
	producer := k.producer
	k.producer = nil
	k.mu.Unlock()

	if producer == nil {
		return nil
	}
	return producer.Close()
}
