import { useState } from "react";
import { useForm } from "react-hook-form";
import { zodResolver } from "@hookform/resolvers/zod";
import { z } from "zod";
import { Link, Navigate, useLocation, useNavigate } from "react-router-dom";
import { message } from "../api";
import { homeFor, useAuth } from "../auth";

const schema = z.object({
  name: z.string().trim().min(2, "Enter your name (at least 2 characters)."),
  email: z.email("Enter a valid email address."),
  password: z.string().min(8, "Use at least 8 characters."),
});
type Values = z.infer<typeof schema>;
export function AuthPage({ mode }: { mode: "login" | "register" }) {
  const { user, authenticate } = useAuth();
  const navigate = useNavigate();
  const location = useLocation();
  const [error, setError] = useState("");
  const {
    register,
    handleSubmit,
    formState: { errors, isSubmitting },
  } = useForm<Values>({
    resolver: zodResolver(schema),
    defaultValues: {
      name: mode === "login" ? "Guest" : "",
      email: "",
      password: "",
    },
  });
  if (user) return <Navigate to={homeFor(user.role)} replace />;
  async function submit(values: Values) {
    setError("");
    try {
      await authenticate(
        mode,
        mode === "login"
          ? { email: values.email, password: values.password }
          : values,
      );
      const session = JSON.parse(
        sessionStorage.getItem("loanly.session") || "{}",
      );
      const from = location.state?.from as string | undefined;
      navigate(
        from && from.startsWith("/") && !from.startsWith("//")
          ? from
          : homeFor(session.user.role),
        { replace: true },
      );
    } catch (e) {
      setError(message(e));
    }
  }
  return (
    <div className="auth-bg">
      <div className="container auth-layout">
        <div className="auth-intro">
          <span className="eyebrow">WELCOME TO LOANLY</span>
          <h1>
            Your plans deserve
            <br />
            <em>a head start.</em>
          </h1>
          <p>
            One simple place to explore, apply, and stay on top of your loan.
          </p>
          <div className="auth-decoration" aria-hidden="true">
            ✳
          </div>
        </div>
        <div className="card auth-card">
          <span className="eyebrow">
            {mode === "register" ? "LET’S GET STARTED" : "GOOD TO SEE YOU"}
          </span>
          <h2>
            {mode === "register" ? "Create your account" : "Welcome back"}
          </h2>
          <p className="muted">
            {mode === "register"
              ? "A few details and you’re on your way."
              : "Sign in to pick up where you left off."}
          </p>
          <form onSubmit={handleSubmit(submit)} noValidate>
            {mode === "register" && (
              <div className="field">
                <label htmlFor="name">Full name</label>
                <input
                  id="name"
                  autoComplete="name"
                  aria-invalid={!!errors.name}
                  aria-describedby={errors.name ? "name-error" : undefined}
                  {...register("name")}
                />
                {errors.name && (
                  <span id="name-error" className="field-error">
                    {errors.name.message}
                  </span>
                )}
              </div>
            )}
            <div className="field">
              <label htmlFor="email">Email address</label>
              <input
                id="email"
                type="email"
                autoComplete="email"
                aria-invalid={!!errors.email}
                aria-describedby={errors.email ? "email-error" : undefined}
                {...register("email")}
              />
              {errors.email && (
                <span id="email-error" className="field-error">
                  {errors.email.message}
                </span>
              )}
            </div>
            <div className="field">
              <label htmlFor="password">Password</label>
              <input
                id="password"
                type="password"
                autoComplete={
                  mode === "register" ? "new-password" : "current-password"
                }
                aria-invalid={!!errors.password}
                aria-describedby={
                  errors.password ? "password-error" : undefined
                }
                {...register("password")}
              />
              {errors.password && (
                <span id="password-error" className="field-error">
                  {errors.password.message}
                </span>
              )}
            </div>
            {error && (
              <div className="notice error" role="alert">
                {error}
              </div>
            )}
            <button
              className="button button-dark button-full"
              disabled={isSubmitting}
            >
              {isSubmitting
                ? "Please wait…"
                : mode === "register"
                  ? "Create account ↗"
                  : "Log in ↗"}
            </button>
          </form>
          <p className="auth-switch">
            {mode === "register"
              ? "Already have an account?"
              : "New to Loanly?"}{" "}
            <Link to={mode === "register" ? "/login" : "/register"}>
              {mode === "register" ? "Log in" : "Create an account"}
            </Link>
          </p>
        </div>
      </div>
    </div>
  );
}
