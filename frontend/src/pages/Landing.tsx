import { useEffect, useState } from "react";
import { Link } from "react-router-dom";
import { api, calculateEmi, money, type Product } from "../api";
import { Loading, Notice } from "../ui";

export function Landing() {
  const [products, setProducts] = useState<Product[]>([]);
  const [loading, setLoading] = useState(true);
  const [error, setError] = useState<unknown>(null);
  const [retry, setRetry] = useState(0);
  const [productId, setProductId] = useState<number | null>(null);
  const [amount, setAmount] = useState(500000);
  const [months, setMonths] = useState(36);
  const [preview, setPreview] = useState<{
    emi: number;
    totalInterest: number;
  } | null>(null);
  const [previewError, setPreviewError] = useState(false);
  useEffect(() => {
    let alive = true;
    api
      .get<Product[]>("/products")
      .then(({ data }) => {
        if (alive) {
          setProducts(data.filter((p) => p.active));
          setProductId(
            (current) => current ?? data.find((p) => p.active)?.id ?? null,
          );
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
  const product = products.find((p) => p.id === productId);
  const valid =
    !!product &&
    amount >= product.minAmount &&
    amount <= product.maxAmount &&
    months >= product.minTenureMonths &&
    months <= product.maxTenureMonths;
  useEffect(() => {
    if (!valid) return;
    let alive = true;
    const timer = window.setTimeout(() => {
      api
        .post<{ emi: number; totalInterest: number }>("/loans/emi-preview", {
          productId,
          amount,
          tenureMonths: months,
        })
        .then(({ data }) => {
          if (alive) {
            setPreview(data);
            setPreviewError(false);
          }
        })
        .catch(() => {
          if (alive) {
            setPreview(null);
            setPreviewError(true);
          }
        });
    }, 300);
    return () => {
      alive = false;
      window.clearTimeout(timer);
    };
  }, [productId, amount, months, valid]);
  const emi =
    product && valid ? calculateEmi(amount, product.interestRate, months) : 0;
  const result = preview && valid ? preview.emi : emi;
  return (
    <>
      <section className="hero">
        <div className="container hero-grid">
          <div className="hero-copy">
            <span className="eyebrow hero-eyebrow">
              <span className="sparkle">✳</span> SMARTER BORROWING STARTS HERE
            </span>
            <h1>
              Big plans.
              <br />
              <em>Simple loans.</em>
            </h1>
            <p>
              From the first calculation to the final payment, know exactly
              where you stand. Your next chapter starts with a clearer way to
              borrow.
            </p>
            <div className="hero-actions">
              <Link to="/register" className="button button-accent">
                Explore your options <span aria-hidden="true">↗</span>
              </Link>
              <a href="#calculator" className="button button-light">
                Calculate your EMI ↓
              </a>
            </div>
            <div className="hero-proof">
              <div className="avatar-stack" aria-hidden="true">
                <span>A</span>
                <span>M</span>
                <span>R</span>
              </div>
              <span>
                Made for your next move,
                <br />
                <strong>whatever it looks like.</strong>
              </span>
            </div>
          </div>
          <div className="hero-art" aria-hidden="true">
            <div className="hero-orbit orbit-one" />
            <div className="hero-orbit orbit-two" />
            <div className="art-card art-card-back">
              <span>YOUR POSSIBILITIES</span>
              <b>∞</b>
            </div>
            <div className="art-card art-card-front">
              <div className="art-card-top">
                <span>loanly.</span>
                <span>✳</span>
              </div>
              <div className="art-card-circle">↗</div>
              <div>
                <small>YOUR FUTURE IS LOOKING UP</small>
                <strong>Make it happen.</strong>
              </div>
            </div>
            <div className="art-pill">✦ &nbsp; The next step is yours</div>
          </div>
        </div>
      </section>
      <section className="benefits">
        <div className="container benefits-inner">
          <div>
            <span className="benefit-icon">01 /</span>
            <strong>Know before you go</strong>
            <span>Clear numbers, no guesswork.</span>
          </div>
          <div>
            <span className="benefit-icon">02 /</span>
            <strong>Apply your way</strong>
            <span>A simple process, start to finish.</span>
          </div>
          <div>
            <span className="benefit-icon">03 /</span>
            <strong>Stay in the loop</strong>
            <span>Every update in one place.</span>
          </div>
        </div>
      </section>
      <section className="section calculator-section" id="calculator">
        <div className="container calculator-grid">
          <div className="section-copy">
            <span className="eyebrow">THE NUMBERS, MADE SIMPLE</span>
            <h2>
              See what works
              <br />
              <em>for you.</em>
            </h2>
            <p>
              Play with the numbers. Find a monthly payment that feels right. No
              commitment, just clarity.
            </p>
            <div className="decor-line" />
          </div>
          <div className="calculator card">
            <div className="card-heading">
              <span className="eyebrow">LOAN CALCULATOR</span>
              <span className="calculator-symbol" aria-hidden="true">
                ✳
              </span>
            </div>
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
            ) : products.length === 0 ? (
              <p>
                No loan products are available right now. Please check back
                later.
              </p>
            ) : (
              <>
                <label htmlFor="calc-product">Loan product</label>
                <select
                  id="calc-product"
                  value={productId ?? ""}
                  onChange={(e) => {
                    const selectedId = Number(e.target.value);
                    const next = products.find((p) => p.id === selectedId);
                    setProductId(selectedId);
                    setPreview(null);
                    if (next) {
                      setAmount(next.minAmount);
                      setMonths(next.minTenureMonths);
                    }
                  }}
                >
                  {products.map((p) => (
                    <option key={p.id} value={p.id}>
                      {p.name} · {p.interestRate}% p.a.
                    </option>
                  ))}
                </select>
                <div className="field-label">
                  <label htmlFor="calc-amount">Loan amount</label>
                  <strong>{money(amount)}</strong>
                </div>
                <input
                  id="calc-amount"
                  type="range"
                  min={product?.minAmount}
                  max={product?.maxAmount}
                  step="1000"
                  value={amount}
                  onChange={(e) => {
                    setAmount(Number(e.target.value));
                    setPreview(null);
                  }}
                />
                <div className="range-labels">
                  <span>{money(product?.minAmount || 0)}</span>
                  <span>{money(product?.maxAmount || 0)}</span>
                </div>
                <div className="field-label">
                  <label htmlFor="calc-tenure">Repayment period</label>
                  <strong>{months} months</strong>
                </div>
                <input
                  id="calc-tenure"
                  type="range"
                  min={product?.minTenureMonths}
                  max={product?.maxTenureMonths}
                  step="1"
                  value={months}
                  onChange={(e) => {
                    setMonths(Number(e.target.value));
                    setPreview(null);
                  }}
                />
                <div className="range-labels">
                  <span>{product?.minTenureMonths} months</span>
                  <span>{product?.maxTenureMonths} months</span>
                </div>
                <div className="estimate">
                  <span>Estimated monthly payment</span>
                  <strong>
                    {valid ? money(result) : "—"}
                    <small> / month</small>
                  </strong>
                  <span>
                    {previewError
                      ? "Estimate shown; live quote unavailable."
                      : "Indicative estimate. Final terms may vary."}
                  </span>
                </div>
                <Link to="/apply" className="button button-dark button-full">
                  Apply for a loan <span aria-hidden="true">↗</span>
                </Link>
              </>
            )}
          </div>
        </div>
      </section>
      <section className="bottom-cta">
        <div className="container">
          <span className="eyebrow">READY WHEN YOU ARE</span>
          <h2>
            Let's make your
            <br />
            next move <em>count.</em>
          </h2>
          <Link to="/register" className="button button-accent">
            Get started today ↗
          </Link>
        </div>
      </section>
    </>
  );
}
