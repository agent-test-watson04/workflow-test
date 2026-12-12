import { useEffect, useState } from "react";
import { Link, useParams } from "react-router-dom";
import { api, money, type Application, type ScheduleRow } from "../api";
import { Empty, Loading, Notice, PageHeading, Status } from "../ui";

export function Dashboard() {
  const [items, setItems] = useState<Application[]>([]);
  const [loading, setLoading] = useState(true);
  const [error, setError] = useState<unknown>(null);
  const [retry, setRetry] = useState(0);
  useEffect(() => {
    let alive = true;
    api
      .get<Application[]>("/applications/me")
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
  return (
    <section className="section container">
      <div className="heading-row">
        <PageHeading
          eyebrow="YOUR SPACE"
          title="My applications"
          description="All your loan applications, right where you need them."
        />
        <Link to="/apply" className="button button-dark">
          New application ↗
        </Link>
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
          title="No applications yet"
          action={
            <Link to="/apply" className="button button-accent">
              Start an application ↗
            </Link>
          }
        />
      ) : (
        <div className="list">
          {items.map((item) => (
            <Link
              className="list-item"
              to={`/applications/${item.id}`}
              key={item.id}
            >
              <div>
                <span className="eyebrow">APPLICATION #{item.id}</span>
                <h2>{item.productName}</h2>
                <span className="muted">
                  Applied {new Date(item.createdAt).toLocaleDateString()}
                </span>
              </div>
              <div className="list-end">
                <strong>{money(item.amount)}</strong>
                <Status status={item.status} />
              </div>
              <span aria-hidden="true" className="arrow">
                ↗
              </span>
            </Link>
          ))}
        </div>
      )}
    </section>
  );
}

const milestones = ["DRAFT", "SUBMITTED", "UNDER_REVIEW", "APPROVED"];
export function ApplicationDetail() {
  const { id } = useParams();
  const [item, setItem] = useState<Application | null>(null);
  const [schedule, setSchedule] = useState<ScheduleRow[]>([]);
  const [scheduleLoading, setScheduleLoading] = useState(true);
  const [loading, setLoading] = useState(true);
  const [error, setError] = useState<unknown>(null);
  const [scheduleError, setScheduleError] = useState<unknown>(null);
  const [retry, setRetry] = useState(0);
  useEffect(() => {
    let alive = true;
    api
      .get<Application>(`/applications/${id}`)
      .then(({ data }) => {
        if (alive) {
          setItem(data);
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
  useEffect(() => {
    if (!item || item.status !== "APPROVED") return;
    let alive = true;
    api
      .get<ScheduleRow[]>(`/applications/${id}/schedule`)
      .then(({ data }) => {
        if (alive) {
          setSchedule(data);
          setScheduleError(null);
        }
      })
      .catch((e) => {
        if (alive) setScheduleError(e);
      })
      .finally(() => {
        if (alive) setScheduleLoading(false);
      });
    return () => {
      alive = false;
    };
  }, [id, item, retry]);
  return (
    <section className="section container">
      <Link to="/dashboard" className="back-link">
        ← Back to applications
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
                title={item.productName}
                description={`Submitted ${new Date(item.createdAt).toLocaleDateString()}`}
              />
              <Status status={item.status} />
            </div>
            <div className="two-column">
              <div className="card detail-card">
                <h2>Application overview</h2>
                <dl className="detail-list">
                  <div>
                    <dt>Loan amount</dt>
                    <dd>{money(item.amount)}</dd>
                  </div>
                  <div>
                    <dt>Monthly EMI</dt>
                    <dd>{money(item.emi)}</dd>
                  </div>
                  <div>
                    <dt>Loan term</dt>
                    <dd>{item.tenureMonths} months</dd>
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
                </dl>
                {item.status === "DRAFT" && (
                  <Link className="button button-dark" to={`/apply/${item.id}`}>
                    Continue application ↗
                  </Link>
                )}
                {item.officerComment && (
                  <div className="comment">
                    <strong>Officer's note</strong>
                    <p>{item.officerComment}</p>
                  </div>
                )}
              </div>
              <div className="card detail-card">
                <h2>Where things stand</h2>
                <ol className="timeline">
                  {milestones.map((step, index) => (
                    <li
                      key={step}
                      className={
                        milestones.indexOf(item.status) >= index
                          ? "complete"
                          : ""
                      }
                    >
                      <span className="timeline-dot" />
                      <div>
                        <strong>{step.replaceAll("_", " ")}</strong>
                        {step === "APPROVED" && item.decidedAt && (
                          <small>
                            {new Date(item.decidedAt).toLocaleDateString()}
                          </small>
                        )}
                      </div>
                    </li>
                  ))}
                  {item.status === "REJECTED" && (
                    <li className="complete">
                      <span className="timeline-dot" />
                      <strong>REJECTED</strong>
                    </li>
                  )}
                </ol>
              </div>
            </div>
            {item.status === "APPROVED" && (
              <div className="card schedule-card">
                <h2>Repayment schedule</h2>
                {scheduleLoading ? (
                  <Loading />
                ) : scheduleError ? (
                  <Notice
                    error={scheduleError}
                    retry={() => {
                      setScheduleLoading(true);
                      setRetry((n) => n + 1);
                    }}
                  />
                ) : schedule.length === 0 ? (
                  <p className="muted">
                    No repayment schedule is available yet.
                  </p>
                ) : (
                  <div className="table-scroll">
                    <table>
                      <thead>
                        <tr>
                          <th>Payment</th>
                          <th>Due date</th>
                          <th>EMI</th>
                          <th>Principal</th>
                          <th>Interest</th>
                          <th>Balance</th>
                        </tr>
                      </thead>
                      <tbody>
                        {schedule.map((row) => (
                          <tr key={row.installment}>
                            <td>{row.installment}</td>
                            <td>
                              {new Date(row.dueDate).toLocaleDateString()}
                            </td>
                            <td>{money(row.principal + row.interest)}</td>
                            <td>{money(row.principal)}</td>
                            <td>{money(row.interest)}</td>
                            <td>{money(row.balance)}</td>
                          </tr>
                        ))}
                      </tbody>
                    </table>
                  </div>
                )}
              </div>
            )}
          </>
        )
      )}
    </section>
  );
}
