package kafka

import (
	"order-service/config"
	"order-service/controllers/kafka"
	"strings"
)

type Kafka struct {
	consumer *ConsumerGroup
	kafka    kafka.IKafkaRegistry
}

type IKafka interface {
	Register()
}

func NewKafkaConsumer(consumer *ConsumerGroup, kafka kafka.IKafkaRegistry) IKafka {
	return &Kafka{consumer: consumer, kafka: kafka}
}

func (k *Kafka) Register() {
	k.paymentHandler()
}

func (k *Kafka) paymentHandler() {
	for _, topic := range config.Config.Kafka.Topics {
		trimmed := strings.TrimSpace(topic)
		if trimmed == "" {
			continue
		}
		k.consumer.RegisterHandler(TopicName(trimmed), k.kafka.GetPayment().HandlePayment)
	}
}
