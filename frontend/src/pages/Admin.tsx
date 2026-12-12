import { useEffect, useState } from "react";
import { useForm } from "react-hook-form";
import { zodResolver } from "@hookform/resolvers/zod";
import { z } from "zod";
import {
  api,
  message,
  money,
  type Product,
  type Role,
  type User,
} from "../api";
import { useAuth } from "../auth";
import { Empty, Loading, Notice, PageHeading, Status } from "../ui";

const productSchema = z
  .object({
    name: z.string().trim().min(2, "Enter a product name."),
    minAmount: z.coerce
      .number<number>()
      .positive("Minimum must be greater than zero."),
    maxAmount: z.coerce
      .number<number>()
      .positive("Maximum must be greater than zero."),
    interestRate: z.coerce
      .number<number>()
      .min(0, "Rate cannot be negative.")
      .max(100, "Rate must be at most 100%."),
    minTenureMonths: z.coerce
      .number<number>()
      .int()
      .positive("Minimum term must be positive."),
    maxTenureMonths: z.coerce
      .number<number>()
      .int()
      .positive("Maximum term must be positive."),
    active: z.boolean(),
  })
  .refine((p) => p.maxAmount >= p.minAmount, {
    path: ["maxAmount"],
    message: "Maximum must be at least the minimum.",
  })
  .refine((p) => p.maxTenureMonths >= p.minTenureMonths, {
    path: ["maxTenureMonths"],
    message: "Maximum must be at least the minimum.",
  });
type ProductValues = z.infer<typeof productSchema>;
const blank: ProductValues = {
  name: "",
  minAmount: 0,
  maxAmount: 0,
  interestRate: 0,
  minTenureMonths: 0,
  maxTenureMonths: 0,
  active: true,
};
export function ProductsAdmin() {
  const [items, setItems] = useState<Product[]>([]);
  const [loading, setLoading] = useState(true);
  const [error, setError] = useState<unknown>(null);
  const [saveError, setSaveError] = useState("");
  const [editing, setEditing] = useState<number | null>(null);
  const [showForm, setShowForm] = useState(false);
  const [busyId, setBusyId] = useState<number | null>(null);
  const [retry, setRetry] = useState(0);
  const {
    register,
    handleSubmit,
    reset,
    formState: { errors, isSubmitting },
  } = useForm<ProductValues>({
    resolver: zodResolver(productSchema),
    defaultValues: blank,
  });
  useEffect(() => {
    let alive = true;
    api
      .get<Product[]>("/products")
      .then(({ data }) => {
        if (alive) {
          setItems(data);
          setError(null);
        }
      })
      .catch((e) => {
        if (alive) setError(e);
      })
      .finally(() => {
        if (alive) setLoading(false);
      });
    return () => {
      alive = false;
    };
  }, [retry]);
  function open(item?: Product) {
    setEditing(item?.id ?? null);
    reset(item ?? blank);
    setSaveError("");
    setShowForm(true);
  }
  async function save(values: ProductValues) {
    setSaveError("");
    try {
      if (editing !== null) await api.put(`/products/${editing}`, values);
      else await api.post("/products", values);
      setShowForm(false);
      setRetry((n) => n + 1);
    } catch (e) {
      setSaveError(message(e));
    }
  }
  async function deactivate(item: Product) {
    if (
      !window.confirm(
        `Deactivate ${item.name}? It will no longer be available for new applications.`,
      )
    )
      return;
    setBusyId(item.id);
    setSaveError("");
    try {
      await api.delete(`/products/${item.id}`);
      setRetry((n) => n + 1);
    } catch (e) {
      setSaveError(message(e));
    } finally {
      setBusyId(null);
    }
  }
  return (
    <section className="section container">
      <div className="heading-row">
        <PageHeading
          eyebrow="ADMIN WORKSPACE"
          title="Loan products"
          description="Keep your product catalogue up to date."
        />
        <button className="button button-dark" onClick={() => open()}>
          Add product ↗
        </button>
      </div>
      {saveError && (
        <div className="notice error" role="alert">
          {saveError}
        </div>
      )}
      {showForm && (
        <form
          className="card admin-form"
          onSubmit={handleSubmit(save)}
          noValidate
        >
          <div className="heading-row">
            <h2>{editing ? "Edit product" : "New product"}</h2>
            <button
              type="button"
              className="inline-button"
              onClick={() => setShowForm(false)}
            >
              Cancel
            </button>
          </div>
          <div className="form-grid">
            <div className="field">
              <label htmlFor="product-name">Name</label>
              <input id="product-name" {...register("name")} />
              {errors.name && (
                <span className="field-error">{errors.name.message}</span>
              )}
            </div>
            {(
              [
                "minAmount",
                "maxAmount",
                "interestRate",
                "minTenureMonths",
                "maxTenureMonths",
              ] as const
            ).map((field) => (
              <div className="field" key={field}>
                <label htmlFor={field}>
                  {
                    {
                      minAmount: "Minimum amount (₹)",
                      maxAmount: "Maximum amount (₹)",
                      interestRate: "Annual interest rate (%)",
                      minTenureMonths: "Minimum term (months)",
                      maxTenureMonths: "Maximum term (months)",
                    }[field]
                  }
                </label>
                <input
                  id={field}
                  type="number"
                  step={field === "interestRate" ? "0.01" : "1"}
                  {...register(field)}
                />
                {errors[field] && (
                  <span className="field-error">{errors[field].message}</span>
                )}
              </div>
            ))}
          </div>
          <label className="checkbox">
            <input type="checkbox" {...register("active")} /> Active for new
            applications
          </label>
          <button className="button button-dark" disabled={isSubmitting}>
            {isSubmitting ? "Saving…" : "Save product"}
          </button>
        </form>
      )}
      {loading ? (
        <Loading />
      ) : error ? (
        <Notice
          error={error}
          retry={() => {
            setLoading(true);
            setRetry((n) => n + 1);
          }}
        />
      ) : items.length === 0 ? (
        <Empty
          title="No products yet"
          action={
            <button className="button button-accent" onClick={() => open()}>
              Create your first product
            </button>
          }
        />
      ) : (
        <div className="list">
          {items.map((item) => (
            <div className="list-item" key={item.id}>
              <div>
                <span className="eyebrow">{item.interestRate}% P.A.</span>
                <h2>{item.name}</h2>
                <span className="muted">
                  {money(item.minAmount)}–{money(item.maxAmount)} ·{" "}
                  {item.minTenureMonths}–{item.maxTenureMonths} months
                </span>
              </div>
              <div className="list-end">
                <Status status={item.active ? "ACTIVE" : "INACTIVE"} />
                <div className="row-actions">
                  <button className="inline-button" onClick={() => open(item)}>
                    Edit
                  </button>
                  {item.active && (
                    <button
                      className="inline-button danger-text"
                      disabled={busyId === item.id}
                      onClick={() => deactivate(item)}
                    >
                      Deactivate
                    </button>
                  )}
                </div>
              </div>
            </div>
          ))}
        </div>
      )}
    </section>
  );
}

export function UsersAdmin() {
  const { user: currentUser, updateUser } = useAuth();
  const [items, setItems] = useState<User[]>([]);
  const [loading, setLoading] = useState(true);
  const [error, setError] = useState<unknown>(null);
  const [saveError, setSaveError] = useState("");
  const [busyId, setBusyId] = useState<string | null>(null);
  const [retry, setRetry] = useState(0);
  useEffect(() => {
    let alive = true;
    api
      .get<User[]>("/users")
      .then(({ data }) => {
        if (alive) {
          setItems(data);
          setError(null);
        }
      })
      .catch((e) => {
        if (alive) setError(e);
      })
      .finally(() => {
        if (alive) setLoading(false);
      });
    return () => {
      alive = false;
    };
  }, [retry]);
  async function update(item: User, patch: { name?: string; role?: Role }) {
    setBusyId(item.id);
    setSaveError("");
    try {
      const { data } = await api.put<User>(`/users/${item.id}`, {
        name: patch.name ?? item.name,
        role: patch.role ?? item.role,
      });
      setItems((old) => old.map((u) => (u.id === item.id ? data : u)));
      if (item.id === currentUser?.id) updateUser(data);
    } catch (e) {
      setSaveError(message(e));
    } finally {
      setBusyId(null);
    }
  }
  return (
    <section className="section container">
      <PageHeading
        eyebrow="ADMIN WORKSPACE"
        title="User management"
        description="Manage names and access for your team."
      />
      {saveError && (
        <div className="notice error" role="alert">
          {saveError}
        </div>
      )}
      {loading ? (
        <Loading />
      ) : error ? (
        <Notice
          error={error}
          retry={() => {
            setLoading(true);
            setRetry((n) => n + 1);
          }}
        />
      ) : items.length === 0 ? (
        <Empty title="No users found" />
      ) : (
        <div className="list">
          {items.map((item) => (
            <div className="list-item user-row" key={item.id}>
              <div>
                <h2>{item.name}</h2>
                <span className="muted">{item.email}</span>
              </div>
              <div className="user-controls">
                <button
                  className="inline-button"
                  disabled={busyId === item.id}
                  onClick={() => {
                    const name = window.prompt("Edit name", item.name)?.trim();
                    if (name && name !== item.name) update(item, { name });
                  }}
                >
                  Edit name
                </button>
                <label htmlFor={`role-${item.id}`}>Role</label>
                <select
                  id={`role-${item.id}`}
                  disabled={busyId === item.id || item.id === currentUser?.id}
                  value={item.role}
                  onChange={(e) =>
                    update(item, { role: e.target.value as Role })
                  }
                >
                  <option value="APPLICANT">Applicant</option>
                  <option value="OFFICER">Officer</option>
                  <option value="ADMIN">Admin</option>
                </select>
              </div>
            </div>
          ))}
        </div>
      )}
    </section>
  );
}
