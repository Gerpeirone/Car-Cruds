import { useCallback, useEffect, useState } from "react";
import type { ReactNode } from "react";
import {
  Link,
  NavLink,
  Navigate,
  Route,
  Routes,
  useLocation,
  useParams,
} from "react-router-dom";
import {
  ArrowUpRight,
  CarFront,
  CalendarDays,
  ClipboardList,
  LayoutDashboard,
  LogOut,
  Menu,
  ShieldCheck,
  UserCog,
  HeartPulse,
  Dumbbell,
  Users,
} from "lucide-react";
import { ApiError, request } from "../api";
import { Heading, OperatorContext, useOperator } from "./shared";
import type { Call } from "./shared";
import { Fleet, VehicleEditor } from "./Vehicles";
import { Customers, CustomerCreate, CustomerEditor } from "./Customers";
import { Accounts } from "./Accounts";
import { ReservationCreate } from "./Booking";
import { Reservations, Maintenance } from "./Rentals";
import {
  Clinic,
  ClinicRequestView,
  Memberships,
  Staff,
  StaffCreate,
  StaffEditor,
} from "./Staff";
import "./operator.css";

type OperatorRole = "admin" | "employee";

function allowedSection(path: string, role: OperatorRole) {
  return (
    role === "admin" ||
    /^\/operador\/clientes\/[A-Za-z0-9_-]+$/.test(path) ||
    [
      "/operador",
      "/operador/acceso",
      "/operador/flota",
      "/operador/clientes",
      "/operador/clientes/nuevo",
      "/operador/reservas",
      "/operador/reservas/nueva",
      "/operador/mantenimiento",
    ].includes(path.replace(/\/$/, ""))
  );
}

export default function OperatorApp({
  accountID,
  role,
  logout,
  expire,
  error,
}: {
  role: OperatorRole;
  accountID: string;
  logout: () => void;
  expire: () => void;
  error: string;
}) {
  const { pathname } = useLocation();
  const call: Call = useCallback(
    async <T,>(path: string, options?: RequestInit) => {
      try {
        return await request<T>(path, "", options);
      } catch (err) {
        if (
          err instanceof ApiError &&
          err.status === 401 &&
          !options?.signal?.aborted
        )
          expire();
        throw err;
      }
    },
    [expire],
  );
  useEffect(() => {
    document.title = "Car Cruds · Panel del operador";
    document.querySelector<HTMLElement>("main h1")?.focus();
    window.scrollTo(0, 0);
  }, [pathname]);
  if (!allowedSection(pathname, role))
    return <Navigate to="/acceso-denegado" replace />;
  return (
    <OperatorContext.Provider value={{ call, role, accountID, logout }}>
      <OperatorShell>
        {error && <p role="alert">{error}</p>}
        <Routes>
          <Route path="/operador" element={<Dashboard />} />
          <Route
            path="/operador/acceso"
            element={<Navigate to="/operador" replace />}
          />
          <Route path="/operador/flota" element={<Fleet />} />
          <Route
            path="/operador/flota/nuevo"
            element={<VehicleEditor key="new" />}
          />
          <Route path="/operador/flota/:id" element={<VehicleEditor />} />
          <Route path="/operador/clientes" element={<Customers />} />
          <Route path="/operador/clientes/nuevo" element={<CustomerCreate />} />
          <Route path="/operador/clientes/:id" element={<CustomerEditor />} />
          <Route path="/operador/reservas" element={<Reservations />} />
          <Route
            path="/operador/reservas/nueva"
            element={<ReservationCreate />}
          />
          <Route path="/operador/mantenimiento" element={<Maintenance />} />
          <Route path="/operador/personal" element={<Staff />} />
          <Route path="/operador/cuentas" element={<Accounts />} />
          <Route path="/operador/personal/nuevo" element={<StaffCreate />} />
          <Route path="/operador/hospital" element={<Clinic />} />
          <Route
            path="/operador/hospital/:requestId"
            element={<ClinicRequestView />}
          />
          <Route path="/operador/gimnasio" element={<Memberships />} />
          {/* Rutas anteriores, conservadas para enlaces ya compartidos. */}
          <Route
            path="/operador/personal/membresias"
            element={<Navigate to="/operador/gimnasio" replace />}
          />
          <Route
            path="/operador/personal/turnos"
            element={<Navigate to="/operador/hospital" replace />}
          />
          <Route
            path="/operador/personal/turnos/:requestId"
            element={<LegacyRequest />}
          />
          <Route path="/operador/personal/:id" element={<StaffEditor />} />
          <Route path="*" element={<Navigate to="/operador" replace />} />
        </Routes>
      </OperatorShell>
    </OperatorContext.Provider>
  );
}
function LegacyRequest() {
  const { requestId = "" } = useParams();
  return (
    <Navigate
      to={`/operador/hospital/${encodeURIComponent(requestId)}`}
      replace
    />
  );
}
function OperatorShell({ children }: { children: ReactNode }) {
  const { role, logout } = useOperator();
  const [open, setOpen] = useState(false);
  const location = useLocation();
  useEffect(() => setOpen(false), [location.pathname]);
  const groups = [
    ["RESUMEN", [["/operador", "Resumen", LayoutDashboard]]],
    [
      "OPERACIONES",
      [
        ["/operador/flota", "Flota", CarFront],
        ["/operador/clientes", "Clientes", Users],
        ["/operador/reservas", "Reservas", ClipboardList],
        ["/catalogo", "Alquilar", CarFront],
        ["/cuenta/mis-alquileres", "Mis alquileres", CalendarDays],
        ["/operador/mantenimiento", "Mantenimiento", CalendarDays],
      ],
    ],
    [
      "GESTIÓN DE PERSONAL",
      [
        ["/operador/personal", "Personal", UserCog],
        ["/operador/hospital", "Hospital", HeartPulse],
        ["/operador/gimnasio", "Gimnasio", Dumbbell],
      ],
    ],
  ] as const;
  return (
    <div className="operator-shell">
      <a href="#operator-content" className="skip-link">
        Saltar al contenido
      </a>
      <aside className={`operator-sidebar ${open ? "is-open" : ""}`}>
        <Link to="/operador" className="brand brand-light">
          <span className="brand-icon">
            <CarFront size={23} />
          </span>
          car<span className="brand-dot">.</span>cruds
        </Link>
        <span className="sidebar-caption">PANEL DEL OPERADOR</span>
        <nav aria-label="Navegación del operador">
          {groups
            .filter(
              ([title]) => title !== "GESTIÓN DE PERSONAL" || role === "admin",
            )
            .map(([title, items]) => (
              <div className="sidebar-group" key={title}>
                <span className="sidebar-group-title" aria-hidden="true">
                  {title}
                </span>
                {items.map(([path, label, Icon]) => (
                  <NavLink key={path} to={path} end={path === "/operador"}>
                    <Icon size={18} />
                    {label}
                  </NavLink>
                ))}
              </div>
            ))}
        </nav>
        <div className="sidebar-bottom">
          <span>
            <ShieldCheck size={16} />
            {role === "admin" ? "Administrador" : "Empleado"}
          </span>
          <button onClick={logout}>
            <LogOut size={16} />
            Cerrar sesión
          </button>
        </div>
      </aside>
      <div className="operator-main">
        <header className="operator-topbar">
          <button
            className="icon-button operator-menu"
            aria-label="Abrir menú del operador"
            aria-expanded={open}
            onClick={() => setOpen(!open)}
          >
            <Menu />
          </button>
          <span>Un buen día para poner todo en marcha.</span>
          <span className="operator-badge">
            <span /> {role === "admin" ? "ADMINISTRADOR" : "EMPLEADO"}
          </span>
        </header>
        <main id="operator-content" className="operator-content">
          {children}
        </main>
        <footer className="operator-footer">
          CAR CRUDS · CADA VIAJE EMPIEZA CON UNA BUENA OPERACIÓN.
        </footer>
      </div>
    </div>
  );
}
function Dashboard() {
  const { role } = useOperator();
  const cards = [
    {
      to: "/operador/flota",
      title: "Una flota lista para salir.",
      text:
        role === "employee"
          ? "Consultá los vehículos, sus tarifas y su estado."
          : "Registrá autos, actualizá tarifas y administrá su disponibilidad.",
      icon: CarFront,
      label: role === "admin" ? "Gestionar flota" : "Consultar flota",
    },
    {
      to: "/operador/clientes",
      title: "Personas, antes que kilómetros.",
      text: "Registrá conductores y consultá sus datos y licencia.",
      icon: Users,
      label: "Consultar clientes",
    },
    {
      to: "/operador/reservas",
      title: "Del retiro a la vuelta.",
      text: "Consultá una reserva por su código y acompañá su ciclo.",
      icon: ClipboardList,
      label: "Operar una reserva",
    },
    {
      to: "/operador/mantenimiento",
      title: "Cuidamos el próximo viaje.",
      text: "Bloqueá fechas para preparar y mantener los vehículos.",
      icon: CalendarDays,
      label: "Programar mantenimiento",
    },
    {
      to: "/operador/hospital",
      title: "Turnos sin vueltas.",
      text: "Pedí y seguí los turnos médicos del personal con el hospital.",
      icon: HeartPulse,
      label: "Ir a Hospital",
    },
    {
      to: "/operador/gimnasio",
      title: "Bienestar a la vista.",
      text: "Consultá la evidencia de membresía que envía el gimnasio.",
      icon: Dumbbell,
      label: "Ir a Gimnasio",
    },
    {
      to: "/operador/personal",
      title: "Un equipo que también se cuida.",
      text: "Gestioná el personal, sus membresías del gimnasio y sus turnos médicos.",
      icon: UserCog,
      label: "Gestionar personal",
    },
  ];
  return (
    <>
      <Heading
        eyebrow="BIENVENIDO AL CENTRO DE OPERACIONES"
        title="Todo en su lugar."
      />
      <section className="operator-welcome">
        <div>
          <span className="eyebrow">TU EQUIPO, EN MOVIMIENTO</span>
          <h2>
            Menos vueltas.
            <br />
            <em>Más control.</em>
          </h2>
          <p>
            Elegí una tarea y seguí cada operación con información actualizada.
          </p>
        </div>
        <CarFront size={125} strokeWidth={0.8} />
      </section>
      <div className="operator-dashboard">
        {cards
          .filter((card) => allowedSection(card.to, role))
          .map((card) => (
            <Link className="operator-task" key={card.to} to={card.to}>
              <card.icon size={27} />
              <h2>{card.title}</h2>
              <p>{card.text}</p>
              <span>
                {card.label}
                <ArrowUpRight size={18} />
              </span>
            </Link>
          ))}
      </div>
    </>
  );
}
