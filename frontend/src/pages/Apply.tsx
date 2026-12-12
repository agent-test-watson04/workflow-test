import { useEffect, useState } from "react";
import { useForm, useWatch } from "react-hook-form";
import { zodResolver } from "@hookform/resolvers/zod";
import { z } from "zod";
import { useNavigate, useParams } from "react-router-dom";
import {
  api,
  calculateEmi,
  message,
  money,
  type Application,
  type Product,
} from "../api";
import { Loading, Notice, PageHeading } from "../ui";

const schema = z.object({
  productId: z.number().int().positive("Choose a loan product."),
  amount: z.coerce.number<number>().positive("Enter a loan amount."),
  tenureMonths: z.coerce
    .number<number>()
    .int()
    .positive("Enter a repayment period."),
  monthlyIncome: z.coerce
    .number<number>()
    .positive("Enter your monthly income."),
  employmentType: z.string().min(1, "Select your employment type."),
  purpose: z
    .string()
    .trim()
    .min(10, "Tell us a little more (at least 10 characters)."),
});
type Values = z.infer<typeof schema>;
const steps = ["Your loan", "Amount & term", "About you", "Review"];
export function Apply() {
  const { id } = useParams();
  const navigate = useNavigate();
  const [products, setProducts] = useState<Product[]>([]);
  const [loading, setLoading] = useState(true);
  const [loadError, setLoadError] = useState<unknown>(null);
  const [error, setError] = useState("");
  const [savedId, setSavedId] = useState<string | null>(null);
  const [retry, setRetry] = useState(0);
  const [step, setStep] = useState(0);
  const [quote, setQuote] = useState<{
    emi: number;
    totalInterest: number;
    key: string;
  } | null>(null);
  const [quoteError, setQuoteError] = useState(false);
  const {
    register,
    handleSubmit,
    control,
    trigger,
    reset,
    setError: setFieldError,
    formState: { errors, isSubmitting },
  } = useForm<Values>({
    resolver: zodResolver(schema),
    defaultValues: {
      productId: 0,
      amount: 0,
      tenureMonths: 0,
      monthlyIncome: 0,
      employmentType: "",
      purpose: "",
    },
  });
  const values = useWatch({ control });
  const product = products.find((p) => p.id === values.productId);
  const quoteKey = `${values.productId}:${values.amount}:${values.tenureMonths}`;
  useEffect(() => {
    let alive = true;
    Promise.all([
      api.get<Product[]>("/products"),
      id ? api.get<Application>(`/applications/${id}`) : Promise.resolve(null),
    ])
      .then(([productsResponse, applicationResponse]) => {
        if (!alive) return;
        setProducts(productsResponse.data.filter((p) => p.active));
        if (applicationResponse) {
          if (applicationResponse.data.status !== "DRAFT")
            throw new Error("Only draft applications can be edited.");
          const {
            productId,
            amount,
            tenureMonths,
            monthlyIncome,
            employmentType,
            purpose,
          } = applicationResponse.data;
          reset({
            productId,
            amount,
            tenureMonths,
            monthlyIncome,
            employmentType,
            purpose,
          });
        }
        setLoadError(null);
      })
      .catch((e) => {
        if (alive) setLoadError(e);
      })
      .finally(() => {
        if (alive) setLoading(false);
      });
    return () => {
      alive = false;
    };
  }, [id, reset, retry]);
  useEffect(() => {
    if (
      !product ||
      Number(values.amount) < product.minAmount ||
      Number(values.amount) > product.maxAmount ||
      Number(values.tenureMonths) < product.minTenureMonths ||
      Number(values.tenureMonths) > product.maxTenureMonths
    ) {
      return;
    }
    let alive = true;
    const timer = window.setTimeout(
      () =>
        api
          .post<{ emi: number; totalInterest: number }>("/loans/emi-preview", {
            productId: product.id,
            amount: Number(values.amount),
            tenureMonths: Number(values.tenureMonths),
          })
          .then(({ data }) => {
            if (alive) {
              setQuote({ ...data, key: quoteKey });
              setQuoteError(false);
            }
          })
          .catch(() => {
            if (alive) {
              setQuote(null);
              setQuoteError(true);
            }
          }),
      300,
    );
    return () => {
      alive = false;
      window.clearTimeout(timer);
    };
  }, [product, values.amount, values.tenureMonths, quoteKey]);
  async function next() {
    const fields: (keyof Values)[][] = [
      ["productId"],
      ["amount", "tenureMonths"],
      ["monthlyIncome", "employmentType", "purpose"],
    ];
    if (!(await trigger(fields[step]))) return;
    if (step === 1 && product) {
      let invalid = false;
      if (
        Number(values.amount) < product.minAmount ||
        Number(values.amount) > product.maxAmount
      ) {
        setFieldError("amount", {
          message: `Choose between ${money(product.minAmount)} and ${money(product.maxAmount)}.`,
        });
        invalid = true;
      }
      if (
        Number(values.tenureMonths) < product.minTenureMonths ||
        Number(values.tenureMonths) > product.maxTenureMonths
      ) {
        setFieldError("tenureMonths", {
          message: `Choose between ${product.minTenureMonths} and ${product.maxTenureMonths} months.`,
        });
        invalid = true;
      }
      if (invalid) return;
    }
    setStep((n) => n + 1);
  }
  async function save(input: Values, submitApplication: boolean) {
    setError("");
    if (
      !product ||
      !product.active ||
      input.amount < product.minAmount ||
      input.amount > product.maxAmount ||
      input.tenureMonths < product.minTenureMonths ||
      input.tenureMonths > product.maxTenureMonths
    ) {
      setStep(1);
      setError(
        "Please check that your loan amount and term are within the product limits.",
      );
      return;
    }
    try {
      const response =
        id || savedId
          ? await api.put<Application>(`/applications/${id || savedId}`, input)
          : await api.post<Application>("/applications", input);
      setSavedId(response.data.id);
      if (submitApplication) {
        try {
          await api.post(`/applications/${response.data.id}/submit`);
        } catch (e) {
          setError(
            `Your application was saved as a draft, but submission failed. Please retry. ${message(e)}`,
          );
          return;
        }
      }
      navigate(`/applications/${response.data.id}`, { replace: true });
    } catch (e) {
      setError(message(e));
    }
  }
  const estimate = product
    ? calculateEmi(
        Number(values.amount),
        product.interestRate,
        Number(values.tenureMonths),
      )
    : 0;
  const liveEmi = quote?.key === quoteKey ? quote.emi : estimate;
  return (
    <section className="section container apply-page">
      <PageHeading
        eyebrow="LET'S GET MOVING"
        title={id ? "Continue your application" : "Apply for a loan"}
        description="One step at a time. Review your details, then save a draft or submit."
      />
      {loading ? (
        <Loading />
      ) : loadError ? (
        <Notice error={loadError} retry={() => setRetry((n) => n + 1)} />
      ) : products.length === 0 ? (
        <p className="empty">
          No loan products are currently available. Please check back later.
        </p>
      ) : (
        <div className="apply-layout">
          <nav className="step-nav" aria-label="Application progress">
            <ol>
              {steps.map((label, index) => (
                <li
                  key={label}
                  className={
                    index === step ? "current" : index < step ? "done" : ""
                  }
                  aria-current={index === step ? "step" : undefined}
                >
                  <span>
                    {index < step ? "✓" : String(index + 1).padStart(2, "0")}
                  </span>
                  {label}
                </li>
              ))}
            </ol>
          </nav>
          <form
            className="card apply-card"
            onSubmit={handleSubmit((input) => save(input, true))}
            noValidate
          >
            <span className="eyebrow">STEP {step + 1} OF 4</span>
            <h2>{steps[step]}</h2>
            {step === 0 && (
              <div className="field">
                <label htmlFor="productId">Choose a loan product</label>
                <select
                  id="productId"
                  {...register("productId", {
                    setValueAs: (value: string) =>
                      value === "" ? 0 : Number(value),
                  })}
                  aria-invalid={!!errors.productId}
                >
                  <option value="">Select a product</option>
                  {products.map((p) => (
                    <option key={p.id} value={p.id}>
                      {p.name} · {p.interestRate}% p.a.
                    </option>
                  ))}
                </select>
                {errors.productId && (
                  <span className="field-error" role="alert">
                    {errors.productId.message}
                  </span>
                )}
                {product && (
                  <p className="hint">
                    Borrow {money(product.minAmount)}–{money(product.maxAmount)}{" "}
                    for {product.minTenureMonths}–{product.maxTenureMonths}{" "}
                    months.
                  </p>
                )}
              </div>
            )}
            {step === 1 && (
              <>
                <div className="field">
                  <label htmlFor="amount">Loan amount (₹)</label>
                  <input
                    id="amount"
                    type="number"
                    min={product?.minAmount}
                    max={product?.maxAmount}
                    {...register("amount")}
                    aria-invalid={!!errors.amount}
                  />
                  {errors.amount && (
                    <span className="field-error" role="alert">
                      {errors.amount.message}
                    </span>
                  )}
                </div>
                <div className="field">
                  <label htmlFor="tenureMonths">
                    Repayment period (months)
                  </label>
                  <input
                    id="tenureMonths"
                    type="number"
                    min={product?.minTenureMonths}
                    max={product?.maxTenureMonths}
                    {...register("tenureMonths")}
                    aria-invalid={!!errors.tenureMonths}
                  />
                  {errors.tenureMonths && (
                    <span className="field-error" role="alert">
                      {errors.tenureMonths.message}
                    </span>
                  )}
                </div>
                {product && (
                  <div className="estimate">
                    <span>Estimated monthly payment</span>
                    <strong>
                      {estimate ? money(liveEmi) : "—"}
                      <small> / month</small>
                    </strong>
                    <span>
                      {quoteError
                        ? "Indicative estimate; live quote unavailable."
                        : "Final terms subject to approval."}
                    </span>
                  </div>
                )}
              </>
            )}
            {step === 2 && (
              <>
                <div className="field">
                  <label htmlFor="monthlyIncome">Monthly income (₹)</label>
                  <input
                    id="monthlyIncome"
                    type="number"
                    min="1"
                    {...register("monthlyIncome")}
                    aria-invalid={!!errors.monthlyIncome}
                  />
                  {errors.monthlyIncome && (
                    <span className="field-error" role="alert">
                      {errors.monthlyIncome.message}
                    </span>
                  )}
                </div>
                <div className="field">
                  <label htmlFor="employmentType">Employment type</label>
                  <select
                    id="employmentType"
                    {...register("employmentType")}
                    aria-invalid={!!errors.employmentType}
                  >
                    <option value="">Select employment type</option>
                    <option value="SALARIED">Salaried</option>
                    <option value="SELF_EMPLOYED">Self-employed</option>
                    <option value="OTHER">Other</option>
                  </select>
                  {errors.employmentType && (
                    <span className="field-error" role="alert">
                      {errors.employmentType.message}
                    </span>
                  )}
                </div>
                <div className="field">
                  <label htmlFor="purpose">What is the loan for?</label>
                  <textarea
                    id="purpose"
                    rows={4}
                    {...register("purpose")}
                    aria-invalid={!!errors.purpose}
                  />
                  {errors.purpose && (
                    <span className="field-error" role="alert">
                      {errors.purpose.message}
                    </span>
                  )}
                </div>
              </>
            )}
            {step === 3 && (
              <div className="review">
                <p className="muted">
                  Take a moment to check the details before you send your
                  application.
                </p>
                <dl className="detail-list">
                  <div>
                    <dt>Product</dt>
                    <dd>{product?.name}</dd>
                  </div>
                  <div>
                    <dt>Amount</dt>
                    <dd>{money(Number(values.amount))}</dd>
                  </div>
                  <div>
                    <dt>Term</dt>
                    <dd>{values.tenureMonths} months</dd>
                  </div>
                  <div>
                    <dt>Estimated EMI</dt>
                    <dd>{money(liveEmi)}</dd>
                  </div>
                  <div>
                    <dt>Monthly income</dt>
                    <dd>{money(Number(values.monthlyIncome))}</dd>
                  </div>
                  <div>
                    <dt>Employment</dt>
                    <dd>{values.employmentType}</dd>
                  </div>
                  <div>
                    <dt>Purpose</dt>
                    <dd>{values.purpose}</dd>
                  </div>
                </dl>
              </div>
            )}
            {error && (
              <div className="notice error" role="alert">
                {error}
              </div>
            )}
            <div className="form-actions">
              {step > 0 && (
                <button
                  type="button"
                  className="button button-outline"
                  onClick={() => {
                    setError("");
                    setStep((n) => n - 1);
                  }}
                >
                  ← Back
                </button>
              )}
              {step < 3 ? (
                <button
                  type="button"
                  className="button button-dark"
                  onClick={next}
                >
                  Continue ↗
                </button>
              ) : (
                <>
                  <button
                    type="button"
                    className="button button-outline"
                    disabled={isSubmitting}
                    onClick={handleSubmit((input) => save(input, false))}
                  >
                    Save draft
                  </button>
                  <button
                    type="submit"
                    className="button button-dark"
                    disabled={isSubmitting}
                  >
                    {isSubmitting ? "Saving…" : "Submit application ↗"}
                  </button>
                </>
              )}
            </div>
          </form>
        </div>
      )}
    </section>
  );
}
