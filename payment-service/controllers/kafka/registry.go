package kafka

type Registry struct {
	producer IKafka
}

type IKafkaRegistry interface {
	GetKafkaProducer() IKafka
}

func NewKafkaRegistry(brokers []string) IKafkaRegistry {
	return &Registry{
		producer: NewKafkaProducer(brokers),
	}
}

func (r *Registry) GetKafkaProducer() IKafka {
	return r.producer
}
