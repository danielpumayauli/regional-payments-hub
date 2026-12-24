import type { HttpTraceEntry } from '../api/types';
import { formatTimestamp } from '../lib/format';

interface TracePanelProps {
  entries: HttpTraceEntry[];
  onClear: () => void;
}

function statusClass(status: number): string {
  if (status >= 200 && status < 300) return 'ok';
  if (status >= 400) return 'err';
  return 'pending';
}

export function TracePanel({ entries, onClear }: TracePanelProps) {
  return (
    <section className="card" aria-labelledby="trace-panel-title">
      <div className="card-header">
        <div className="card-title-group">
          <span className="step-badge">LOG</span>
          <div>
            <h2 id="trace-panel-title" className="card-title">
              Traza de peticiones HTTP
            </h2>
            <div className="card-endpoint">Payloads en vivo, códigos de estado y headers de correlación</div>
          </div>
        </div>
        <button type="button" className="btn btn-sm" onClick={onClear} disabled={entries.length === 0}>
          Limpiar ({entries.length})
        </button>
      </div>

      <div className="card-body">
        {entries.length === 0 ? (
          <div className="empty-state">Aún no se registran llamadas al API.</div>
        ) : (
          <div className="trace-list">
            {entries.map((entry, idx) => (
              <details key={entry.id} className="trace-item" open={idx === 0}>
                <summary className="trace-summary">
                  <div className="trace-left">
                    <span className={`badge ${statusClass(entry.status)}`}>{entry.status}</span>
                    <span className={`method-badge ${entry.method.toLowerCase()}`}>{entry.method}</span>
                    <span>{entry.path}</span>
                    {entry.idempotentReplay && (
                      <span className="badge mx">X-Idempotent-Replay: true</span>
                    )}
                  </div>
                  <div className="trace-right">
                    <span>{entry.durationMs} ms</span>
                    <span>{formatTimestamp(entry.timestamp)}</span>
                  </div>
                </summary>
                <div className="trace-detail">
                  <div>
                    <div className="kv-key">Request</div>
                    <pre className="code-block">
                      {JSON.stringify(
                        {
                          headers: entry.requestHeaders,
                          body: entry.requestBody ?? null,
                        },
                        null,
                        2,
                      )}
                    </pre>
                  </div>
                  <div>
                    <div className="kv-key">
                      Response {entry.requestId ? `(req-id: ${entry.requestId})` : ''}
                    </div>
                    <pre className="code-block">
                      {JSON.stringify(entry.responseBody, null, 2)}
                    </pre>
                  </div>
                </div>
              </details>
            ))}
          </div>
        )}
      </div>
    </section>
  );
}
