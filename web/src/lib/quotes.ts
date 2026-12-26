export const modes = { market: "市场汇率", constant: "固定汇率", offset: "固定浮动", factor: "比例浮动" };
export type Mode = keyof typeof modes;
export function mode(value: string): Mode {
  if (!value) return "market";
  if (value.startsWith("~")) return "factor";
  return /^[+-]/.test(value) ? "offset" : "constant";
}
export function formula(value: string, fiat: string) {
  switch (mode(value)) {
    case "constant":
      return value + " " + fiat;
    case "factor":
      return "基准汇率 × " + value.slice(1);
    case "offset":
      return "基准汇率 " + value[0] + " " + value.slice(1);
    default:
      return "跟随基准汇率";
  }
}
export function amount(value: number | string | undefined) {
  if (value === undefined || !Number.isFinite(Number(value))) return "—";
  const [integer, fraction] = String(value).split(".");
  if (/[eE]/.test(String(value))) return String(value);
  return integer.replace(/\B(?=(\d{3})+(?!\d))/g, ",") + (fraction ? "." + fraction : "");
}
export function ordered(codes: string[]) {
  const priority = ["CNY", "USD", "USDT", "USDC", "TRX", "ETH", "BNB", "GRAM"];
  return [...new Set(codes)].sort(
    (a, b) => (priority.indexOf(a) + 1 || Infinity) - (priority.indexOf(b) + 1 || Infinity) || a.localeCompare(b)
  );
}
