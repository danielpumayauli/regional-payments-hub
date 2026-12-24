import type { Country, User } from '../api/types';
import { providerForCountry, providerLabel } from '../lib/format';

interface UsersPanelProps {
  users: User[];
  filter: Country | 'ALL';
  selectedUserId: string;
  loading: boolean;
  error: string | null;
  onFilterChange: (filter: Country | 'ALL') => void;
  onSelectUser: (user: User) => void;
  onReload: () => void;
}

const FILTERS: ReadonlyArray<Country | 'ALL'> = ['ALL', 'MX', 'CO'];

export function UsersPanel({
  users,
  filter,
  selectedUserId,
  loading,
  error,
  onFilterChange,
  onSelectUser,
  onReload,
}: UsersPanelProps) {
  return (
    <section className="card" aria-labelledby="users-panel-title">
      <div className="card-header">
        <div className="card-title-group">
          <span className="step-badge">01</span>
          <div>
            <h2 id="users-panel-title" className="card-title">
              Usuarios demo
            </h2>
            <div className="card-endpoint">
              <span className="method-badge get">GET</span>
              <span>/api/v1/users</span>
            </div>
          </div>
        </div>

        <div className="btn-row">
          <div className="segmented" role="group" aria-label="Filtrar usuarios por país">
            {FILTERS.map((item) => (
              <button
                key={item}
                type="button"
                className={filter === item ? 'active' : ''}
                onClick={() => onFilterChange(item)}
              >
                {item === 'ALL' ? 'TODOS' : item}
              </button>
            ))}
          </div>
          <button type="button" className="btn btn-sm" onClick={onReload} disabled={loading}>
            Recargar
          </button>
        </div>
      </div>

      <div className="card-body">
        {error && (
          <div className="callout err" role="alert">
            {error}
          </div>
        )}

        {!error && loading && users.length === 0 && (
          <div className="empty-state">Cargando usuarios demo desde PostgreSQL...</div>
        )}

        {!error && !loading && users.length === 0 && (
          <div className="empty-state">No se encontraron usuarios para el filtro {filter === 'ALL' ? 'TODOS' : filter}.</div>
        )}

        {users.length > 0 && (
          <div className="user-list">
            {users.map((user) => {
              const selected = user.id === selectedUserId;
              const provider = providerForCountry(user.country);
              return (
                <button
                  key={user.id}
                  type="button"
                  className={`user-row ${selected ? 'selected' : ''}`}
                  onClick={() => onSelectUser(user)}
                  aria-pressed={selected}
                >
                  <div>
                    <div className="user-name">{user.full_name}</div>
                    <div className="user-meta">{user.email}</div>
                  </div>
                  <span className={`badge ${user.country === 'MX' ? 'mx' : 'co'}`}>
                    {user.country} → {providerLabel(provider)}
                  </span>
                </button>
              );
            })}
          </div>
        )}
      </div>
    </section>
  );
}
