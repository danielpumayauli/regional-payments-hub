# Regional Payments Hub (Go + Pulumi AWS)

Scaffold de arquitectura de referencia **100% en Go 1.22+** (API + IaC) que demuestra integraciones multi-pasarela de pagos en LATAM (**Openpay MX** y **Wompi CO**), infraestructura reproducible en AWS con **Pulumi (VPC + ALB + ECS Fargate + RDS PostgreSQL + AWS Secrets Manager)**, migraciones SQL versionadas, CI/CD con **Jenkinsfile**, documentación **OpenAPI 3.0.3 / Swagger UI** y ejecución local en **Docker Compose**.

> Proyecto demostrativo agnóstico (patrón Port & Adapter, idempotencia transaccional, verificación criptográfica de webhooks y prácticas 12-Factor).

---

## Arquitectura

### 1. Arquitectura de Alto Nivel (Infraestructura AWS)

Vista del despliegue cloud en AWS (provisionado con Pulumi en `iac/`) y la comunicación con los clientes y pasarelas externas:

![Arquitectura de Alto Nivel - AWS & Contexto](./docs/images/architecture-high-level.svg)

### 2. Arquitectura de Bajo Nivel (Hexagonal / Ports & Adapters)

Organización interna de paquetes en Go (`cmd/api` e `internal/`) desacoplando reglas de negocio, persistencia y adaptadores de pasarela:

```mermaid
flowchart TB
    Entry["cmd/api/main.go · DI, Config (12-Factor) & HTTP Server"]

    subgraph Inbound["Adaptadores de Entrada (internal/infrastructure/http)"]
        Router["net/http Router"]
        Handlers["Handlers: /health · /users · /payments · /webhooks/{provider}"]
        SwaggerEmbed["//go:embed · docs/openapi.yaml + Swagger UI"]
    end

    subgraph App["Capa de Aplicación (internal/application)"]
        PaySvc["PaymentService · Idempotency-Key · Routing MX/CO · Firma Webhooks"]
        UserSvc["UserService · Directorio demo anonimizado"]
    end

    subgraph Domain["Núcleo de Dominio (internal/domain)"]
        Entities["Entidades: Payment · User · WebhookEvent"]
        Ports["Puertos (Interfaces): PaymentRepository · UserRepository · GatewayClient"]
    end

    subgraph Outbound["Adaptadores de Salida (internal/infrastructure)"]
        PgRepo["persistence/postgres · pgx/v5 + migrations/ (golang-migrate)"]
        OpenpayAdp["gateway/openpay · REST + HMAC-SHA256"]
        WompiAdp["gateway/wompi · REST + SHA-256 Checksum"]
    end

    Entry --> Router
    Router --> Handlers
    Router --> SwaggerEmbed
    Handlers --> PaySvc
    Handlers --> UserSvc
    PaySvc --> Ports
    PaySvc --> Entities
    UserSvc --> Ports
    PgRepo -.->|implementa| Ports
    OpenpayAdp -.->|implementa| Ports
    WompiAdp -.->|implementa| Ports
```

### Stack Técnico

- **API:** Go 1.22+, `net/http` estándar (routing por método y `{params}`), `log/slog` (JSON), `pgx/v5`, `//go:embed` para OpenAPI 3.0.3 + Swagger UI.
- **Base de datos y migraciones:** PostgreSQL 16 + `golang-migrate` (`migrations/`).
- **Pasarelas:** Adaptadores desacoplados para **Openpay MX** y **Wompi CO** con `GATEWAY_MODE=mock|sandbox`.
- **IaC:** Pulumi en Go (`iac/`) desplegando VPC (2 AZs, subnets públicas/privadas, NAT Gateway), Security Groups encadenados (`ALB -> ECS -> RDS`), RDS PostgreSQL 16 privado, AWS Secrets Manager, ECR, CloudWatch Logs, ALB y ECS Fargate con rollback automático.
- **CI/CD:** `deployments/Jenkinsfile` (lint, tests con `-race`, validación de `iac/`, build/push ECR, `pulumi preview` y `pulumi up` con aprobación manual).

---

## Vista Previa (UI Mock & Swagger UI)

### Sandbox Interactivo de Pagos (Demo UI · React 19 + TypeScript)

Flujo completo de extremo a extremo sobre el modo `mock`: selección de usuario anonimizado, creación de pago idempotente enrutado a Openpay MX o Wompi CO, inspector de estado normalizado y simulador de webhooks firmados.

![Sandbox de pagos multipasarela - Demo UI](./docs/images/ui-mock-sandbox.png)

### Documentación Interactiva (OpenAPI 3.0.3 · Swagger UI)

Contrato OpenAPI embebido directamente en el binario Go (`/swagger/`) para probar los endpoints de salud, usuarios, pagos y webhooks.

![Swagger UI - Regional Payments Hub API](./docs/images/swagger-ui.png)

---

## Gestión de Secretos

La aplicación Go únicamente lee variables de entorno (`internal/config/config.go`):

- **Local:** usa los valores `mock` por defecto de `docker-compose.yml` o copia `.env.example` a `.env` para probar con credenciales `sandbox`.
- **AWS (Pulumi):** los secretos de base de datos, Openpay y Wompi se provisionan en **AWS Secrets Manager** (`iac/secrets.go`) y ECS Fargate los inyecta como variables de entorno mediante `secrets[].valueFrom` (`iac/compute.go`).

---

## Endpoints Disponibles

| Método | Ruta                          | Descripción                                                                              |
| :----- | :---------------------------- | :--------------------------------------------------------------------------------------- |
| `GET`  | `/health`                     | Liveness & Readiness (verifica conexión activa a PostgreSQL).                            |
| `GET`  | `/api/v1/users`               | Lista usuarios demo anonimizados (`?country=MX\|CO`, `?limit=`, `?offset=`).             |
| `POST` | `/api/v1/payments`            | Crea un pago (`Idempotency-Key` requerido; enruta `MX` → Openpay, `CO` → Wompi).         |
| `GET`  | `/api/v1/payments/{id}`       | Consulta el estado normalizado del pago y su historial de webhooks.                      |
| `POST` | `/api/v1/webhooks/{provider}` | Recibe webhooks firmados (`openpay` HMAC-SHA256 / `wompi` SHA-256) de forma idempotente. |
| `GET`  | `/swagger/`                   | Interfaz interactiva **Swagger UI** (contrato en `/swagger/openapi.yaml`).               |

---

## Inicio Rápido y Pruebas End-to-End (Docker Compose)

### 1. Levantar todo el stack (PostgreSQL + Migraciones + API + Demo UI)

```bash
docker compose up --build -d
```

- **Demo UI (React 19 + TypeScript):** **`http://localhost:3000`** (ver [web/README.md](web/README.md))
- **Swagger UI:** **`http://localhost:8080/swagger/`** (o vía proxy en `http://localhost:3000/swagger/`)

### 2. Verificar salud y listar usuarios demo

```bash
curl -s http://localhost:8080/health
curl -s "http://localhost:8080/api/v1/users"
```

### 3. Crear un pago en México (Openpay MXN) y probar idempotencia

```bash
curl -s -X POST http://localhost:8080/api/v1/payments \
  -H "Content-Type: application/json" \
  -H "Idempotency-Key: order-mx-001" \
  -d '{
    "user_id": "11111111-1111-4111-8111-111111111101",
    "country": "MX",
    "currency": "MXN",
    "amount_cents": 49900,
    "description": "Demo MX payment via Openpay"
  }'
```

_(Repetir exactamente la misma petición devuelve `200 OK` con header `X-Idempotent-Replay: true`; cambiar el monto con la misma llave devuelve `409 Conflict`.)_

### 4. Crear un pago en Colombia (Wompi COP)

```bash
curl -s -X POST http://localhost:8080/api/v1/payments \
  -H "Content-Type: application/json" \
  -H "Idempotency-Key: order-co-001" \
  -d '{
    "user_id": "22222222-2222-4222-8222-222222222201",
    "country": "CO",
    "currency": "COP",
    "amount_cents": 12000000,
    "description": "Demo CO payment via Wompi"
  }'
```

### 5. Simular Webhook de Openpay MX (HMAC-SHA256)

Reemplaza `<PROVIDER_TX_ID>` por el `provider_tx_id` (`op_mx_...`) devuelto en el paso 3:

```bash
BODY='{"id":"evt_op_001","type":"charge.succeeded","transaction":{"id":"<PROVIDER_TX_ID>","status":"completed"}}'
SIG=$(printf '%s' "$BODY" | openssl dgst -sha256 -hmac "whsec_mock_openpay" | awk '{print $2}')

curl -s -X POST http://localhost:8080/api/v1/webhooks/openpay \
  -H "Content-Type: application/json" \
  -H "X-Openpay-Signature: $SIG" \
  -d "$BODY"
```

### 6. Simular Webhook de Wompi CO (Checksum SHA-256 oficial)

Reemplaza `<PROVIDER_TX_ID>` por el `provider_tx_id` (`wmp_co_...`) devuelto en el paso 4:

```bash
TX_ID="<PROVIDER_TX_ID>"
TS=1735000000
CHECKSUM=$(printf '%s' "${TX_ID}APPROVED12000000${TS}test_events_mock_wompi" | openssl dgst -sha256 | awk '{print $2}')

curl -s -X POST http://localhost:8080/api/v1/webhooks/wompi \
  -H "Content-Type: application/json" \
  -H "X-Event-Checksum: $CHECKSUM" \
  -d "{
    \"event\": \"transaction.updated\",
    \"timestamp\": ${TS},
    \"data\": {
      \"transaction\": {
        \"id\": \"${TX_ID}\",
        \"status\": \"APPROVED\",
        \"amount_in_cents\": 12000000
      }
    },
    \"signature\": {
      \"properties\": [\"transaction.id\", \"transaction.status\", \"transaction.amount_in_cents\"],
      \"checksum\": \"${CHECKSUM}\"
    }
  }"
```

### 7. Consultar estado actualizado del pago y bajar el stack

```bash
curl -s http://localhost:8080/api/v1/payments/<PAYMENT_ID>
docker compose down -v
```

---

## Pruebas Automatizadas e Infraestructura (`iac/`)

```bash
# Tests unitarios y de handlers HTTP (con race detector)
make test

# Verificación de compilación de Pulumi Go IaC
make iac-check

# Preview de infraestructura AWS con Pulumi
cd iac
cp Pulumi.dev.yaml.example Pulumi.dev.yaml
pulumi preview --diff
```

---

## Cómo Escalar Este Proyecto (Estrategia y Trade-offs)

Esta arquitectura está pensada para arrancar simple (monolito modular en Go + PostgreSQL + ECS Fargate) sin sobre-ingeniería prematura. A medida que crezca el volumen transaccional o el número de países/pasarelas, la evolución natural implica evaluar los siguientes **trade-offs**:

| Eje de Escalado                         | Evolución Propuesta                                                                                                                                                    | Trade-off Principal                                                                                                                                          |
| :-------------------------------------- | :--------------------------------------------------------------------------------------------------------------------------------------------------------------------- | :----------------------------------------------------------------------------------------------------------------------------------------------------------- |
| **Webhooks en picos de tráfico**        | Validar la firma que se envía en `POST /api/v1/webhooks/{provider}`, publicar en **Amazon SQS** (con **DLQ**) y responder `202 Accepted` inmediato.                    | Se gana resiliencia sin saturar la BD, a cambio de **consistencia eventual** en `GET /payments/{id}`.                                                        |
| **Idempotencia bajo alta concurrencia** | Colocar **Amazon ElastiCache (Redis o similar)** como capa rápida de bloqueo/caché para `Idempotency-Key` antes de tocar RDS.                                          | Reduce consumo en PostgreSQL ante reintentos masivos, usar un fallback si Redis falla.                                                                       |
| **Conexiones y crecimiento de BD**      | Incorporar **RDS Proxy** delante de PostgreSQL, **Read Replicas** para consultas (`GET`) y particionamiento mensual por `created_at` en `payments` y `webhook_events`. | RDS Proxy evita agotar `max_connections` cuando ECS Fargate autoescala de 2 a 30+ tareas, asumiendo ~1–2 ms extra de latencia y un costo fijo adicional.     |
| **Resiliencia con pasarelas**           | Añadir **Circuit Breaker** en los adaptadores `openpay`/`wompi`; evaluar _failover_ a pasarela secundaria por país.                                                    | Protege el _pool_ de goroutines aplicando _fail-fast_ (`503`) si una pasarela se degrada; habilitar _failover_ añade complejidad en conciliación financiera. |
| **Notificaciones y envío de correos**   | Desacoplar el envío de correos de confirmación (`APPROVED`/`DECLINED`) publicando un evento en **EventBridge/SQS** que dispare un **AWS Lambda + Amazon SES**.         | Evita bloquear el hilo de respuesta del webhook y escala a cero costo en reposo, a cambio de entrega asíncrona.                                              |

### Criterio de Priorización

1. **Corto plazo:** RDS Proxy, índices/particionado y Circuit Breaker en adaptadores HTTP.
2. **Mediano plazo (picos masivos):** SQS, DLQ para webhooks, Lambda/SES para correos de confirmación, Read Replicas para reportería, OpenTelemetry.
3. **Largo plazo:** Failover multi-pasarela y reconciliación automatizada.
