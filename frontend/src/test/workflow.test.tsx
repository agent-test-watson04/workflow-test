import { afterEach, describe, expect, it, vi } from "vitest";
import { render, screen, waitFor, within } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { MemoryRouter, Route, Routes } from "react-router-dom";
import { api, type Application, type Product } from "../api";
import { Landing } from "../pages/Landing";
import { Apply } from "../pages/Apply";
import { ApplicationDetail } from "../pages/Applicant";
import { OfficerDetail } from "../pages/Officer";

const products: Product[] = [
  {
    id: 11,
    name: "Starter",
    interestRate: 10,
    minAmount: 1000,
    maxAmount: 100000,
    minTenureMonths: 6,
    maxTenureMonths: 36,
    active: true,
  },
  {
    id: 22,
    name: "Flexible",
    interestRate: 8,
    minAmount: 5000,
    maxAmount: 200000,
    minTenureMonths: 6,
    maxTenureMonths: 48,
    active: true,
  },
];
const application: Application = {
  id: "42",
  applicantId: "3",
  applicantName: "Alex",
  productId: 22,
  productName: "Flexible",
  amount: 12000,
  tenureMonths: 12,
  monthlyIncome: 30000,
  employmentType: "SALARIED",
  purpose: "Home improvements",
  status: "DRAFT",
  emi: 1044,
  officerComment: null,
  createdAt: "2025-01-01T00:00:00Z",
  decidedAt: null,
};
function page(path: string, element: React.ReactNode) {
  return render(
    <MemoryRouter initialEntries={[path]}>
      <Routes>
        <Route path={path.replace(/\d+$/, ":id")} element={element} />
        <Route
          path="/applications/:id"
          element={<div>Application saved</div>}
        />
      </Routes>
    </MemoryRouter>,
  );
}

afterEach(() => vi.restoreAllMocks());

describe("product selection and draft workflow", () => {
  it("looks up numeric product IDs in the landing calculator and preview request", async () => {
    const user = userEvent.setup();
    vi.spyOn(api, "get").mockResolvedValue({ data: products });
    const post = vi
      .spyOn(api, "post")
      .mockResolvedValue({ data: { emi: 500, totalInterest: 100 } });
    page("/", <Landing />);
    const select = await screen.findByLabelText("Loan product");
    await user.selectOptions(select, "22");
    expect(screen.getByLabelText("Loan amount")).toHaveAttribute("min", "5000");
    await waitFor(() =>
      expect(post).toHaveBeenCalledWith("/loans/emi-preview", {
        productId: 22,
        amount: 5000,
        tenureMonths: 6,
      }),
    );
  });

  async function fillApplication(user: ReturnType<typeof userEvent.setup>) {
    await user.selectOptions(
      await screen.findByLabelText("Choose a loan product"),
      "22",
    );
    await user.click(screen.getByRole("button", { name: /continue/i }));
    await user.clear(screen.getByLabelText("Loan amount (₹)"));
    await user.type(screen.getByLabelText("Loan amount (₹)"), "12000");
    await user.clear(screen.getByLabelText("Repayment period (months)"));
    await user.type(screen.getByLabelText("Repayment period (months)"), "12");
    await user.click(screen.getByRole("button", { name: /continue/i }));
    await user.clear(screen.getByLabelText("Monthly income (₹)"));
    await user.type(screen.getByLabelText("Monthly income (₹)"), "30000");
    await user.selectOptions(
      screen.getByLabelText("Employment type"),
      "SALARIED",
    );
    await user.type(
      screen.getByLabelText("What is the loan for?"),
      "Home improvements",
    );
    await user.click(screen.getByRole("button", { name: /continue/i }));
    expect(
      await screen.findByRole("button", { name: "Save draft" }),
    ).toBeEnabled();
  }

  it("saves a new draft without submitting, using a numeric productId", async () => {
    const user = userEvent.setup();
    vi.spyOn(api, "get").mockResolvedValue({ data: products });
    const post = vi.spyOn(api, "post").mockResolvedValue({ data: application });
    page("/apply", <Apply />);
    await fillApplication(user);
    await user.click(screen.getByRole("button", { name: "Save draft" }));
    expect(await screen.findByText("Application saved")).toBeInTheDocument();
    expect(post).toHaveBeenCalledWith(
      "/applications",
      expect.objectContaining({ productId: 22 }),
    );
    expect(post).not.toHaveBeenCalledWith(expect.stringContaining("/submit"));
  });

  it("submits an existing draft only after saving its changes", async () => {
    const user = userEvent.setup();
    vi.spyOn(api, "get").mockImplementation(async (url) => ({
      data: url === "/products" ? products : application,
    }));
    const put = vi.spyOn(api, "put").mockResolvedValue({ data: application });
    const post = vi.spyOn(api, "post").mockResolvedValue({ data: application });
    page("/apply/42", <Apply />);
    await screen.findByLabelText("Choose a loan product");
    await user.click(screen.getByRole("button", { name: /continue/i }));
    await user.click(screen.getByRole("button", { name: /continue/i }));
    await user.click(screen.getByRole("button", { name: /continue/i }));
    await user.click(
      screen.getByRole("button", { name: /submit application/i }),
    );
    expect(await screen.findByText("Application saved")).toBeInTheDocument();
    expect(put).toHaveBeenCalledWith(
      "/applications/42",
      expect.objectContaining({ productId: 22 }),
    );
    expect(post).toHaveBeenCalledWith("/applications/42/submit");
    expect(put.mock.invocationCallOrder[0]).toBeLessThan(
      post.mock.invocationCallOrder.find(
        (_, i) => post.mock.calls[i][0] === "/applications/42/submit",
      )!,
    );
  });
});

describe("application details and officer decisions", () => {
  it("renders the schedule's installment and principal-plus-interest payment", async () => {
    vi.spyOn(api, "get").mockImplementation(async (url) => ({
      data: url.endsWith("/schedule")
        ? [
            {
              installment: 7,
              dueDate: "2025-08-01",
              principal: 800,
              interest: 200,
              balance: 5000,
              paid: false,
            },
          ]
        : { ...application, status: "APPROVED" },
    }));
    page("/applications/42", <ApplicationDetail />);
    const table = await screen.findByRole("table");
    const row = within(table).getAllByRole("row")[1];
    expect(
      within(row)
        .getAllByRole("cell")
        .map((cell) => cell.textContent),
    ).toEqual(["7", expect.any(String), "₹1,000", "₹800", "₹200", "₹5,000"]);
  });

  it("requires a nonblank officer comment for review, approval, and rejection", async () => {
    const user = userEvent.setup();
    let status = "SUBMITTED";
    vi.spyOn(api, "get").mockImplementation(async () => ({
      data: { ...application, status },
    }));
    const post = vi.spyOn(api, "post").mockImplementation(async () => {
      status = "UNDER_REVIEW";
      return { data: { ...application, status } };
    });
    page("/officer/42", <OfficerDetail />);
    const comment = await screen.findByLabelText("Comment");
    const review = screen.getByRole("button", { name: "Mark under review" });
    expect(
      screen.queryByRole("button", { name: "Approve" }),
    ).not.toBeInTheDocument();
    expect(
      screen.queryByRole("button", { name: "Reject" }),
    ).not.toBeInTheDocument();
    expect(comment).toHaveAttribute("aria-required", "true");
    expect(review).toBeDisabled();
    await user.type(comment, "   ");
    expect(review).toBeDisabled();
    expect(post).not.toHaveBeenCalled();
    await user.type(comment, "Needs checking");
    expect(review).toBeEnabled();
    await user.click(review);
    await waitFor(() =>
      expect(post).toHaveBeenCalledWith("/applications/42/review", {
        comment: "Needs checking",
      }),
    );
    const approve = await screen.findByRole("button", { name: "Approve" });
    expect(approve).toBeDisabled();
    expect(screen.getByRole("button", { name: "Reject" })).toBeDisabled();
    await user.type(screen.getByLabelText("Comment"), "Ready to decide");
    expect(approve).toBeEnabled();
    expect(screen.getByRole("button", { name: "Reject" })).toBeEnabled();
  });
});
