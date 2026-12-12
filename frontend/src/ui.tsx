import { Link, NavLink, Outlet } from "react-router-dom";
import { useAuth, homeFor } from "./auth";
import { message } from "./api";

export function Shell() {
  const { user, logout } = useAuth();
  return (
    <div className="site">
      <header className="header">
        <div className="container nav">
          <Link to="/" className="brand" aria-label="Loanly home">
            <span className="brand-mark">L.</span> loanly
            <span className="brand-dot">.</span>
          </Link>
          <nav aria-label="Main navigation" className="nav-links">
            {user?.role === "APPLICANT" && (
              <>
                <NavLink to="/dashboard">My loans</NavLink>
                <NavLink to="/apply">Apply now</NavLink>
              </>
            )}
            {user?.role === "OFFICER" && (
              <NavLink to="/officer">Review queue</NavLink>
            )}
            {user?.role === "ADMIN" && (
              <>
                <NavLink to="/admin">Products</NavLink>
                <NavLink to="/admin/users">Users</NavLink>
              </>
            )}
          </nav>
          <div className="nav-actions">
            {user ? (
              <>
                <Link className="user-name" to={homeFor(user.role)}>
                  Hi, {user.name}
                </Link>
                <button
                  className="button button-outline button-small"
                  onClick={logout}
                >
                  Log out
                </button>
              </>
            ) : (
              <>
                <Link to="/login" className="button button-text button-small">
                  Log in
                </Link>
                <Link
                  to="/register"
                  className="button button-dark button-small"
                >
                  Get started <span aria-hidden="true">↗</span>
                </Link>
              </>
            )}
          </div>
        </div>
      </header>
      <main id="main">
        <Outlet />
      </main>
      <footer className="footer">
        <div className="container footer-inner">
          <span className="brand">
            loanly<span className="brand-dot">.</span>
          </span>
          <span>Borrow with clarity. Move with confidence.</span>
          <span>© {new Date().getFullYear()} Loanly</span>
        </div>
      </footer>
    </div>
  );
}
export function PageHeading({
  eyebrow,
  title,
  description,
}: {
  eyebrow: string;
  title: string;
  description?: string;
}) {
  return (
    <div className="page-heading">
      <span className="eyebrow">{eyebrow}</span>
      <h1>{title}</h1>
      {description && <p className="muted">{description}</p>}
    </div>
  );
}
export function Status({ status }: { status: string }) {
  return (
    <span className={`status status-${status.toLowerCase()}`}>
      {status.replaceAll("_", " ")}
    </span>
  );
}
export function Notice({
  error,
  retry,
}: {
  error: unknown;
  retry?: () => void;
}) {
  return (
    <div className="notice error" role="alert">
      {message(error)}{" "}
      {retry && (
        <button className="inline-button" onClick={retry}>
          Try again
        </button>
      )}
    </div>
  );
}
export function Empty({
  title,
  action,
}: {
  title: string;
  action?: React.ReactNode;
}) {
  return (
    <div className="empty">
      <div className="empty-icon" aria-hidden="true">
        ◇
      </div>
      <h2>{title}</h2>
      {action}
    </div>
  );
}
export function Loading() {
  return (
    <div className="loading" role="status">
      Loading…
    </div>
  );
}
