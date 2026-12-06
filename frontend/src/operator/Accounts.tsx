import { Link } from "react-router-dom";
import { useState } from "react";
import { ApiError } from "../api";
import type { FormEvent } from "react";
import type { Account } from "../AccountPortal";
import {
  Action,
  Back,
  Heading,
  Issue,
  Success,
  Busy,
  useCommand,
  useLoad,
  useOperator,
} from "./shared";
const isAccounts = (d: { items: Account[] }) =>
  !!d &&
  Array.isArray(d.items) &&
  d.items.every(
    (a) =>
      typeof a.id === "string" &&
      ["admin", "employee", "client"].includes(a.role),
  );
export function Accounts() {
  const [page, setPage] = useState(1);
  const { data, error, loading, reload } = useLoad<{ items: Account[] }>(
    "/v1/admin/accounts?page=" + page,
    isAccounts,
  );
  const { call } = useOperator();
  const command = useCommand();
  const [issue, setIssue] = useState<unknown>();
  const [success, setSuccess] = useState("");
  async function save(event: FormEvent<HTMLFormElement>, a: Account) {
    event.preventDefault();
    const role = String(new FormData(event.currentTarget).get("role"));
    setIssue(undefined);
    setSuccess("");
    await command.run(async () => {
      try {
        await call("/v1/admin/accounts/" + a.id, {
          method: "PUT",
          body: JSON.stringify({ role, expectedRole: a.role }),
        });
        setSuccess(
          "Rol actualizado para " +
            a.email +
            ". Se aplica al renovar la sesión o volver a ingresar.",
        );
        reload();
      } catch (err) {
        setIssue(
          err instanceof ApiError && err.code === "CONFLICT"
            ? new Error("Debe conservarse al menos un administrador.")
            : err,
        );
      }
    });
  }
  return (
    <>
      <Back to="/operador/personal">Volver a personal</Back>
      <Heading title="Cuentas y roles." />
      <p>
        El registro crea una cuenta CUSTOMER. El rol de acceso es independiente
        del registro laboral y sus integraciones.
      </p>
      {!!issue && <Issue error={issue} />}{" "}
      {success && <Success>{success}</Success>}
      {loading ? (
        <Busy />
      ) : error ? (
        <Issue error={error} retry={reload} />
      ) : (
        data && (
          <div className="operator-table-wrap">
            <table className="operator-table">
              <thead>
                <tr>
                  <th>Cuenta</th>
                  <th>Permisos</th>
                </tr>
              </thead>
              <tbody>
                {data.items.map((a) => (
                  <tr key={a.id}>
                    <td>
                      {a.firstName} {a.lastName}
                      <small>{a.email}</small>
                      <Link to={"/operador/clientes/" + a.id}>
                        Gestionar licencia
                      </Link>
                    </td>
                    <td>
                      <form onSubmit={(e) => save(e, a)}>
                        <label>
                          Rol de {a.email}
                          <select
                            name="role"
                            defaultValue={a.role}
                            key={a.role}
                          >
                            <option value="client">CUSTOMER</option>
                            <option value="employee">EMPLOYEE</option>
                            <option value="admin">ADMIN</option>
                          </select>
                        </label>
                        <Action type="submit" busy={command.busy}>
                          Guardar rol
                        </Action>
                      </form>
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
          </div>
        )
      )}
    </>
  );
}
