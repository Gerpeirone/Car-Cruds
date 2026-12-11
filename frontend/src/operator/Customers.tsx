import { useState } from "react";
import type { FormEvent } from "react";
import { Link, useParams } from "react-router-dom";
import { Plus, Search, ArrowRight } from "lucide-react";
import { validID } from "../domain";
import type { Customer } from "../domain";
import {
  Action,
  Back,
  Busy,
  Heading,
  Issue,
  Success,
  checked,
  isCustomer,
  uncertain,
  useCommand,
  useLoad,
  useOperator,
} from "./shared";

const isList = (data: { items: Customer[] }) =>
  !!data && Array.isArray(data.items) && data.items.every(isCustomer);
export function Customers() {
  const [page, setPage] = useState(1);
  const [searchInput, setSearchInput] = useState("");
  const [search, setSearch] = useState("");
  const { data, error, loading, reload } = useLoad<{ items: Customer[] }>(
    "/v1/customers?" +
      new URLSearchParams({
        page: String(page),
        ...(search ? { q: search } : {}),
      }),
    isList,
  );
  const { id, setId } = useID();
  const [result, setResult] = useState<Customer | null>(null);
  const [lookupError, setLookupError] = useState<unknown>();
  const { call } = useOperator();
  const command = useCommand();
  async function lookup(e: FormEvent) {
    e.preventDefault();
    setLookupError(undefined);
    setResult(null);
    await command.run(async () => {
      try {
        if (!validID(id.trim()))
          throw new Error("Ingresá un identificador de cliente válido.");
        setResult(
          checked(
            await call<Customer>(
              `/v1/customers/${encodeURIComponent(id.trim())}`,
            ),
            isCustomer,
          ),
        );
      } catch (err) {
        setLookupError(err);
      }
    });
  }
  return (
    <>
      <Heading title="Personas que hacen camino.">
        <Link to="/operador/clientes/nuevo" className="button">
          <Plus size={17} />
          Registrar cliente
        </Link>
      </Heading>
      <form className="operator-toolbar" onSubmit={lookup}>
        <label className="operator-search">
          Consultar cliente por ID
          <input
            value={id}
            onChange={(e) => setId(e.target.value)}
            placeholder="Ej. cli-001"
            maxLength={64}
            required
          />
        </label>
        <Action type="submit" busy={command.busy}>
          <Search size={17} />
          Consultar
        </Action>
      </form>
      {!!lookupError && <Issue error={lookupError} />}{" "}
      {result && (
        <Success>
          <Link to={"/operador/clientes/" + encodeURIComponent(result.id)}>
            {result.name} · Gestionar perfil
          </Link>{" "}
          · {result.id} · {result.active ? "Activo" : "Inactivo"}
        </Success>
      )}
      <form
        className="operator-toolbar"
        onSubmit={(e) => {
          e.preventDefault();
          setSearch(searchInput.trim());
          setPage(1);
        }}
      >
        <label className="operator-search">
          Buscar por nombre o identificador
          <input
            value={searchInput}
            onChange={(e) => setSearchInput(e.target.value)}
            placeholder="Ej. Lucía"
            maxLength={100}
          />
        </label>
        <Action type="submit">
          <Search size={17} />
          Buscar
        </Action>
      </form>
      <p className="operator-hint field-hint">
        Se muestran hasta 50 perfiles por página, ordenados por identificador.
        Buscá por nombre o identificador para encontrar clientes recién
        registrados. Abrí un perfil para gestionar su nombre y estado.
      </p>
      {loading ? (
        <Busy />
      ) : error ? (
        <Issue error={error} retry={reload} />
      ) : (
        data && (
          <div
            className="operator-table-wrap"
            tabIndex={0}
            role="region"
            aria-label="Tabla con desplazamiento horizontal"
          >
            <table className="operator-table">
              <caption className="sr-only">Clientes registrados</caption>
              <thead>
                <tr>
                  <th>Cliente</th>
                  <th>Estado</th>
                  <th>Acciones</th>
                </tr>
              </thead>
              <tbody>
                {data.items.map((c) => (
                  <tr key={c.id}>
                    <td>
                      <strong>{c.name}</strong>
                      <small>{c.id}</small>
                    </td>
                    <td>
                      <span
                        className={`operator-state ${c.active ? "" : "inactive"}`}
                      >
                        {c.active ? "Activo" : "Inactivo"}
                      </span>
                    </td>
                    <td>
                      <Link
                        to={"/operador/clientes/" + encodeURIComponent(c.id)}
                      >
                        Gestionar perfil
                      </Link>{" "}
                      ·{" "}
                      <Link
                        to={
                          "/operador/reservas?customerId=" +
                          encodeURIComponent(c.id)
                        }
                      >
                        Ver reservas
                      </Link>
                    </td>
                  </tr>
                ))}
              </tbody>
            </table>
            <Action disabled={page === 1} onClick={() => setPage(page - 1)}>
              Página anterior
            </Action>
            <Action
              disabled={data.items.length < 50}
              onClick={() => setPage(page + 1)}
            >
              Página siguiente
            </Action>
            {!data.items.length && (
              <div className="empty-state">
                <h2>Todavía no hay clientes registrados.</h2>
              </div>
            )}
          </div>
        )
      )}
    </>
  );
}
function useID() {
  const [id, setId] = useState("");
  return { id, setId };
}
export function CustomerCreate() {
  const [id, setId] = useState(() => `cli-${crypto.randomUUID().slice(0, 8)}`);
  const [name, setName] = useState("");
  const [active, setActive] = useState(true);
  const [saved, setSaved] = useState<Customer | null>(null);
  const [error, setError] = useState<unknown>();
  const [unknown, setUnknown] = useState(false);
  const { call } = useOperator();
  const command = useCommand();
  async function submit(e: FormEvent) {
    e.preventDefault();
    setError(undefined);
    await command.run(async () => {
      try {
        if (!validID(id))
          throw new Error(
            "Ingresá un identificador válido de hasta 64 caracteres.",
          );
        if (unknown || saved) return;
        setSaved(
          checked(
            await call<Customer>("/v1/customers", {
              method: "POST",
              body: JSON.stringify({
                id,
                name: name.trim(),
                active,
              }),
            }),
            isCustomer,
          ),
        );
      } catch (err) {
        setError(err);
        if (uncertain(err)) setUnknown(true);
      }
    });
  }
  async function recover() {
    setError(undefined);
    await command.run(async () => {
      try {
        setSaved(
          checked(
            await call<Customer>(`/v1/customers/${encodeURIComponent(id)}`),
            isCustomer,
          ),
        );
        setUnknown(false);
      } catch (err) {
        setError(err);
      }
    });
  }
  return (
    <>
      <Back to="/operador/clientes" children="Volver a clientes" />
      <Heading title="Un nuevo conductor." />
      <form className="operator-form-card" onSubmit={submit}>
        <div className="operator-section-label">DATOS DEL CLIENTE</div>
        <div className="operator-fields">
          <label>
            Identificador del cliente
            <input
              value={id}
              onChange={(e) => setId(e.target.value)}
              disabled={unknown || !!saved || command.busy}
              maxLength={64}
              required
            />
          </label>
          <label>
            Nombre completo
            <input
              value={name}
              onChange={(e) => setName(e.target.value)}
              maxLength={200}
              required
            />
          </label>
          <label className="operator-checkbox">
            <input
              type="checkbox"
              checked={active}
              onChange={(e) => setActive(e.target.checked)}
            />
            Cliente activo
          </label>
        </div>
        {!!error && <Issue error={error} />}{" "}
        {saved && (
          <Success>
            <strong>Perfil disponible: {saved.name}</strong>
            <p>
              Identificador: {saved.id} · {saved.active ? "Activo" : "Inactivo"}
              . Revisá los datos antes de operar.
            </p>
          </Success>
        )}
        {unknown && (
          <div className="notice warning">
            El alta pudo haberse guardado. Conservá este identificador y
            consultalo antes de intentar otra creación.
            <button
              type="button"
              className="text-button"
              disabled={command.busy}
              onClick={() => void recover()}
            >
              Consultar cliente por ID
            </button>
          </div>
        )}
        <div className="operator-form-actions">
          <Link to="/operador/clientes" className="button secondary">
            Volver a clientes
          </Link>
          <Action
            type="submit"
            busy={command.busy}
            disabled={unknown || !!saved}
          >
            Registrar cliente <ArrowRight size={17} />
          </Action>
        </div>
      </form>
    </>
  );
}

export function CustomerEditor() {
  const { id = "" } = useParams();
  const { data, error, loading, reload } = useLoad<Customer>(
    "/v1/customers/" + encodeURIComponent(id),
    isCustomer,
  );
  const { call } = useOperator();
  const command = useCommand();
  const [issue, setIssue] = useState<unknown>();
  const [success, setSuccess] = useState("");
  async function save(event: FormEvent<HTMLFormElement>) {
    event.preventDefault();
    if (!data) return;
    const fields = new FormData(event.currentTarget);
    const body = {
      name: String(fields.get("name")).trim(),
      active: fields.has("active"),
      version: data.version,
    };
    setIssue(undefined);
    setSuccess("");
    await command.run(async () => {
      try {
        await call("/v1/customers/" + encodeURIComponent(id), {
          method: "PUT",
          body: JSON.stringify(body),
        });
        setSuccess("Perfil actualizado.");
        reload();
      } catch (err) {
        setIssue(err);
      }
    });
  }
  return (
    <>
      <Back to="/operador/clientes">Volver a clientes</Back>
      <Heading title="Perfil del conductor." />
      {loading ? (
        <Busy />
      ) : error ? (
        <Issue error={error} retry={reload} />
      ) : (
        data && (
          <form
            key={data.version}
            className="operator-form-card"
            onSubmit={save}
          >
            <p>{data.id}</p>
            <label>
              Nombre completo
              <input
                name="name"
                defaultValue={data.name}
                maxLength={200}
                required
              />
            </label>
            <label className="operator-checkbox">
              <input
                name="active"
                type="checkbox"
                defaultChecked={data.active}
              />
              Cliente activo
            </label>
            {!!issue && <Issue error={issue} />}{" "}
            {success && <Success>{success}</Success>}
            <Action type="submit" busy={command.busy}>
              Guardar perfil
            </Action>
            <Action type="button" className="secondary" onClick={reload}>
              Actualizar perfil
            </Action>
          </form>
        )
      )}
    </>
  );
}
