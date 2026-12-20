// Package platform: общее для всех сервисов. Метрики, трассировки, HTTP-сервер и его остановка.
package platform

import (
	"context"
	"encoding/json"
	"errors"
	"log"
	"net/http"
	"os"
	"os/signal"
	"strconv"
	"syscall"
	"time"

	"github.com/prometheus/client_golang/prometheus"
	"github.com/prometheus/client_golang/prometheus/promauto"
	"github.com/prometheus/client_golang/prometheus/promhttp"
	"go.opentelemetry.io/contrib/instrumentation/net/http/otelhttp"
	"go.opentelemetry.io/otel"
	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/exporters/otlp/otlptrace/otlptracehttp"
	"go.opentelemetry.io/otel/propagation"
	"go.opentelemetry.io/otel/sdk/resource"
	sdktrace "go.opentelemetry.io/otel/sdk/trace"
)

var httpRequests = promauto.NewHistogramVec(prometheus.HistogramOpts{
	Name:    "http_server_requests_seconds",
	Help:    "Длительность HTTP-запросов.",
	Buckets: []float64{.0005, .001, .0025, .005, .01, .025, .05, .1, .25, .5, 1},
}, []string{"method", "uri", "status"})

// Env возвращает переменную окружения или значение по умолчанию.
func Env(name, fallback string) string {
	if value := os.Getenv(name); value != "" {
		return value
	}
	return fallback
}

// EnvInt то же самое для чисел.
func EnvInt(name string, fallback int) int {
	if value, err := strconv.Atoi(os.Getenv(name)); err == nil {
		return value
	}
	return fallback
}

// InitTracing включает отправку трассировок в Tempo по протоколу OTLP.
func InitTracing(service string) {
	exporter, err := otlptracehttp.New(context.Background(),
		otlptracehttp.WithEndpointURL(Env("TRACES_URL", "http://localhost:4318/v1/traces")))
	if err != nil {
		log.Fatalf("трассировки: %v", err)
	}
	otel.SetTracerProvider(sdktrace.NewTracerProvider(
		sdktrace.WithBatcher(exporter, sdktrace.WithBatchTimeout(time.Duration(EnvInt("TRACES_DELAY_MS", 5000))*time.Millisecond)),
		sdktrace.WithResource(resource.NewSchemaless(attribute.String("service.name", service))),
	))
	// trace id передаётся между сервисами в заголовке traceparent (стандарт W3C)
	otel.SetTextMapPropagator(propagation.TraceContext{})
}

type statusWriter struct {
	http.ResponseWriter
	status int
}

func (w *statusWriter) WriteHeader(status int) {
	w.status = status
	w.ResponseWriter.WriteHeader(status)
}

func (w *statusWriter) Unwrap() http.ResponseWriter { return w.ResponseWriter }

// Handle регистрирует обработчик и добавляет к нему метрики и трассировку.
func Handle(mux *http.ServeMux, method, path string, handler http.HandlerFunc) {
	measured := func(w http.ResponseWriter, r *http.Request) {
		start := time.Now()
		sw := &statusWriter{ResponseWriter: w, status: http.StatusOK}
		handler(sw, r)
		httpRequests.WithLabelValues(method, path, strconv.Itoa(sw.status)).Observe(time.Since(start).Seconds())
	}
	name := "http " + method + " " + path
	mux.Handle(method+" "+path, otelhttp.NewHandler(http.HandlerFunc(measured), name))
}

// JSON отправляет ответ в формате JSON.
func JSON(w http.ResponseWriter, status int, body any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(body)
}

// Run запускает HTTP-сервер с /health и /metrics и ждёт сигнала остановки от Docker.
func Run(port string, mux *http.ServeMux) {
	mux.HandleFunc("GET /health", func(w http.ResponseWriter, _ *http.Request) {
		JSON(w, http.StatusOK, map[string]string{"status": "UP"})
	})
	mux.Handle("GET /metrics", promhttp.Handler())

	server := &http.Server{Addr: ":" + port, Handler: mux, ReadHeaderTimeout: 5 * time.Second}
	go func() {
		log.Printf("HTTP-сервер слушает порт %s", port)
		if err := server.ListenAndServe(); !errors.Is(err, http.ErrServerClosed) {
			log.Fatal(err)
		}
	}()

	stop, cancel := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer cancel()
	<-stop.Done()
	log.Print("остановка")
	ctx, done := context.WithTimeout(context.Background(), 5*time.Second)
	defer done()
	_ = server.Shutdown(ctx)
}
