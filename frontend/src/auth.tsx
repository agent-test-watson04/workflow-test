import { createContext, useContext, useState, type ReactNode } from "react";
import { Navigate, useLocation } from "react-router-dom";
import { api, setToken, type Role, type User } from "./api";

type Session = { token: string; user: User };
type AuthContextValue = {
  user: User | null;
  authenticate: (path: "login" | "register", input: object) => Promise<void>;
  logout: () => void;
  updateUser: (user: User) => void;
};
const AuthContext = createContext<AuthContextValue | null>(null);
const storageKey = "loanly.session";

function restore(): Session | null {
  try {
    const value = JSON.parse(
      sessionStorage.getItem(storageKey) || "null",
    ) as Session | null;
    if (
      value &&
      typeof value.token === "string" &&
      value.token &&
      value.user &&
      ["APPLICANT", "OFFICER", "ADMIN"].includes(value.user.role)
    ) {
      setToken(value.token);
      return value;
    }
  } catch {
    /* Invalid stored session: start signed out. */
  }
  sessionStorage.removeItem(storageKey);
  return null;
}

export function AuthProvider({ children }: { children: ReactNode }) {
  const [session, setSession] = useState<Session | null>(restore);
  async function authenticate(path: "login" | "register", input: object) {
    const { data } = await api.post<Session>(`/auth/${path}`, input);
    setToken(data.token);
    sessionStorage.setItem(storageKey, JSON.stringify(data));
    setSession(data);
  }
  function logout() {
    setToken(null);
    sessionStorage.removeItem(storageKey);
    setSession(null);
  }
  function updateUser(user: User) {
    if (!session) return;
    const next = { ...session, user };
    sessionStorage.setItem(storageKey, JSON.stringify(next));
    setSession(next);
  }
  return (
    <AuthContext.Provider
      value={{ user: session?.user ?? null, authenticate, logout, updateUser }}
    >
      {children}
    </AuthContext.Provider>
  );
}
export function useAuth() {
  const context = useContext(AuthContext);
  if (!context) throw new Error("AuthProvider is required");
  return context;
}
export function homeFor(role: Role) {
  return role === "ADMIN"
    ? "/admin"
    : role === "OFFICER"
      ? "/officer"
      : "/dashboard";
}
export function Guard({
  roles,
  children,
}: {
  roles: Role[];
  children: ReactNode;
}) {
  const { user } = useAuth();
  const location = useLocation();
  if (!user)
    return <Navigate to="/login" replace state={{ from: location.pathname }} />;
  if (!roles.includes(user.role))
    return <Navigate to={homeFor(user.role)} replace />;
  return <>{children}</>;
}
