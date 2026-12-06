import { useEffect, useRef, useState } from "react";
import type { FormEvent } from "react";
import { Link, useSearchParams } from "react-router-dom";
import {
  ArrowRight,
  CalendarDays,
  Check,
  Copy,
  LogIn,
  LogOut,
  RefreshCw,
  Search,
  X,
} from "lucide-react";
import {
  dateError,
  dateLabel,
  money,
  statusLabels,
  today,
  validID,
} from "../domain";
import type { Reservation } from "../domain";
import { ReservationList } from "./Booking";
import { ApiError } from "../api";
import {
  Action,
  Busy,
  Heading,
  Issue,
  Success,
  checked,
  isReservation,
  uncertain,
  useCommand,
  useLoad,
  useOperator,
} from "./shared";

type Transition = "pickup" | "return" | "cancel";
const transitionLabel = {
  pickup: "Registrar retiro",
  return: "Registrar devolución",
  cancel: "Cancelar reserva",
};
export function Reservations() {
  const [params, setParams] = useSearchParams();
  const selected = params.get("id") || "";
  const [id, setId] = useState(selected);
  const { call } = useOperator();
  const {
    data: r,
    error: loadError,
    loading,
    reload,
  } = useLoad<Reservation>(
    selected ? `/v1/reservations/${encodeURIComponent(selected)}` : null,
    isReservation,
  );
  const [error, setError] = useState<unknown>();
  const [success, setSuccess] = useState("");
  const [confirm, setConfirm] = useState<Transition | null>(null);
  const [unknown, setUnknown] = useState(false);
  const command = useCommand();
  const dialog = useRef<HTMLDialogElement>(null);
  const trigger = useRef<HTMLButtonElement | null>(null);
  useEffect(() => {
    if (confirm) dialog.current?.showModal();
    else if (dialog.current?.open) {
      dialog.current.close();
      trigger.current?.focus();
    }
  }, [confirm]);
  useEffect(() => {
    setId(selected);
    setError(undefined);
    setSuccess("");
    setUnknown(false);
  }, [selected]);
  function lookup(e: FormEvent) {
    e.preventDefault();
    setError(undefined);
    setSuccess("");
    if (!validID(id.trim())) {
      setError(
        new Error(
          "Ingresá un código de reserva válido de hasta 64 caracteres.",
        ),
      );
      return;
    }
    if (id.trim() === selected) reload();
    else setParams({ id: id.trim() });
  }
  async function transition() {
    if (!r || !confirm) return;
    const action = confirm;
    setError(undefined);
    setSuccess("");
    await command.run(async () => {
      try {
        const result = checked(
          await call<Reservation>(
            `/v1/reservations/${encodeURIComponent(r.id)}${action === "cancel" ? "" : `/${action}`}`,
            { method: action === "cancel" ? "DELETE" : "POST" },
          ),
          isReservation,
        );
        const expected =
          action === "pickup"
            ? "ACTIVE"
            : action === "return"
              ? "COMPLETED"
              : "CANCELLED";
        if (result.id !== r.id || result.status !== expected)
          throw new ApiError(0, "INVALID_RESPONSE");
        setSuccess(
          action === "pickup"
            ? "Retiro registrado. El alquiler está en curso."
            : action === "return"
              ? "Devolución registrada. El alquiler finalizó."
              : "Reserva cancelada.",
        );
        setUnknown(false);
        setConfirm(null);
        reload();
      } catch (err) {
        setError(err);
        setUnknown(uncertain(err));
        setConfirm(null);
        reload();
      }
    });
  }
  function ask(action: Transition, button: HTMLButtonElement) {
    trigger.current = button;
    setConfirm(action);
  }
  return (
    <>
      <Heading title="Cada viaje, acompañado." />
      <Link className="button" to="/operador/reservas/nueva">
        Crear reserva para un cliente
      </Link>
      {!selected && <ReservationList />}
      <form className="operator-toolbar" onSubmit={lookup}>
        <label className="operator-search">
          Código de reserva
          <input
            value={id}
            onChange={(e) => setId(e.target.value)}
            maxLength={64}
            required
            placeholder="Pegá el código de la reserva"
          />
        </label>
        <Action type="submit">
          <Search size={17} />
          Consultar reserva
        </Action>
      </form>
      <p className="field-hint operator-hint">
        Consultá por código o por cliente y creá reservas para conductores
        habilitados. El retiro y la devolución siempre se registran con
        confirmación.
      </p>
      {!!error && <Issue error={error} />}{" "}
      {!!success && <Success>{success}</Success>}
      {unknown && (
        <div className="notice warning">
          La operación pudo completarse aunque su respuesta no llegó. Revisá el
          estado actualizado antes de volver a operar.
          <button
            type="button"
            className="text-button"
            onClick={() => {
              setUnknown(false);
              reload();
            }}
          >
            Volver a consultar el estado
          </button>
        </div>
      )}
      {loading ? (
        <Busy />
      ) : loadError ? (
        <Issue error={loadError} retry={reload} />
      ) : r ? (
        <>
          <section className="operator-reservation">
            <div className="operator-reservation-head">
              <div>
                <span className="eyebrow">RESERVA CONSULTADA</span>
                <h2>{r.id}</h2>
              </div>
              <span className={`status status-${r.status.toLowerCase()}`}>
                <span />
                {statusLabels[r.status]}
              </span>
            </div>
            <div className="operator-reservation-facts">
              <div>
                <small>CLIENTE</small>
                <strong>{r.customerId}</strong>
              </div>
              <div>
                <small>VEHÍCULO</small>
                <strong>{r.vehicleId}</strong>
              </div>
              <div>
                <small>RETIRO</small>
                <strong>{dateLabel(r.startsOn)}</strong>
              </div>
              <div>
                <small>DEVOLUCIÓN</small>
                <strong>{dateLabel(r.endsOn)}</strong>
              </div>
            </div>
            <div className="operator-rental-total">
              <span>
                {r.days} días · {money(r.dailyRateMinor)} / día
              </span>
              <strong>{money(r.totalMinor)}</strong>
            </div>
            <div className="operator-form-actions">
              <Action
                className="secondary"
                onClick={() => {
                  setUnknown(false);
                  reload();
                }}
              >
                Actualizar estado <RefreshCw size={16} />
              </Action>
              {r.status === "RESERVED" && (
                <>
                  <Action
                    className="secondary"
                    disabled={unknown || command.busy}
                    onClick={(e) => ask("cancel", e.currentTarget)}
                  >
                    Cancelar reserva
                  </Action>
                  <Action
                    disabled={unknown || command.busy}
                    onClick={(e) => ask("pickup", e.currentTarget)}
                  >
                    Registrar retiro <LogOut size={17} />
                  </Action>
                </>
              )}
              {r.status === "ACTIVE" && (
                <Action
                  disabled={unknown || command.busy}
                  onClick={(e) => ask("return", e.currentTarget)}
                >
                  Registrar devolución <LogIn size={17} />
                </Action>
              )}
            </div>
            <p className="field-hint">
              Al retirar se verifican la fecha vigente, la habilitación del
              conductor y la ocupación del vehículo. Llegar a la fecha de
              devolución no finaliza el alquiler automáticamente.
            </p>
          </section>
          <dialog
            ref={dialog}
            className="cancel-dialog"
            aria-labelledby="operator-confirm-title"
            onCancel={(e) => {
              if (command.busy) e.preventDefault();
              else setConfirm(null);
            }}
            onClose={() => {
              setConfirm(null);
              trigger.current?.focus();
            }}
          >
            <button
              className="icon-button dialog-close"
              disabled={command.busy}
              aria-label="Cerrar confirmación"
              onClick={() => setConfirm(null)}
            >
              <X size={20} />
            </button>
            <span className="lookup-icon">
              <CalendarDays size={26} />
            </span>
            <h2 id="operator-confirm-title">
              {confirm ? transitionLabel[confirm] : ""}
            </h2>
            <p>
              Reserva <strong className="break-word">{r.id}</strong>
              <br />
              Cliente: {r.customerId}
              <br />
              Vehículo: {r.vehicleId}
            </p>
            <p>
              {confirm === "pickup"
                ? "Confirmá que el vehículo se entrega al conductor."
                : confirm === "return"
                  ? "Confirmá que el vehículo ya fue devuelto."
                  : "Confirmá que querés cancelar esta reserva antes de su retiro."}
            </p>
            <div className="dialog-actions">
              <Action
                className="secondary"
                disabled={command.busy}
                onClick={() => setConfirm(null)}
              >
                Volver
              </Action>
              <Action busy={command.busy} onClick={() => void transition()}>
                Confirmar operación <Check size={17} />
              </Action>
            </div>
          </dialog>
        </>
      ) : (
        <div className="operator-empty">
          <CalendarDays size={38} />
          <h2>Un código, todo el recorrido.</h2>
          <p>
            Buscá una reserva para consultar su estado y registrar el retiro o
            la devolución.
          </p>
        </div>
      )}
    </>
  );
}

const legacyMaintenanceKey = "carcruds.operator.maintenance.v1";
type MaintenanceDraft = {
  vehicleId: string;
  startsOn: string;
  endsOn: string;
  key?: string;
};
function readMaintenance(key: string): MaintenanceDraft | null {
  const raw = sessionStorage.getItem(key);
  if (!raw) return null;
  const v = JSON.parse(raw) as MaintenanceDraft;
  if (
    !v ||
    !validID(v.vehicleId) ||
    !/^\d{4}-\d{2}-\d{2}$/.test(v.startsOn) ||
    !/^\d{4}-\d{2}-\d{2}$/.test(v.endsOn)
  )
    throw new Error(
      "No se pudo leer el mantenimiento pendiente. Consultá al equipo antes de enviar otro bloqueo.",
    );
  return v;
}
type VehicleOptions = {
  items: { vehicleId: string; brand: string; model: string }[];
};
const isVehicleOptions = (d: VehicleOptions) =>
  !!d && Array.isArray(d.items) && d.items.every((v) => validID(v.vehicleId));
type MaintenancePage = {
  items: { id: string; vehicleId: string; startsOn: string; endsOn: string }[];
};
const isMaintenancePage = (p: MaintenancePage) =>
  !!p &&
  Array.isArray(p.items) &&
  p.items.every(
    (m) =>
      validID(m.id) &&
      validID(m.vehicleId) &&
      typeof m.startsOn === "string" &&
      typeof m.endsOn === "string",
  );
export function Maintenance() {
  const { call, accountID } = useOperator();
  const maintenanceKey = legacyMaintenanceKey + ":" + accountID;
  const vehicles = useLoad<{
    items: { vehicleId: string; brand: string; model: string }[];
  }>("/v1/vehicles?pageSize=100", isVehicleOptions);
  const [initial] = useState(() => {
    try {
      const pending = readMaintenance(maintenanceKey);
      return {
        pending,
        legacy: pending ? null : readMaintenance(legacyMaintenanceKey),
        error: undefined,
      };
    } catch (err) {
      return { pending: null, error: err };
    }
  });
  const [legacy, setLegacy] = useState(initial.legacy ?? null);
  const [vehicle, setVehicle] = useState(
    initial.pending?.vehicleId || initial.legacy?.vehicleId || "",
  );
  const [start, setStart] = useState(initial.pending?.startsOn || "");
  const [end, setEnd] = useState(initial.pending?.endsOn || "");
  const [pending, setPending] = useState<MaintenanceDraft | null>(
    initial.pending,
  );
  const [error, setError] = useState<unknown>(initial.error);
  const [saved, setSaved] = useState<{
    id: string;
    vehicleId: string;
    startsOn: string;
    endsOn: string;
  } | null>(null);
  const command = useCommand();
  async function submit(e: FormEvent) {
    e.preventDefault();
    setError(undefined);
    await command.run(async () => {
      if (pending || saved || legacy || initial.error) return;
      const body = { vehicleId: vehicle.trim(), startsOn: start, endsOn: end };
      const key = crypto.randomUUID();
      const validation = dateError(start, end);
      if (!validID(body.vehicleId) || validation) {
        setError(
          new Error(
            validation || "Ingresá un identificador de vehículo válido.",
          ),
        );
        return;
      }
      try {
        sessionStorage.setItem(
          maintenanceKey,
          JSON.stringify({ ...body, key }),
        );
        setPending({ ...body, key });
      } catch {
        setError(
          new Error(
            "No se pudo conservar la referencia de esta operación. No enviamos el mantenimiento.",
          ),
        );
        return;
      }
      try {
        const result = await call<{
          id: string;
          vehicleId: string;
          startsOn: string;
          endsOn: string;
        }>("/v1/maintenance", {
          method: "POST",
          headers: { "Idempotency-Key": key },
          body: JSON.stringify(body),
        });
        if (
          !result ||
          !validID(result.id) ||
          result.vehicleId !== body.vehicleId ||
          result.startsOn !== start ||
          result.endsOn !== end
        )
          throw new ApiError(0, "INVALID_RESPONSE");
        setSaved(result);
        sessionStorage.removeItem(maintenanceKey);
        setPending(null);
      } catch (err) {
        setError(err);
        if (
          err instanceof ApiError &&
          [400, 403, 409, 422].includes(err.status)
        ) {
          try {
            sessionStorage.removeItem(maintenanceKey);
            setPending(null);
          } catch {
            /* Se conserva el bloqueo local hasta revisión. */
          }
        }
      }
    });
  }
  async function recover() {
    if (!pending || legacy) return;
    setError(undefined);
    await command.run(async () => {
      try {
        const result = await call<{
          id: string;
          vehicleId: string;
          startsOn: string;
          endsOn: string;
        }>("/v1/maintenance", {
          method: "POST",
          headers: { "Idempotency-Key": pending.key! },
          body: JSON.stringify({
            vehicleId: pending.vehicleId,
            startsOn: pending.startsOn,
            endsOn: pending.endsOn,
          }),
        });
        if (
          !result ||
          !validID(result.id) ||
          result.vehicleId !== pending.vehicleId ||
          result.startsOn !== pending.startsOn ||
          result.endsOn !== pending.endsOn
        )
          throw new ApiError(0, "INVALID_RESPONSE");
        setSaved(result);
        sessionStorage.removeItem(maintenanceKey);
        setPending(null);
      } catch (err) {
        setError(err);
      }
    });
  }
  return (
    <>
      <Heading title="Preparados para lo que viene." />
      <MaintenanceHistory vehicle={vehicle} />
      {legacy && (
        <section
          className="notice warning"
          aria-label="Referencia de mantenimiento anterior"
        >
          <p>
            Hay una referencia anterior que carece de identificación de usuario.
            Consultá la agenda de {legacy.vehicleId}, desde {legacy.startsOn}{" "}
            hasta {legacy.endsOn}, antes de programar otra operación.
          </p>
          <Action
            type="button"
            onClick={() => {
              try {
                sessionStorage.removeItem(legacyMaintenanceKey);
                setLegacy(null);
              } catch (err) {
                setError(err);
              }
            }}
          >
            Ya revisé la agenda anterior
          </Action>
        </section>
      )}
      <div className="operator-split">
        <form className="operator-form-card" onSubmit={submit}>
          <div className="operator-section-label">PROGRAMAR MANTENIMIENTO</div>
          <label>
            Identificador del vehículo
            <input
              value={vehicle}
              onChange={(e) => setVehicle(e.target.value)}
              disabled={!!pending || !!saved}
              maxLength={64}
              required
              list="maintenance-vehicles"
              placeholder="Ej. auto-001"
            />
          </label>
          <datalist id="maintenance-vehicles">
            {vehicles.data?.items.map((v) => (
              <option key={v.vehicleId} value={v.vehicleId}>
                {v.brand} {v.model}
              </option>
            ))}
          </datalist>
          <div className="operator-fields">
            <label>
              Inicio del mantenimiento
              <input
                type="date"
                min={today()}
                value={start}
                onChange={(e) => setStart(e.target.value)}
                disabled={!!pending || !!saved}
                required
              />
            </label>
            <label>
              Fin del mantenimiento
              <input
                type="date"
                min={start || today()}
                value={end}
                onChange={(e) => setEnd(e.target.value)}
                disabled={!!pending || !!saved}
                required
              />
            </label>
          </div>
          <p className="field-hint">
            De 1 a 30 días. El día de finalización queda disponible para nuevas
            reservas. Un conflicto de agenda no cancela reservas existentes.
          </p>
          {!!error && <Issue error={error} />}{" "}
          {saved && (
            <Success>
              <strong>Mantenimiento registrado.</strong>
              <p>
                Código: {saved.id}
                <br />
                Vehículo: {saved.vehicleId}
                <br />
                {dateLabel(saved.startsOn)} al {dateLabel(saved.endsOn)}
              </p>
            </Success>
          )}
          {pending && !saved && (
            <div className="notice warning">
              Conservamos el vehículo y las fechas del mantenimiento enviado.
              Consultá la agenda o recuperá la operación con la misma
              referencia.
              {pending.key && (
                <Action type="button" onClick={recover} busy={command.busy}>
                  Recuperar mantenimiento
                </Action>
              )}
              {!pending.key && (
                <Action
                  type="button"
                  onClick={() => {
                    sessionStorage.removeItem(maintenanceKey);
                    setPending(null);
                  }}
                >
                  Ya consulté la agenda
                </Action>
              )}
            </div>
          )}
          <Action
            type="submit"
            busy={command.busy}
            disabled={!!pending || !!saved || !!legacy || !!initial.error}
          >
            Registrar mantenimiento <ArrowRight size={17} />
          </Action>
          {saved && (
            <Action
              type="button"
              className="secondary"
              onClick={() => {
                setSaved(null);
                setStart("");
                setEnd("");
                setError(undefined);
              }}
            >
              Programar otro período
            </Action>
          )}
        </form>
        <aside className="operator-explainer">
          <CalendarDays size={32} />
          <h2>
            Cuidar también
            <br />
            es planificar.
          </h2>
          <p>
            El bloqueo ocupa la agenda del vehículo para evitar nuevas reservas
            incompatibles.
          </p>
          <ul>
            <li>No modifica reservas existentes.</li>
            <li>Se confirma con la agenda real del servicio.</li>
            <li>Si la respuesta no llega, no se repite a ciegas.</li>
          </ul>
        </aside>
      </div>
    </>
  );
}

function MaintenanceHistory({ vehicle }: { vehicle: string }) {
  const [page, setPage] = useState(1);
  const { data, error, loading, reload } = useLoad<{
    items: {
      id: string;
      vehicleId: string;
      startsOn: string;
      endsOn: string;
    }[];
  }>(
    validID(vehicle)
      ? "/v1/maintenance?" +
          new URLSearchParams({ vehicleId: vehicle, page: String(page) })
      : null,
    isMaintenancePage,
  );
  useEffect(() => setPage(1), [vehicle]);
  return (
    <section className="operator-form-card">
      <h2>Agenda de mantenimiento</h2>
      <p>
        Ingresá el vehículo en el formulario para consultar sus períodos
        registrados.
      </p>
      <Action type="button" onClick={reload}>
        Consultar agenda
      </Action>
      {loading ? (
        <Busy />
      ) : error ? (
        <Issue error={error} retry={reload} />
      ) : (
        data && (
          <>
            <ul>
              {data.items.map((m) => (
                <li key={m.id}>
                  {m.id} · {dateLabel(m.startsOn)} al {dateLabel(m.endsOn)}
                </li>
              ))}
            </ul>
            {!data.items.length && <p>Sin mantenimientos registrados.</p>}
            <Action disabled={page === 1} onClick={() => setPage(page - 1)}>
              Página anterior
            </Action>
            <Action
              disabled={data.items.length < 50}
              onClick={() => setPage(page + 1)}
            >
              Página siguiente
            </Action>
          </>
        )
      )}
    </section>
  );
}
