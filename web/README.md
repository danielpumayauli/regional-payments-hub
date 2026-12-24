# Regional Payments Hub — Demo UI (`web/`)

Interfaz web demostrativa construida con **React 19 + TypeScript (strict) + Vite** para ejercitar los 5 endpoints del API Go en modo `mock` sin herramientas externas.

## Componentes incluidos

- **01 · Demo Users (`GET /api/v1/users`):** filtro por país (`ALL` | `MX` | `CO`) y selección rápida de usuario.
- **02 · Create Payment (`POST /api/v1/payments`):** enrutamiento visual `MX` → Openpay (`MXN`) y `CO` → Wompi (`COP`), botón para **Replay con la misma `Idempotency-Key` (`200 OK`)** y botón para **probar conflicto (`409 Conflict`)**.
- **03 · Payment Inspector (`GET /api/v1/payments/{id}`):** estado normalizado, URL mock/sandbox, búsqueda por UUID e historial de webhooks.
- **04 · Signed Webhook Simulator (`POST /api/v1/webhooks/{provider}`):** calcula firmas **HMAC-SHA256** (Openpay) y **checksum SHA-256** (Wompi) en el navegador mediante **Web Crypto API** para simular `APPROVED`, `DECLINED`, duplicados (`duplicate: true`) y firmas inválidas (`401`).
- **HTTP Request Trace:** visor en vivo de método, path, HTTP status, `X-Request-ID`, `X-Idempotent-Replay` y JSON de request/response.

> **Nota de seguridad:** En producción, los secretos de webhook jamás deben residir en el frontend.

## Uso

### Con Docker Compose (recomendado)

Desde la raíz de `regional-payments-hub/`:

```bash
docker compose up --build -d
```

- UI Demo: **`http://localhost:3000`**
- API / Swagger UI: **`http://localhost:8080/swagger/`** (también accesible vía proxy same-origin en `http://localhost:3000/swagger/`)

### Desarrollo local con hot reload (Vite)

Con el backend levantado en `http://localhost:8080`:

```bash
cd web
npm install
npm run dev
```

El dev server de Vite proxea `/api`, `/health` y `/swagger` hacia `http://localhost:8080` (configurable con `VITE_API_PROXY_TARGET`).

## Scripts de calidad

```bash
npm run typecheck   # tsc -b --noEmit (strict mode)
npm run lint        # ESLint flat config (React Hooks + TypeScript)
npm test            # Vitest (paridad criptográfica Openpay/Wompi + helpers)
npm run build       # Typecheck + bundle de producción
```
