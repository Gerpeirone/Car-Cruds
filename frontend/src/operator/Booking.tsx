import { useEffect, useState } from "react";
import type { FormEvent } from "react";
import { Link, useNavigate, useSearchParams } from "react-router-dom";
import { dateError, dateLabel, money, today, validID } from "../domain";
import type {
  Availability,
  Customer,
  Reservation,
  VehiclePage,
} from "../domain";
import { ApiError } from "../api";
import {
  Action,
  Back,
  Busy,
  Heading,
  Issue,
  isCustomer,
  isReservation,
  useCommand,
  useLoad,
  useOperator,
} from "./shared";

const isCustomers = (p: { items: Customer[] }) =>
  !!p && Array.isArray(p.items) && p.items.every(isCustomer);
const isVehicles = (p: VehiclePage) =>
  !!p && Array.isArray(p.items) && p.items.every((v) => validID(v.vehicleId));
const isReservations = (p: { items: Reservation[]; total: number }) =>
  !!p &&
  Array.isArray(p.items) &&
  p.items.every(isReservation) &&
  Number.isInteger(p.total);
const legacyBookingKey = "carcruds.operator.booking.v1";
// Espera breve antes de consultar el servidor mientras se escribe.
const searchDelayMs = 250;
function useDebounced(value: string, delay: number) {
  const [settled, setSettled] = useState(value);
  useEffect(() => {
    const timer = setTimeout(() => setSettled(value), delay);
    return () => clearTimeout(timer);
  }, [value, delay]);
  return settled;
}
// Búsqueda de conductores activos en el servidor, por nombre o identificador.
// Reemplaza la lectura de la primera página, que omitía clientes registrados
// con identificadores fuera de los primeros 50 en orden alfabético.
export function customerSearchPath(term: string) {
  const query = new URLSearchParams({ active: "true" });
  const q = term.trim().slice(0, 100);
  if (q) query.set("q", q);
  return "/v1/customers?" + query;
}
type Draft = {
  key: string;
  body: {
    vehicleId: string;
    customerId: string;
    startsOn: string;
    endsOn: string;
    expectedTotalMinor: number;
  };
};
function pendingBooking(key: string): Draft | null {
  const raw = sessionStorage.getItem(key);
  if (!raw) return null;
  const d = JSON.parse(raw) as Draft;
  if (
    !d ||
    !validID(d.body?.vehicleId) ||
    !validID(d.body?.customerId) ||
    typeof d.key !== "string" ||
    !d.body.startsOn ||
    !d.body.endsOn ||
    !Number.isSafeInteger(d.body.expectedTotalMinor)
  )
    throw new Error(
      "La referencia guardada es inválida. Revisá las reservas del cliente antes de iniciar otra operación.",
    );
  return d;
}
export function ReservationCreate() {
  const { call, accountID } = useOperator();
  const bookingKey = legacyBookingKey + ":" + accountID;
  const [initial] = useState(() => {
    try {
      const draft = pendingBooking(bookingKey);
      return {
        draft,
        legacy: draft ? null : pendingBooking(legacyBookingKey),
        error: undefined,
      };
    } catch (error) {
      return { draft: null, error };
    }
  });
  const [legacy, setLegacy] = useState(initial.legacy ?? null);
  const [params] = useSearchParams();
  const [customer, setCustomer] = useState(
    initial.draft?.body.customerId ?? params.get("customerId") ?? "",
  );
  const [vehicle, setVehicle] = useState(
    initial.draft?.body.vehicleId ?? params.get("vehicleId") ?? "",
  );
  const [start, setStart] = useState(initial.draft?.body.startsOn ?? "");
  const [end, setEnd] = useState(initial.draft?.body.endsOn ?? "");
  const [pending, setPending] = useState<Draft | null>(initial.draft);
  const [quote, setQuote] = useState<Availability | null>(null);
  const [error, setError] = useState<unknown>(initial.error);
  const command = useCommand();
  const navigate = useNavigate();
  const vehicles = useLoad<VehiclePage>(
    "/v1/vehicles?page=1&pageSize=100",
    isVehicles,
  );
  const searchTerm = useDebounced(customer, searchDelayMs);
  const customers = useLoad<{ items: Customer[] }>(
    customerSearchPath(searchTerm),
    isCustomers,
  );
  // La reserva se envía siempre con el identificador del cliente elegido.
  const selectedCustomer = customers.data?.items.find((c) => c.id === customer);
  const searchSettled = searchTerm === customer && !customers.loading;
  const locked = !!pending || !!legacy || command.busy;
  async function availability(e: FormEvent) {
    e.preventDefault();
    if (legacy) return;
    setError(undefined);
    setQuote(null);
    await command.run(async () => {
      try {
        const invalid = dateError(start, end);
        if (!validID(vehicle) || !validID(customer) || invalid)
          throw new Error(invalid || "Elegí un cliente y un vehículo válidos.");
        if (customers.data && searchSettled && !selectedCustomer)
          throw new Error(
            "Elegí un cliente activo de la lista de sugerencias: la reserva usa su identificador.",
          );
        const q = await call<Availability>(
          "/v1/availability?" +
            new URLSearchParams({
              vehicleId: vehicle,
              startsOn: start,
              endsOn: end,
            }),
        );
        if (q.vehicleId !== vehicle || !Number.isSafeInteger(q.totalMinor))
          throw new ApiError(0, "INVALID_RESPONSE");
        setQuote(q);
      } catch (err) {
        setError(err);
      }
    });
  }
  async function confirm() {
    if (legacy) return;
    setError(undefined);
    await command.run(async () => {
      try {
        const draft = pending ?? {
          key: crypto.randomUUID(),
          body: {
            vehicleId: vehicle,
            customerId: customer,
            startsOn: start,
            endsOn: end,
            expectedTotalMinor: quote!.totalMinor,
          },
        };
        if (!pending) {
          sessionStorage.setItem(bookingKey, JSON.stringify(draft));
          setPending(draft);
        }
        const result = await call<Reservation>("/v1/reservations", {
          method: "POST",
          headers: { "Idempotency-Key": draft.key },
          body: JSON.stringify(draft.body),
        });
        if (
          !isReservation(result) ||
          result.customerId !== draft.body.customerId ||
          result.vehicleId !== draft.body.vehicleId
        )
          throw new ApiError(0, "INVALID_RESPONSE");
        sessionStorage.removeItem(bookingKey);
        setPending(null);
        navigate("/operador/reservas?id=" + encodeURIComponent(result.id));
      } catch (err) {
        setError(err);
        if (
          err instanceof ApiError &&
          [400, 403, 409, 422].includes(err.status)
        ) {
          sessionStorage.removeItem(bookingKey);
          setPending(null);
          setQuote(null);
        }
      }
    });
  }
  return (
    <>
      <Back to="/operador/reservas">Volver a reservas</Back>
      <Heading title="Reservar para un conductor." />
      {legacy && (
        <section
          className="notice warning"
          aria-label="Referencia de reserva anterior"
        >
          <p>
            Hay una referencia anterior que carece de identificación de usuario.
            Revisá las reservas de {legacy.body.customerId} para el vehículo{" "}
            {legacy.body.vehicleId}, desde {legacy.body.startsOn} hasta{" "}
            {legacy.body.endsOn}.
          </p>
          <Link
            to={
              "/operador/reservas?customerId=" +
              encodeURIComponent(legacy.body.customerId)
            }
          >
            Revisar reservas anteriores
          </Link>
          <Action
            type="button"
            onClick={() => {
              try {
                sessionStorage.removeItem(legacyBookingKey);
                setLegacy(null);
              } catch (err) {
                setError(err);
              }
            }}
          >
            Ya revisé las reservas anteriores
          </Action>
        </section>
      )}
      <form className="operator-form-card" onSubmit={availability}>
        <label>
          Cliente conductor
          <input
            list="booking-customers"
            value={customer}
            onChange={(e) => {
              setCustomer(e.target.value);
              setQuote(null);
            }}
            disabled={locked}
            required
          />
        </label>
        <datalist id="booking-customers">
          {customers.data?.items.map((c) => (
            <option key={c.id} value={c.id}>
              {c.name}
            </option>
          ))}
        </datalist>
        <p className="field-hint" role="status">
          {selectedCustomer
            ? `Cliente seleccionado: ${selectedCustomer.name} (${selectedCustomer.id}).`
            : customer.trim() &&
                searchSettled &&
                customers.data &&
                !customers.data.items.length
              ? "No hay clientes activos que coincidan con la búsqueda."
              : "Escribí nombre o identificador para buscar entre los clientes activos."}
        </p>
        <Link to="/operador/clientes">Buscar o habilitar un cliente</Link>
        <label>
          Vehículo
          <input
            list="booking-vehicles"
            value={vehicle}
            onChange={(e) => {
              setVehicle(e.target.value);
              setQuote(null);
            }}
            disabled={locked}
            required
          />
        </label>
        <datalist id="booking-vehicles">
          {vehicles.data?.items
            .filter((v) => v.active)
            .map((v) => (
              <option key={v.vehicleId} value={v.vehicleId}>
                {v.brand} {v.model}
              </option>
            ))}
        </datalist>
        <Link to="/operador/flota">Consultar la flota</Link>
        <label>
          Fecha de retiro
          <input
            type="date"
            min={today()}
            value={start}
            onChange={(e) => {
              setStart(e.target.value);
              setQuote(null);
            }}
            disabled={locked}
            required
          />
        </label>
        <label>
          Fecha de devolución
          <input
            type="date"
            min={start || today()}
            value={end}
            onChange={(e) => {
              setEnd(e.target.value);
              setQuote(null);
            }}
            disabled={locked}
            required
          />
        </label>
        {!!error && <Issue error={error} />}{" "}
        {!!customers.error && (
          <Issue error={customers.error} retry={customers.reload} />
        )}{" "}
        {!!vehicles.error && (
          <Issue error={vehicles.error} retry={vehicles.reload} />
        )}
        {pending ? (
          <>
            <p className="notice warning">
              Conservamos la referencia de la reserva enviada. Recuperá el
              resultado antes de iniciar otra.
            </p>
            <Action type="button" onClick={confirm} busy={command.busy}>
              Recuperar reserva enviada
            </Action>
          </>
        ) : (
          <Action type="submit" disabled={!!legacy} busy={command.busy}>
            Consultar disponibilidad
          </Action>
        )}
        {quote &&
          (quote.available ? (
            <>
              <p>
                Total para {quote.days} días · {money(quote.totalMinor)}
              </p>
              <Action type="button" busy={command.busy} onClick={confirm}>
                Confirmar reserva operativa
              </Action>
            </>
          ) : (
            <p role="status">
              El vehículo no está disponible para ese período.
            </p>
          ))}
      </form>
    </>
  );
}

export function ReservationList() {
  const [params, setParams] = useSearchParams();
  const [customer, setCustomer] = useState(params.get("customerId") ?? "");
  const selected = params.get("customerId") ?? "";
  const page = Number(params.get("page") || 1);
  const { data, error, loading, reload } = useLoad<{
    items: Reservation[];
    total: number;
  }>(
    selected
      ? "/v1/reservations?" +
          new URLSearchParams({
            customerId: selected,
            page: String(page),
            pageSize: "20",
          })
      : null,
    isReservations,
  );
  return (
    <section className="operator-form-card">
      <h2>Reservas por conductor</h2>
      <form
        onSubmit={(e) => {
          e.preventDefault();
          if (validID(customer)) setParams({ customerId: customer, page: "1" });
        }}
      >
        <label>
          Identificador del cliente
          <input
            value={customer}
            onChange={(e) => setCustomer(e.target.value)}
            required
            pattern="[A-Za-z0-9][A-Za-z0-9_-]{0,63}"
          />
        </label>
        <Action type="submit">Ver reservas del cliente</Action>
      </form>
      {loading ? (
        <Busy />
      ) : error ? (
        <Issue error={error} retry={reload} />
      ) : (
        data && (
          <>
            <div className="operator-table-wrap">
              <table className="operator-table">
                <thead>
                  <tr>
                    <th>Reserva</th>
                    <th>Vehículo</th>
                    <th>Fechas</th>
                    <th>Estado</th>
                  </tr>
                </thead>
                <tbody>
                  {data.items.map((r) => (
                    <tr key={r.id}>
                      <td>
                        <Link to={"/operador/reservas?id=" + r.id}>{r.id}</Link>
                      </td>
                      <td>{r.vehicleId}</td>
                      <td>
                        {dateLabel(r.startsOn)} — {dateLabel(r.endsOn)}
                      </td>
                      <td>{r.status}</td>
                    </tr>
                  ))}
                </tbody>
              </table>
            </div>
            {!data.items.length && <p>No hay reservas para este conductor.</p>}
            <Action
              className="secondary"
              disabled={page <= 1}
              onClick={() =>
                setParams({ customerId: selected, page: String(page - 1) })
              }
            >
              Página anterior
            </Action>
            <Action
              className="secondary"
              disabled={page * 20 >= data.total}
              onClick={() =>
                setParams({ customerId: selected, page: String(page + 1) })
              }
            >
              Página siguiente
            </Action>
          </>
        )
      )}
    </section>
  );
}
