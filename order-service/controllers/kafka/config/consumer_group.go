package kafka

import (
	"context"
	"github.com/IBM/sarama"
	"github.com/sirupsen/logrus"
	"order-service/config"
	"time"
)

type (
	TopicName string
	Handler   func(ctx context.Context, message *sarama.ConsumerMessage) error
)

type ConsumerGroup struct {
	handler map[TopicName]Handler
}

func NewConsumerGroup() *ConsumerGroup {
	return &ConsumerGroup{handler: make(map[TopicName]Handler)}
}

func (c *ConsumerGroup) Setup(sarama sarama.ConsumerGroupSession) error {
	logrus.Infof("Setup consumer group")
	return nil
}

func (c *ConsumerGroup) Cleanup(sarama sarama.ConsumerGroupSession) error {
	logrus.Infof("Cleanup consumer group")
	return nil
}

func (c *ConsumerGroup) ConsumeClaim(session sarama.ConsumerGroupSession, claim sarama.ConsumerGroupClaim) error {
	messages := claim.Messages()
	for {
		select {
		case message, ok := <-messages:
			if !ok {
				return nil
			}
			handler, exists := c.handler[TopicName(message.Topic)]
			if !exists {
				logrus.Errorf("handler for topic %s not found", message.Topic)
				session.MarkMessage(message, "no handler registered")
				continue
			}

			var err error
			maxRetry := config.Config.Kafka.MaxRetry
			if maxRetry < 1 {
				maxRetry = 1
			}
			backoff := time.Duration(config.Config.Kafka.BackOffTimeInMs) * time.Millisecond

			for attempt := 1; attempt <= maxRetry; attempt++ {
				err = handler(session.Context(), message)
				if err == nil {
					break
				}

				logrus.Errorf("error handling message on %s, attempt %d: %v", message.Topic, attempt, err)
				if attempt == maxRetry {
					logrus.Errorf("max retry reached, message will be skipped")
					break
				}
				if backoff > 0 {
					select {
					case <-session.Context().Done():
						return session.Context().Err()
					case <-time.After(backoff):
					}
				}
			}

			if err != nil {
				logrus.Errorf("error handling message on %s: %v", message.Topic, err)
				session.MarkMessage(message, err.Error())
				continue
			}
			session.MarkMessage(message, time.Now().UTC().String())
		case <-session.Context().Done():
			return nil
		}
	}
}

func (c *ConsumerGroup) RegisterHandler(topic TopicName, handler Handler) {
	c.handler[topic] = handler
	logrus.Infof("register handler for topic %s", topic)
}
