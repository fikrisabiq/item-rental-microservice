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
	mu       sync.Mutex
	producer sarama.SyncProducer
}

type IKafka interface {
	ProduceMessage(string, []byte) error
	Close() error
}

func NewKafkaProducer(brokers []string) IKafka {
	return &Kafka{
		brokers: brokers,
	}
}

func (k *Kafka) getOrCreateProducer() (sarama.SyncProducer, error) {
	k.mu.Lock()
	defer k.mu.Unlock()

	if k.producer != nil {
		return k.producer, nil
	}

	config := sarama.NewConfig()
	config.Producer.Return.Successes = true
	config.Producer.RequiredAcks = sarama.WaitForAll
	config.Producer.Retry.Max = configApp.Config.Kafka.MaxRetry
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
	return k.producer, nil
}

func (k *Kafka) resetProducer(failed sarama.SyncProducer) {
	k.mu.Lock()
	defer k.mu.Unlock()

	if k.producer == failed && failed != nil {
		if err := failed.Close(); err != nil {
			logrus.Errorf("Failed to close producer: %v", err)
		}
		k.producer = nil
	}
}

func (k *Kafka) ProduceMessage(topic string, data []byte) error {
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
	defer k.mu.Unlock()

	if k.producer == nil {
		return nil
	}
	err := k.producer.Close()
	k.producer = nil
	return err
}
