import { describe, expect, it } from "vitest";
import { formatInventoryQuantity } from "./inventoryUnits";

describe("formatInventoryQuantity", () => {
  it("keeps invariant unit labels and pluralizes regular nouns", () => {
    expect(formatInventoryQuantity(2_000, "each")).toBe("2 each");
    expect(formatInventoryQuantity(180_000, "each")).toBe("180 each");
    expect(formatInventoryQuantity(2_000, "unit")).toBe("2 units");
    expect(formatInventoryQuantity(3_000, "box")).toBe("3 boxes");
    expect(formatInventoryQuantity(300_000, "pair")).toBe("300 pairs");
    expect(formatInventoryQuantity(1_000, "kit")).toBe("1 kit");
    expect(formatInventoryQuantity(4_000, "kit")).toBe("4 kits");
  });

  it("keeps short measurement units stable and handles fractional quantities", () => {
    expect(formatInventoryQuantity(8_000, "kg")).toBe("8 kg");
    expect(formatInventoryQuantity(1_500, "kg")).toBe("1.5 kg");
    expect(formatInventoryQuantity(0, "unit")).toBe("0 units");
  });
});
