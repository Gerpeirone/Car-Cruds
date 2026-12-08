import {
  startTransition,
  useCallback,
  useEffect,
  useRef,
  useState,
} from "react";
import type { FormEvent, ReactNode } from "react";
import { Link, Navigate, useLocation, useNavigate } from "react-router-dom";
import {
  ArrowRight,
  CarFront,
  Eye,
  EyeOff,
  KeyRound,
  UserRound,
} from "lucide-react";
import { ApiError, errorMessage, request } from "./api";
import OperatorApp from "./operator/OperatorApp";
import CarArt from "./CarArt";
import "./account.css";

export type Account = {
  id: string;
  firstName: string;
  lastName: string;
  email: string;
  role: "client" | "employee" | "admin";
  dni?: string;
  phone?: string;
};

export function AccountPortal({
  catalog,
}: {
  catalog: (account: Account, expire: () => void) => ReactNode;
}) {
  const { pathname, search, state } = useLocation();
  const navigate = useNavigate();
  const [account, setAccount] = useState<Account | null>();
  const [error, setError] = useState("");
  const [loggingOut, setLoggingOut] = useState(false);
  const [reload, setReload] = useState(0);
  const expire = useCallback(() => setAccount(null), []);
  const registration = pathname === "/registro";
  const form = registration || pathname === "/iniciar-sesion";
  useEffect(() => {
    const controller = new AbortController();
    request<Account>("/v1/auth/me", "", { signal: controller.signal })
      .then((value) => {
        if (!controller.signal.aborted)
          setAccount((current) => (current === undefined ? value : current));
      })
      .catch((err) => {
        if (controller.signal.aborted) return;
        if (err instanceof ApiError && err.status === 401) {
          setAccount(null);
          setError("");
        } else {
          setError(errorMessage(err));
        }
      });
    return () => controller.abort();
  }, [reload]);
  async function logout() {
    setLoggingOut(true);
    setError("");
    try {
      await request("/v1/auth/logout", "", { method: "POST", body: "{}" });
      // React Router applies navigation as a transition. Clearing the account in
      // the same transition renders the home page once, instead of the
      // protected route redirecting to the login form first.
      startTransition(() => {
        navigate("/", { replace: true });
        setAccount(null);
      });
    } catch (err) {
      setError(errorMessage(err));
    } finally {
      setLoggingOut(false);
    }
  }
  const panelFor = (value: Account) =>
    value.role === "client" ? "/panel" : "/operador";
  const afterLogin = (value: Account) =>
    typeof state?.from === "string" &&
    /^\/operador(?:[/?]|$)/.test(state.from) &&
    value.role !== "client"
      ? state.from
      : panelFor(value);
  if (form && account) return <Navigate to={afterLogin(account)} replace />;
  if (pathname === "/panel" && account && account.role !== "client")
    return <Navigate to="/operador" replace />;
  if (account === undefined && error)
    return (
      <main className="account-layout" id="contenido">
        <section className="account-card">
          <h1>No pudimos verificar tu sesión</h1>
          <p role="alert">{error}</p>
          <p>
            La verificación está temporalmente no disponible. Volvé a intentar
            cuando se restablezca el servicio.
          </p>
          <button
            className="button"
            onClick={() => {
              setError("");
              setReload((value) => value + 1);
            }}
          >
            Volver a intentar
          </button>
        </section>
      </main>
    );
  if (!form && pathname !== "/" && account === undefined)
    return (
      <main className="account-layout">
        <p role="status">Verificando tu sesión…</p>
      </main>
    );
  if (!form && pathname !== "/" && account === null && !error)
    return (
      <Navigate
        to="/iniciar-sesion"
        state={{ from: pathname + search }}
        replace
      />
    );
  if (/^\/operador(?:\/|$)/.test(pathname) && account) {
    if (account.role !== "admin" && account.role !== "employee")
      return <Navigate to="/acceso-denegado" replace />;
    return (
      <OperatorApp
        key={account.id}
        accountID={account.id}
        role={account.role}
        expire={expire}
        logout={logout}
        error={error}
      />
    );
  }
  return (
    <div className="account-page">
      <a href="#contenido" className="skip-link">
        Saltar al contenido
      </a>
      <header className="account-header">
        <Link className="brand" to="/" aria-label="Car Cruds, inicio">
          <span className="brand-icon">
            <CarFront size={22} />
          </span>
          <span>
            car<span className="brand-dot">.</span>cruds
          </span>
        </Link>
        <nav aria-label="Cuenta">
          {account ? (
            <>
              <Link to={panelFor(account)}>Panel</Link>
              <Link to="/catalogo">Catálogo</Link>
              <Link to="/cuenta/mis-alquileres">Mis alquileres</Link>
              <Link to="/cuenta/reservas/consultar">Consultar reserva</Link>
              {account.role === "admin" && (
                <Link to="/flota/alta">Registrar vehículo</Link>
              )}
              <span className="account-name">{account.firstName}</span>
              <Link to="/perfil">Mi perfil</Link>
              <button
                className="text-button"
                onClick={logout}
                disabled={loggingOut}
              >
                {loggingOut ? "Cerrando sesión…" : "Cerrar sesión"}
              </button>
            </>
          ) : (
            <>
              <Link to="/iniciar-sesion">Iniciar sesión</Link>
              <Link className="button" to="/registro">
                Crear cuenta
              </Link>
            </>
          )}
        </nav>
      </header>
      {error && (
        <div className="notice error account-status" role="alert">
          {error}
          {!account && (
            <button
              className="text-button"
              onClick={() => {
                setError("");
                setAccount(undefined);
                setReload((value) => value + 1);
              }}
            >
              Volver a intentar
            </button>
          )}
        </div>
      )}
      {form ? (
        <main className="account-layout" id="contenido">
          <AccountForm
            key={pathname}
            registration={registration}
            onLogin={(value) => {
              setError("");
              setAccount(value);
              navigate(afterLogin(value), {
                replace: true,
                state: { created: registration },
              });
            }}
          />
          <div className="account-visual">
            <CarArt hero />
          </div>
        </main>
      ) : pathname === "/" ? (
        <main className="account-layout" id="contenido">
          <section className="account-card">
            <h1>Encontrá tu próximo auto</h1>
            <p className="muted">
              Explorá el catálogo de Car Cruds y compará los vehículos
              disponibles.
            </p>
            <div className="account-home-actions">
              <Link className="button" to="/catalogo">
                Explorar {account ? "el " : ""}catálogo <ArrowRight size={18} />
              </Link>
              {!account && (
                <Link className="button secondary" to="/registro">
                  Crear cuenta
                </Link>
              )}
            </div>
            {!account && (
              <p className="field-hint">
                Para explorar el catálogo y alquilar necesitás iniciar sesión.
              </p>
            )}
          </section>
          <div className="account-visual">
            <CarArt hero />
          </div>
        </main>
      ) : account && pathname === "/panel" ? (
        <main className="account-layout" id="contenido">
          <section className="account-card">
            {state?.created && (
              <p className="notice" role="status">
                Tu cuenta está creada.
              </p>
            )}
            <h1>Hola, {account.firstName}</h1>
            <p>Consultá la flota y administrá tus alquileres.</p>
            <Link className="button" to="/catalogo">
              Explorar el catálogo <ArrowRight size={18} />
            </Link>
          </section>
          <div className="account-visual">
            <CarArt hero />
          </div>
        </main>
      ) : account &&
        (pathname === "/acceso-denegado" ||
          (pathname === "/flota/alta" && account.role !== "admin")) ? (
        <main className="account-layout" id="contenido">
          <section className="account-card">
            <h1>Acceso denegado</h1>
            <p>Tu cuenta no tiene permiso para esta operación.</p>
            <Link to="/panel">Volver al panel</Link>
          </section>
        </main>
      ) : account && pathname === "/perfil" ? (
        <main className="account-layout" id="contenido">
          <section className="account-card">
            <h1>Mi perfil</h1>
            <dl>
              <dt>Nombre</dt>
              <dd>
                {account.firstName} {account.lastName}
              </dd>
              <dt>Correo electrónico</dt>
              <dd>{account.email}</dd>
              <dt>DNI</dt>
              <dd>{account.dni || "Sin registrar"}</dd>
              <dt>Teléfono</dt>
              <dd>{account.phone || "Sin registrar"}</dd>
            </dl>
            <Link className="button" to="/catalogo">
              Volver al catálogo
            </Link>
          </section>
        </main>
      ) : (
        account && (
          <main className="main-content" id="contenido">
            {catalog(account, expire)}
          </main>
        )
      )}
    </div>
  );
}

function AccountForm({
  registration,
  onLogin,
}: {
  registration: boolean;
  onLogin: (account: Account) => void;
}) {
  const [visible, setVisible] = useState(false);
  const [password, setPassword] = useState("");
  const [message, setMessage] = useState("");
  const [errors, setErrors] = useState<Record<string, string>>({});
  const [busy, setBusy] = useState(false);
  const lock = useRef(false);
  const strength = [
    Array.from(password).length >= 8,
    /\p{Lu}/u.test(password),
    /\p{Ll}/u.test(password),
    /[0-9]/.test(password),
    /[\p{S}\p{P}]/u.test(password),
  ].filter(Boolean).length;

  async function submit(event: FormEvent<HTMLFormElement>) {
    event.preventDefault();
    if (lock.current) return;
    setMessage("");
    const form = new FormData(event.currentTarget);
    const field = (name: string) => String(form.get(name) || "").trim();
    const email = field("email");
    const firstName = field("firstName"),
      lastName = field("lastName");
    const dni = field("dni"),
      phone = field("phone").replace(/[ ()-]/g, "");
    const passwordConfirmation = String(form.get("passwordConfirmation") || "");
    const issues: Record<string, string> = {};
    if (!/^[^\s@]+@[^\s@]+\.[^\s@]+$/.test(email) || email.length > 254)
      issues.email = "Ingresá un correo válido.";
    if (!password) issues.password = "Ingresá tu contraseña.";
    if (registration) {
      for (const [name, value] of Object.entries({ firstName, lastName })) {
        if (
          Array.from(value).length < 2 ||
          Array.from(value).length > 80 ||
          /\p{Cc}/u.test(value)
        )
          issues[name] = "Ingresá entre 2 y 80 caracteres.";
      }
      if (!/^[0-9]{7,8}$/.test(dni))
        issues.dni = "Ingresá los 7 u 8 dígitos de tu DNI.";
      if (!/^\+?[0-9]{8,15}$/.test(phone))
        issues.phone = "Ingresá entre 8 y 15 dígitos.";
      if (strength < 5 || new TextEncoder().encode(password).length > 1024)
        issues.password = "Revisá los requisitos de la contraseña.";
      if (!passwordConfirmation || password !== passwordConfirmation)
        issues.passwordConfirmation = "Las contraseñas no coinciden.";
    }
    setErrors(issues);
    if (Object.keys(issues).length) {
      (
        event.currentTarget.elements.namedItem(
          Object.keys(issues)[0],
        ) as HTMLInputElement
      )?.focus();
      return;
    }
    lock.current = true;
    setBusy(true);
    try {
      const body = registration
        ? {
            firstName,
            lastName,
            dni,
            phone,
            email,
            password,
            passwordConfirmation,
          }
        : { email, password };
      onLogin(
        await request<Account>(
          registration ? "/v1/auth/register" : "/v1/auth/login",
          "",
          { method: "POST", body: JSON.stringify(body) },
        ),
      );
    } catch (err) {
      if (err instanceof ApiError && err.field)
        setErrors({ [err.field]: err.detail });
      else
        setMessage(
          err instanceof ApiError && err.status === 401
            ? "El correo o la contraseña no son correctos."
            : errorMessage(err),
        );
    } finally {
      lock.current = false;
      setBusy(false);
    }
  }
  const input = (
    name: string,
    label: string,
    props: React.InputHTMLAttributes<HTMLInputElement> = {},
  ) => (
    <div className="account-field">
      <label htmlFor={"account-" + name}>{label}</label>
      <input
        id={"account-" + name}
        name={name}
        required
        aria-invalid={!!errors[name]}
        aria-describedby={errors[name] ? name + "-error" : undefined}
        {...props}
      />
      {errors[name] && (
        <small id={name + "-error"} role="alert">
          {errors[name]}
        </small>
      )}
    </div>
  );
  return (
    <section className="account-card">
      {registration ? (
        <UserRound aria-hidden="true" />
      ) : (
        <KeyRound aria-hidden="true" />
      )}
      <h1>{registration ? "Creá tu cuenta" : "Bienvenido de nuevo"}</h1>
      <p className="muted">
        {registration
          ? "Registrate para explorar la flota y gestionar tus alquileres."
          : "Ingresá a tu cuenta para continuar."}
      </p>
      <form
        className="account-form"
        onSubmit={submit}
        aria-busy={busy}
        noValidate
      >
        {registration && (
          <div className="account-fields">
            {input("firstName", "Nombre", {
              autoComplete: "given-name",
              maxLength: 80,
            })}
            {input("lastName", "Apellido", {
              autoComplete: "family-name",
              maxLength: 80,
            })}
            {input("dni", "DNI", { inputMode: "numeric", maxLength: 8 })}
            {input("phone", "Teléfono", { type: "tel", autoComplete: "tel" })}
          </div>
        )}
        {input("email", "Correo electrónico", {
          type: "email",
          autoComplete: registration ? "email" : "username",
        })}
        <div className="account-password">
          {input("password", "Contraseña", {
            type: visible ? "text" : "password",
            value: password,
            onChange: (e) => setPassword(e.target.value),
            autoComplete: registration ? "new-password" : "current-password",
          })}
          <button
            className="icon-button"
            type="button"
            onClick={() => setVisible(!visible)}
            aria-label={visible ? "Ocultar contraseña" : "Mostrar contraseña"}
          >
            {visible ? <EyeOff size={18} /> : <Eye size={18} />}
          </button>
        </div>
        {registration && (
          <>
            <meter
              aria-label="Fortaleza de la contraseña"
              min={0}
              max={5}
              value={strength}
            />
            <small>
              Usá al menos 8 caracteres con mayúscula, minúscula, número y
              símbolo.
            </small>
            {input("passwordConfirmation", "Confirmar contraseña", {
              type: visible ? "text" : "password",
              autoComplete: "new-password",
            })}
          </>
        )}
        {message && (
          <p className="notice error" role="alert">
            {message}
          </p>
        )}
        <button className="button full" disabled={busy}>
          {busy
            ? "Procesando…"
            : registration
              ? "Crear cuenta"
              : "Iniciar sesión"}{" "}
          <ArrowRight size={17} />
        </button>
      </form>
      <p className="account-alternate">
        {registration ? "¿Ya tenés cuenta? " : "¿No tenés cuenta? "}
        <Link to={registration ? "/iniciar-sesion" : "/registro"}>
          {registration ? "Iniciá sesión." : "Registrate."}
        </Link>
      </p>
    </section>
  );
}
