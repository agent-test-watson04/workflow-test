import { describe, expect, it, vi } from "vitest";
import { render, screen, waitFor } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { MemoryRouter, Route, Routes } from "react-router-dom";
import { calculateEmi } from "../api";
import { AuthProvider, Guard } from "../auth";
import { AuthPage } from "../pages/AuthPage";

describe("EMI calculation", () => {
  it("handles regular rates, zero interest, and invalid input", () => {
    expect(calculateEmi(100000, 12, 12)).toBeCloseTo(8884.88, 2);
    expect(calculateEmi(12000, 0, 12)).toBe(1000);
    expect(calculateEmi(-1, 12, 12)).toBe(0);
    expect(calculateEmi(1000, 12, 0)).toBe(0);
  });
});

function renderRoutes(initial: string) {
  return render(
    <MemoryRouter initialEntries={[initial]}>
      <AuthProvider>
        <Routes>
          <Route path="/login" element={<AuthPage mode="login" />} />
          <Route path="/register" element={<AuthPage mode="register" />} />
          <Route
            path="/dashboard"
            element={
              <Guard roles={["APPLICANT"]}>
                <div>Applicant dashboard</div>
              </Guard>
            }
          />
          <Route
            path="/officer"
            element={
              <Guard roles={["OFFICER"]}>
                <div>Officer queue</div>
              </Guard>
            }
          />
          <Route
            path="/admin"
            element={
              <Guard roles={["ADMIN"]}>
                <div>Admin area</div>
              </Guard>
            }
          />
        </Routes>
      </AuthProvider>
    </MemoryRouter>,
  );
}

describe("route guards", () => {
  it("redirects unauthenticated users to login", async () => {
    renderRoutes("/dashboard");
    expect(
      await screen.findByRole("heading", { name: "Welcome back" }),
    ).toBeInTheDocument();
  });
  it("restores a session and redirects the wrong role to its own area", async () => {
    sessionStorage.setItem(
      "loanly.session",
      JSON.stringify({
        token: "example-token",
        user: {
          id: "1",
          name: "Tessa",
          email: "t@example.com",
          role: "OFFICER",
        },
      }),
    );
    renderRoutes("/admin");
    expect(await screen.findByText("Officer queue")).toBeInTheDocument();
    expect(screen.queryByText("Admin area")).not.toBeInTheDocument();
  });
  it("rejects a corrupt stored session", async () => {
    sessionStorage.setItem("loanly.session", "{");
    renderRoutes("/dashboard");
    expect(
      await screen.findByRole("heading", { name: "Welcome back" }),
    ).toBeInTheDocument();
  });
});

describe("registration form", () => {
  it("shows field validation errors and does not submit invalid data", async () => {
    const user = userEvent.setup();
    const post = vi.spyOn((await import("../api")).api, "post");
    renderRoutes("/register");
    await user.click(
      screen.getByRole("button", { name: /create account ↗/i }),
    );
    expect(await screen.findByText(/enter your name/i)).toBeInTheDocument();
    expect(screen.getByText(/enter a valid email/i)).toBeInTheDocument();
    expect(screen.getByText(/at least 8 characters/i)).toBeInTheDocument();
    expect(post).not.toHaveBeenCalled();
    post.mockRestore();
  });
  it("validates a short password even when other fields are present", async () => {
    const user = userEvent.setup();
    renderRoutes("/register");
    await user.type(screen.getByLabelText("Full name"), "Taylor Lee");
    await user.type(
      screen.getByLabelText("Email address"),
      "taylor@example.com",
    );
    await user.type(screen.getByLabelText("Password"), "short");
    await user.click(
      screen.getByRole("button", { name: /create account ↗/i }),
    );
    await waitFor(() =>
      expect(screen.getByText(/at least 8 characters/i)).toBeInTheDocument(),
    );
  });
});
