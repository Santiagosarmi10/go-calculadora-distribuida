# API de Calculadora en Go — Actividad Sistemas Distribuidos (UCompensar)

Este proyecto implementa una **API HTTP** para operaciones aritméticas básicas. Sirve para practicar:
- Estructuras y métodos en Go
- Manejo de **HTTP** y **JSON**
- Concurrencia y **sincronización** (estadísticas con `mutex`)
- Conceptos de **sistemas distribuidos** (cliente/servidor, exclusión mutua, orden lógico de eventos, middleware sencillo)

## Requisitos
- Go ≥ 1.20
- cURL o Postman para probar

## Ejecutar
```bash
go mod init calculadora
go mod tidy
go run .                # usa puerto 8080 por defecto
# o
PORT=9090 go run .      # puerto por variable de entorno
# o
go run . -port=9090     # puerto por argumento
```

## Probar (dos operaciones mínimas)
```bash
# Salud
curl -s http://localhost:8080/health | jq

# Suma
curl -s -X POST http://localhost:8080/calc -H "Content-Type: application/json" \
  -d '{"op":"add","a":5,"b":7}' | jq

# División
curl -s -X POST http://localhost:8080/calc -H "Content-Type: application/json" \
  -d '{"op":"div","a":20,"b":4}' | jq

# Estadísticas
curl -s http://localhost:8080/stats | jq
```

## JSON de ejemplo
```json
{
  "op": "mul",
  "a": 6,
  "b": 7
}
```

## Diseño y notas de SD
- **Procesos/Hilos**: `net/http` utiliza goroutines (hilos ligeros) por conexión; nuestras rutas son *thread-safe*.
- **Exclusión mutua**: protegemos el estado compartido (`stats`) con `sync.Mutex`.
- **Ordenación de eventos**: añadimos un **timestamp lógico** `ts_unix` para observar el orden relativo (idea inspirada en Lamport).
- **Distribución**: un **cliente local** (curl/Postman) consume un **recurso remoto** (servidor HTTP) mediante un *middleware* que agrega correlación y logging.
- **Planificación**: el runtime de Go multiplexa goroutines sobre hilos del SO en múltiples núcleos.

## Estructura
```
main.go          # código de la API
flowchart.png    # diagrama de flujo del algoritmo
README.md        # este archivo
```

## Evidencia para el video
1. Arranca el servidor `go run .` (muestra el puerto).
2. Ejecuta dos `curl` de ejemplo y enseña los JSON de respuesta (suma y división).
3. Abre `/stats` para evidenciar concurrencia/contador.
4. Comenta brevemente exclusión mutua y timestamp lógico.

## Referencias clave (para el informe)
- Tanenbaum, Van Steen — *Distributed Systems: Principles and Paradigms* (cap. 2–3).
- Coulouris, Dollimore, Kindberg — *Distributed Systems: Concepts and Design* (cap. 2–4).
- Documentación oficial de Go: https://go.dev/doc/
```

