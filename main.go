package main

// Paquete principal de una API de calculadora en Go que expone operaciones
// aritméticas vía HTTP y devuelve/recibe JSON.
// Cumple con: estructura Operacion, manejo de solicitudes HTTP, JSON,
// documentación en el código y puerto configurable.
//
// Autor: Santi (UCompensar) — Actividad Sistemas Distribuidos
// Fecha: 2025-11-08
//
// Cómo ejecutar:
//   1) Instala Go ≥ 1.20
//   2) go mod init calculadora
//   3) go mod tidy
//   4) go run .
//   5) Prueba: curl -s -X POST http://localhost:8080/calc -H "Content-Type: application/json" \
//        -d '{"op":"add","a":5,"b":7}'
//
// Endpoints:
//   GET  /health              -> verificación de vida
//   POST /calc                -> calcula resultado de {op,a,b}
//   GET  /stats               -> estadísticas de uso (thread-safe)
//
// Notas de SD (teóricas, breves):
// - Concurrencia: net/http crea goroutines por conexión; se protege state con mutex.
// - Sincronización: exclusión mutua en contador de estadísticas (mutex).
// - Orden de eventos: se añade timestamp lógico (Lamport-like simple) para cada operación.
// - Distribución: cliente local (curl/Postman) consumiendo el recurso remoto (servidor HTTP).
// - Middleware: se implementa logging y correlación de solicitudes via handler wrapper.
//
// MIT License.

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"math"
	"net/http"
	"os"
	"strconv"
	"sync"
	"time"
)

// Operacion representa la petición de cálculo.
type Operacion struct {
	Op string  `json:"op"` // add, sub, mul, div, pow, mod
	A  float64 `json:"a"`
	B  float64 `json:"b"`
}

// Resultado representa la respuesta.
type Resultado struct {
	Result     float64 `json:"result"`
	Op         string  `json:"op"`
	A          float64 `json:"a"`
	B          float64 `json:"b"`
	Timestamp  int64   `json:"ts_unix"`       // ordenación de eventos básica
	Correlation string `json:"correlationId"` // trazabilidad
}

// stats es un estado compartido que requiere sincronización.
type stats struct {
	mu        sync.Mutex
	Total     int            `json:"total"`
	ByOp      map[string]int `json:"by_op"`
	LastTs    int64          `json:"last_ts"` // "reloj lógico" simple
}

var globalStats = &stats{ByOp: map[string]int{}}

// nextLogicalTS implementa una forma mínima de orden lógico de eventos.
func (s *stats) nextLogicalTS() int64 {
	s.mu.Lock()
	defer s.mu.Unlock()
	now := time.Now().UnixNano()
	if now <= s.LastTs {
		s.LastTs = s.LastTs + 1
	} else {
		s.LastTs = now
	}
	return s.LastTs
}

// recordOp registra estadísticas (protegido por mutex).
func (s *stats) recordOp(op string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.Total++
	s.ByOp[op] = s.ByOp[op] + 1
}

// handler con "middleware" de logging y correlación.
func withLogging(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		cid := r.Header.Get("X-Correlation-Id")
		if cid == "" {
			cid = fmt.Sprintf("req-%d", time.Now().UnixNano())
		}
		ctx := context.WithValue(r.Context(), "cid", cid)
		start := time.Now()
		log.Printf("[START] %s %s cid=%s", r.Method, r.URL.Path, cid)
		w.Header().Set("X-Correlation-Id", cid)
		next.ServeHTTP(w, r.WithContext(ctx))
		log.Printf("[END] %s %s cid=%s took=%s", r.Method, r.URL.Path, cid, time.Since(start))
	})
}

// health handler
func healthHandler(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusOK)
	_ = json.NewEncoder(w).Encode(map[string]string{
		"status": "ok",
		"time":   time.Now().Format(time.RFC3339),
	})
}

// stats handler
func statsHandler(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "application/json")
	globalStats.mu.Lock()
	defer globalStats.mu.Unlock()
	_ = json.NewEncoder(w).Encode(globalStats)
}

// calc handler
func calcHandler(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "use POST", http.StatusMethodNotAllowed)
		return
	}
	w.Header().Set("Content-Type", "application/json")

	var op Operacion
	if err := json.NewDecoder(r.Body).Decode(&op); err != nil {
		http.Error(w, "invalid JSON body", http.StatusBadRequest)
		return
	}
	result, err := compute(op)
	if err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}

	// Actualiza estadísticas y reloj lógico
	globalStats.recordOp(op.Op)
	ts := globalStats.nextLogicalTS()

	cid, _ := r.Context().Value("cid").(string)
	res := Resultado{
		Result:     result,
		Op:         op.Op,
		A:          op.A,
		B:          op.B,
		Timestamp:  ts,
		Correlation: cid,
	}
	w.WriteHeader(http.StatusOK)
	_ = json.NewEncoder(w).Encode(res)
}

// compute ejecuta la operación solicitada.
func compute(o Operacion) (float64, error) {
	switch o.Op {
	case "add":
		return o.A + o.B, nil
	case "sub":
		return o.A - o.B, nil
	case "mul":
		return o.A * o.B, nil
	case "div":
		if o.B == 0 {
			return 0, errors.New("division by zero")
		}
		return o.A / o.B, nil
	case "pow":
		return math.Pow(o.A, o.B), nil
	case "mod":
		if o.B == 0 {
			return 0, errors.New("mod by zero")
		}
		return math.Mod(o.A, o.B), nil
	default:
		return 0, fmt.Errorf("unsupported op: %s", o.Op)
	}
}

func main() {
	mux := http.NewServeMux()
	mux.HandleFunc("/health", healthHandler)
	mux.HandleFunc("/calc", calcHandler)
	mux.HandleFunc("/stats", statsHandler)

	// Puerto configurable por env PORT o argumento -port
	port := os.Getenv("PORT")
	if port == "" {
		// intenta leer de arg simple: -port=9090
		for _, a := range os.Args[1:] {
			if len(a) > 6 && a[:6] == "-port=" {
				port = a[6:]
				break
			}
		}
	}
	if port == "" {
		port = "8080"
	}
	if _, err := strconv.Atoi(port); err != nil {
		log.Fatalf("Puerto inválido: %v", err)
	}

	addr := ":" + port
	log.Printf("Servidor escuchando en http://localhost%s ...", addr)
	handler := withLogging(mux)
	if err := http.ListenAndServe(addr, handler); err != nil {
		log.Fatal(err)
	}
}
