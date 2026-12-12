import axios from "axios";

export type Role = "APPLICANT" | "OFFICER" | "ADMIN";
export type User = { id: string; name: string; email: string; role: Role };
export type Product = {
  id: number;
  name: string;
  minAmount: number;
  maxAmount: number;
  interestRate: number;
  minTenureMonths: number;
  maxTenureMonths: number;
  active: boolean;
};
export type ApplicationInput = {
  productId: number;
  amount: number;
  tenureMonths: number;
  monthlyIncome: number;
  employmentType: string;
  purpose: string;
};
export type Application = ApplicationInput & {
  id: string;
  applicantId: string;
  applicantName: string;
  productName: string;
  status: string;
  emi: number;
  officerComment: string | null;
  createdAt: string;
  decidedAt: string | null;
};
export type ScheduleRow = {
  installment: number;
  dueDate: string;
  principal: number;
  interest: number;
  balance: number;
  paid: boolean;
};

const baseURL = import.meta.env.VITE_API_BASE_URL || "/api";
export const api = axios.create({ baseURL });
let token: string | null = null;
export function setToken(value: string | null) {
  token = value;
}
api.interceptors.request.use((config) => {
  if (token) config.headers.Authorization = `Bearer ${token}`;
  return config;
});
export function message(error: unknown): string {
  if (axios.isAxiosError(error)) {
    if (error.response?.status === 401)
      return "Your session has expired. Please sign in again.";
    if (error.response?.status === 403)
      return "You do not have permission to do that.";
    if (error.response?.status === 404) return "This item could not be found.";
    return "The request could not be completed. Please check your details or try again.";
  }
  return "Something went wrong. Please try again.";
}
export const money = (value: number) =>
  new Intl.NumberFormat("en-IN", {
    style: "currency",
    currency: "INR",
    maximumFractionDigits: 0,
  }).format(value);

export function calculateEmi(
  amount: number,
  annualRate: number,
  months: number,
): number {
  if (
    !Number.isFinite(amount) ||
    !Number.isFinite(annualRate) ||
    !Number.isInteger(months) ||
    amount <= 0 ||
    annualRate < 0 ||
    months <= 0
  )
    return 0;
  const rate = annualRate / 1200;
  if (rate === 0) return amount / months;
  const factor = Math.pow(1 + rate, -months);
  return (amount * rate) / (1 - factor);
}
