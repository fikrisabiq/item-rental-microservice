package kafka

import (
	"context"
	"encoding/json"
	"fmt"
	errOrder "order-service/constants/error/order"
	"order-service/domain/dto"
	"order-service/services"
	"runtime/debug"

	"github.com/IBM/sarama"
	"github.com/sirupsen/logrus"
)

const PaymentTopic = "payment-service-callback"

type PaymentKafka struct {
	service services.IServiceRegistry
}

type IPaymentKafka interface {
	HandlePayment(context.Context, *sarama.ConsumerMessage) error
}

func NewPaymentKafka(service services.IServiceRegistry) IPaymentKafka {
	return &PaymentKafka{service: service}
}

func (p *PaymentKafka) HandlePayment(ctx context.Context, message *sarama.ConsumerMessage) (err error) {
	defer func() {
		if r := recover(); r != nil {
			logrus.Errorf("recovered from panic while handling payment message: %v\n%s", r, debug.Stack())
			err = fmt.Errorf("%w: panic recovered: %v", errOrder.ErrInvalidKafkaPayload, r)
		}
	}()

	var body dto.PaymentContent
	err = json.Unmarshal(message.Value, &body)
	if err != nil {
		logrus.Errorf("failed to unmarshal message: %v", err)
		return fmt.Errorf("%w: %v", errOrder.ErrInvalidKafkaPayload, err)
	}

	data := body.Body.Data
	err = p.service.GetOrder().HandlePayment(ctx, &data)
	if err != nil {
		logrus.Errorf("failed to handle payment: %v", err)
		return err
	}

	logrus.Infof("success handle payment")
	return nil
}
