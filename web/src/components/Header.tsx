import type { HealthResponse } from '../api/types';

interface HeaderProps {
  health: HealthResponse | null;
  healthError: string | null;
  checkingHealth: boolean;
  onRefreshHealth: () => void;
}

export function Header({ health, healthError, checkingHealth, onRefreshHealth }: HeaderProps) {
  const isHealthy = health?.status === 'ok' && health.database === 'up';

  return (
    <header className="topbar">
      <div className="topbar-inner">
        <div className="brand">
          <div className="brand-mark" aria-hidden="true">
            RP
          </div>
          <div>
            <div className="brand-title">Regional Payments Hub</div>
            <div className="brand-subtitle">Openpay MX · Wompi CO · UI Demo del API Go</div>
          </div>
        </div>

        <div className="topbar-meta">
          <div className="status-pill" aria-live="polite">
            <span className={`status-dot ${isHealthy ? 'ok' : healthError ? 'err' : ''}`} />
            {isHealthy
              ? `API ok · db:${health.database} · modo:${health.gateway_mode}`
              : healthError
                ? 'API sin conexión'
                : 'Verificando API...'}
          </div>
          <button
            type="button"
            className="btn btn-sm"
            onClick={onRefreshHealth}
            disabled={checkingHealth}
          >
            {checkingHealth ? 'Verificando...' : 'Probar /health'}
          </button>
          <a className="btn btn-sm" href="/swagger/" target="_blank" rel="noopener noreferrer">
            Swagger UI ↗
          </a>
        </div>
      </div>
    </header>
  );
}
