package kafka

import (
	"context"
	"encoding/json"
	"errors"
	"order-service/config"
	errOrder "order-service/constants/error/order"
	"time"

	"github.com/IBM/sarama"
	"github.com/sirupsen/logrus"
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

func isPermanentMessageError(err error) bool {
	var syntaxErr *json.SyntaxError
	var unmarshalTypeErr *json.UnmarshalTypeError
	var timeParseErr *time.ParseError
	return errors.As(err, &syntaxErr) ||
		errors.As(err, &unmarshalTypeErr) ||
		errors.As(err, &timeParseErr) ||
		errors.Is(err, errOrder.ErrInvalidKafkaPayload) ||
		errors.Is(err, errOrder.ErrInvalidUUID) ||
		errors.Is(err, errOrder.ErrOrderNotFound) ||
		errors.Is(err, errOrder.ErrItemOutOfStock) ||
		errors.Is(err, errOrder.ErrItemNotAvailable) ||
		errors.Is(err, errOrder.ErrItemNotFound)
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

				if isPermanentMessageError(err) {
					logrus.Errorf("permanent error handling message on %s (partition=%d offset=%d): %v",
						message.Topic, message.Partition, message.Offset, err)
					break
				}

				logrus.Errorf("error handling message on %s (partition=%d offset=%d), attempt %d/%d: %v",
					message.Topic, message.Partition, message.Offset, attempt, maxRetry, err)
				if attempt == maxRetry {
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
				if isPermanentMessageError(err) {
					session.MarkMessage(message, err.Error())
					continue
				}
				logrus.Errorf("transient error handling message on %s (partition=%d offset=%d), leaving uncommitted for redelivery: %v",
					message.Topic, message.Partition, message.Offset, err)
				return err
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
