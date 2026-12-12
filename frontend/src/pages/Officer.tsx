import { useEffect, useState } from "react";
import { Link, useParams } from "react-router-dom";
import { api, message, money, type Application } from "../api";
import { Empty, Loading, Notice, PageHeading, Status } from "../ui";

const filters = ["ALL", "SUBMITTED", "UNDER_REVIEW", "APPROVED", "REJECTED"];
export function OfficerQueue() {
  const [status, setStatus] = useState("ALL");
  const [items, setItems] = useState<Application[]>([]);
  const [loading, setLoading] = useState(true);
  const [error, setError] = useState<unknown>(null);
  const [retry, setRetry] = useState(0);
  useEffect(() => {
    let alive = true;
    api
      .get<Application[]>("/applications", {
        params: status === "ALL" ? {} : { status },
      })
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
  }, [status, retry]);
  return (
    <section className="section container">
      <PageHeading
        eyebrow="OFFICER WORKSPACE"
        title="Application queue"
        description="Review applications and help borrowers move forward."
      />
      <div className="filter-row">
        <label htmlFor="status-filter">Filter by status</label>
        <select
          id="status-filter"
          value={status}
          onChange={(e) => {
            setLoading(true);
            setStatus(e.target.value);
          }}
        >
          {filters.map((f) => (
            <option value={f} key={f}>
              {f.replaceAll("_", " ")}
            </option>
          ))}
        </select>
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
      ) : items.length === 0 ? (
        <Empty
          title="No applications in this queue"
          action={<p className="muted">Try another status filter.</p>}
        />
      ) : (
        <div className="list">
          {items.map((item) => (
            <Link
              to={`/officer/${item.id}`}
              className="list-item"
              key={item.id}
            >
              <div>
                <span className="eyebrow">
                  #{item.id} · {item.applicantName}
                </span>
                <h2>{item.productName}</h2>
                <span className="muted">
                  {new Date(item.createdAt).toLocaleDateString()}
                </span>
              </div>
              <div className="list-end">
                <strong>{money(item.amount)}</strong>
                <Status status={item.status} />
              </div>
              <span className="arrow" aria-hidden="true">
                ↗
              </span>
            </Link>
          ))}
        </div>
      )}
    </section>
  );
}

export function OfficerDetail() {
  const { id } = useParams();
  const [item, setItem] = useState<Application | null>(null);
  const [loading, setLoading] = useState(true);
  const [error, setError] = useState<unknown>(null);
  const [actionError, setActionError] = useState("");
  const [comment, setComment] = useState("");
  const [saving, setSaving] = useState(false);
  const [retry, setRetry] = useState(0);
  useEffect(() => {
    let alive = true;
    api
      .get<Application>(`/applications/${id}`)
      .then(({ data }) => {
        if (alive) {
          setItem(data);
          setComment(data.officerComment || "");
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
  }, [id, retry]);
  async function act(action: "review" | "approve" | "reject") {
    if (!comment.trim()) {
      setActionError("Enter a comment before choosing a decision.");
      return;
    }
    setSaving(true);
    setActionError("");
    try {
      const { data } = await api.post<Application>(
        `/applications/${id}/${action}`,
        { comment: comment.trim() },
      );
      setItem(data);
      setRetry((n) => n + 1);
    } catch (e) {
      setActionError(message(e));
    } finally {
      setSaving(false);
    }
  }
  return (
    <section className="section container">
      <Link to="/officer" className="back-link">
        ← Back to queue
      </Link>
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
      ) : (
        item && (
          <>
            <div className="heading-row">
              <PageHeading
                eyebrow={`APPLICATION #${item.id}`}
                title={item.applicantName}
                description={item.productName}
              />
              <Status status={item.status} />
            </div>
            <div className="two-column">
              <div className="card detail-card">
                <h2>Applicant & loan details</h2>
                <dl className="detail-list">
                  <div>
                    <dt>Loan product</dt>
                    <dd>{item.productName}</dd>
                  </div>
                  <div>
                    <dt>Amount requested</dt>
                    <dd>{money(item.amount)}</dd>
                  </div>
                  <div>
                    <dt>Repayment period</dt>
                    <dd>{item.tenureMonths} months</dd>
                  </div>
                  <div>
                    <dt>Monthly EMI</dt>
                    <dd>{money(item.emi)}</dd>
                  </div>
                  <div>
                    <dt>Monthly income</dt>
                    <dd>{money(item.monthlyIncome)}</dd>
                  </div>
                  <div>
                    <dt>Employment</dt>
                    <dd>{item.employmentType}</dd>
                  </div>
                  <div>
                    <dt>Purpose</dt>
                    <dd>{item.purpose}</dd>
                  </div>
                  <div>
                    <dt>Submitted</dt>
                    <dd>{new Date(item.createdAt).toLocaleDateString()}</dd>
                  </div>
                </dl>
              </div>
              <div className="card detail-card">
                <h2>Decision</h2>
                <p className="muted">
                  A comment is required before choosing the next step.
                </p>
                <div className="field">
                  <label htmlFor="officer-comment">Comment</label>
                  <textarea
                    id="officer-comment"
                    rows={5}
                    value={comment}
                    onChange={(e) => {
                      setComment(e.target.value);
                      setActionError("");
                    }}
                    aria-required={
                      !["APPROVED", "REJECTED"].includes(item.status)
                    }
                    disabled={
                      saving || ["APPROVED", "REJECTED"].includes(item.status)
                    }
                  />
                </div>
                {actionError && (
                  <div className="notice error" role="alert">
                    {actionError}
                  </div>
                )}
                {["SUBMITTED", "UNDER_REVIEW"].includes(item.status) ? (
                  <div className="decision-actions">
                    {item.status === "SUBMITTED" && (
                      <button
                        className="button button-outline"
                        disabled={saving || !comment.trim()}
                        onClick={() => act("review")}
                      >
                        Mark under review
                      </button>
                    )}
                    {item.status === "UNDER_REVIEW" && (
                      <>
                        <button
                          className="button button-dark"
                          disabled={saving || !comment.trim()}
                          onClick={() => act("approve")}
                        >
                          Approve
                        </button>
                        <button
                          className="button button-danger"
                          disabled={saving || !comment.trim()}
                          onClick={() => act("reject")}
                        >
                          Reject
                        </button>
                      </>
                    )}
                  </div>
                ) : (
                  <p className="muted">
                    This application has already been decided.
                  </p>
                )}
              </div>
            </div>
          </>
        )
      )}
    </section>
  );
}
