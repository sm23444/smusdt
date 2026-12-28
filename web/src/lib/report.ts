export interface Report {
  range: string;
  from: string;
  to: string;
  timezone: string;
  currency: string;
  kpi: {
    orders_total: number;
    orders_pending: number;
    orders_confirming: number;
    orders_success: number;
    orders_failed: number;
    gmv_paid: string;
    order_success_rate: string;
    notify_failed: number;
  };
  token_map: Record<string, number>;
  gmv_by_crypto: Record<string, string>;
  points: {
    date: string;
    orders_total: number;
    orders_paid: number;
    orders_success: number;
    orders_failed: number;
    gmv_paid: string;
  }[];
}
export function format(value: string | number, digits = 0) {
  return Number(value).toLocaleString("zh-CN", { minimumFractionDigits: digits, maximumFractionDigits: digits });
}
export const palette = ["#4664ec", "#14b2a1", "#9167e9", "#ed9b39", "#e96891", "#499cdd", "#8091b0"];
