// Package broker отправляет события в RabbitMQ и читает их, сохраняя trace id в заголовках.
package broker

import (
	"context"
	"crypto/rand"
	"encoding/json"
	"fmt"
	"log"
	"sync"
	"time"

	amqp "github.com/rabbitmq/amqp091-go"
	"go.opentelemetry.io/otel"
	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/codes"
	"go.opentelemetry.io/otel/trace"

	"arena/internal/events"
	"arena/internal/platform"
)

var tracer = otel.Tracer("arena/broker")

// Broker держит соединение с RabbitMQ.
type Broker struct {
	source  string
	conn    *amqp.Connection
	channel *amqp.Channel
	mu      sync.Mutex // канал AMQP нельзя использовать из нескольких горутин сразу
}

// headers связывает заголовки AMQP с OpenTelemetry.
type headers amqp.Table

func (h headers) Get(key string) string { value, _ := h[key].(string); return value }
func (h headers) Set(key, value string) { h[key] = value }
func (h headers) Keys() []string {
	keys := make([]string, 0, len(h))
	for key := range h {
		keys = append(keys, key)
	}
	return keys
}

// Connect подключается к RabbitMQ, при неудаче повторяет попытки в течение минуты.
func Connect(source string) *Broker {
	url := platform.Env("RABBIT_URL", "amqp://guest:guest@localhost:5672/")
	var err error
	for attempt := 1; attempt <= 30; attempt++ {
		var conn *amqp.Connection
		if conn, err = amqp.Dial(url); err == nil {
			channel, err := conn.Channel()
			if err != nil {
				log.Fatal(err)
			}
			if err := channel.ExchangeDeclare(events.Exchange, "topic", true, false, false, false, nil); err != nil {
				log.Fatal(err)
			}
			// соединение потеряно: завершаемся, Docker перезапустит контейнер (restart: unless-stopped)
			go func() {
				if reason := <-conn.NotifyClose(make(chan *amqp.Error, 1)); reason != nil {
					log.Fatalf("соединение с RabbitMQ потеряно: %v", reason)
				}
			}()
			log.Print("подключение к RabbitMQ выполнено")
			return &Broker{source: source, conn: conn, channel: channel}
		}
		log.Printf("RabbitMQ недоступен, попытка %d: %v", attempt, err)
		time.Sleep(2 * time.Second)
	}
	log.Fatalf("RabbitMQ: %v", err)
	return nil
}

// Publish отправляет событие всем, кто на него подписан.
func (b *Broker) Publish(ctx context.Context, eventType string, payload any) {
	ctx, span := tracer.Start(ctx, events.Exchange+"/"+eventType+" send",
		trace.WithSpanKind(trace.SpanKindProducer), trace.WithAttributes(attribute.String("messaging.system", "rabbitmq")))
	defer span.End()

	raw, err := json.Marshal(payload)
	if err == nil {
		raw, err = json.Marshal(events.Envelope{
			Metadata: events.Metadata{EventID: NewID(), Timestamp: time.Now(), Source: b.source, EventType: eventType},
			Payload:  raw,
		})
	}
	if err == nil {
		table := amqp.Table{}
		otel.GetTextMapPropagator().Inject(ctx, headers(table))
		b.mu.Lock()
		err = b.channel.PublishWithContext(ctx, events.Exchange, eventType, false, false,
			amqp.Publishing{ContentType: "application/json", Headers: table, Body: raw})
		b.mu.Unlock()
	}
	if err != nil {
		span.SetStatus(codes.Error, err.Error())
		log.Printf("событие %s не отправлено: %v", eventType, err)
	}
}

// Consume создаёт очередь, подписывает её на ключ и вызывает handler для каждого события.
func (b *Broker) Consume(queue, routingKey string, handler func(context.Context, events.Envelope) error) {
	channel, err := b.conn.Channel()
	if err != nil {
		log.Fatal(err)
	}
	if _, err = channel.QueueDeclare(queue, true, false, false, false, nil); err != nil {
		log.Fatal(err)
	}
	if err = channel.QueueBind(queue, routingKey, events.Exchange, false, nil); err != nil {
		log.Fatal(err)
	}
	messages, err := channel.Consume(queue, "", false, false, false, false, nil)
	if err != nil {
		log.Fatal(err)
	}
	go func() {
		for message := range messages {
			b.handle(queue, message, handler)
		}
	}()
	log.Printf("очередь %s подписана на %s", queue, routingKey)
}

func (b *Broker) handle(queue string, message amqp.Delivery, handler func(context.Context, events.Envelope) error) {
	ctx := context.Background()
	if message.Headers != nil {
		ctx = otel.GetTextMapPropagator().Extract(ctx, headers(message.Headers))
	}
	ctx, span := tracer.Start(ctx, queue+" receive",
		trace.WithSpanKind(trace.SpanKindConsumer), trace.WithAttributes(attribute.String("messaging.system", "rabbitmq")))
	defer span.End()

	var envelope events.Envelope
	err := json.Unmarshal(message.Body, &envelope)
	if err == nil {
		err = handler(ctx, envelope)
	}
	if err != nil {
		span.SetStatus(codes.Error, err.Error())
		log.Printf("ошибка обработки %s: %v", message.RoutingKey, err)
		_ = message.Nack(false, false)
		return
	}
	_ = message.Ack(false)
}

// NewID возвращает случайный UUID версии 4.
func NewID() string {
	var b [16]byte
	_, _ = rand.Read(b[:])
	b[6], b[8] = b[6]&0x0f|0x40, b[8]&0x3f|0x80
	return fmt.Sprintf("%x-%x-%x-%x-%x", b[0:4], b[4:6], b[6:8], b[8:10], b[10:])
}
