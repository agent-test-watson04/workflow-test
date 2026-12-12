import { Navigate, Route, Routes } from "react-router-dom";
import { Guard } from "./auth";
import { Shell } from "./ui";
import { Landing } from "./pages/Landing";
import { AuthPage } from "./pages/AuthPage";
import { Dashboard, ApplicationDetail } from "./pages/Applicant";
import { Apply } from "./pages/Apply";
import { OfficerQueue, OfficerDetail } from "./pages/Officer";
import { ProductsAdmin, UsersAdmin } from "./pages/Admin";

export default function App() {
  return (
    <Routes>
      <Route element={<Shell />}>
        <Route index element={<Landing />} />
        <Route path="login" element={<AuthPage mode="login" />} />
        <Route path="register" element={<AuthPage mode="register" />} />
        <Route
          path="dashboard"
          element={
            <Guard roles={["APPLICANT"]}>
              <Dashboard />
            </Guard>
          }
        />
        <Route
          path="apply"
          element={
            <Guard roles={["APPLICANT"]}>
              <Apply />
            </Guard>
          }
        />
        <Route
          path="apply/:id"
          element={
            <Guard roles={["APPLICANT"]}>
              <Apply />
            </Guard>
          }
        />
        <Route
          path="applications/:id"
          element={
            <Guard roles={["APPLICANT"]}>
              <ApplicationDetail />
            </Guard>
          }
        />
        <Route
          path="officer"
          element={
            <Guard roles={["OFFICER"]}>
              <OfficerQueue />
            </Guard>
          }
        />
        <Route
          path="officer/:id"
          element={
            <Guard roles={["OFFICER"]}>
              <OfficerDetail />
            </Guard>
          }
        />
        <Route
          path="admin"
          element={
            <Guard roles={["ADMIN"]}>
              <ProductsAdmin />
            </Guard>
          }
        />
        <Route
          path="admin/users"
          element={
            <Guard roles={["ADMIN"]}>
              <UsersAdmin />
            </Guard>
          }
        />
        <Route path="*" element={<Navigate to="/" replace />} />
      </Route>
    </Routes>
  );
}
