package kafka

import (
	"errors"
	"time"

	"github.com/IBM/sarama"
	"github.com/sirupsen/logrus"
	configApp "payment-service/config"
)

type Kafka struct {
	brokers []string
}

type IKafka interface {
	ProduceMessage(string, []byte) error
}

func NewKafkaProducer(brokers []string) IKafka {
	return &Kafka{
		brokers: brokers,
	}
}

func (k *Kafka) ProduceMessage(topic string, data []byte) error {
	if len(k.brokers) == 0 {
		return errors.New("kafka brokers are not configured")
	}
	if topic == "" {
		return errors.New("kafka topic is required")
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
		return err
	}
	defer func(p sarama.SyncProducer) {
		if closeErr := p.Close(); closeErr != nil {
			logrus.Errorf("Failed to close producer: %v", closeErr)
		}
	}(producer)

	message := &sarama.ProducerMessage{
		Topic:   topic,
		Headers: nil,
		Value:   sarama.ByteEncoder(data),
	}

	partition, offset, err := producer.SendMessage(message)
	if err != nil {
		logrus.Errorf("Failed to produce message to kafka: %v", err)
		return err
	}

	logrus.Infof("Message is stored in topic(%s)/partition(%d)/offset(%d)\n", topic, partition, offset)
	return nil
}
