import { cleanup, render } from "@testing-library/react";
import { afterEach, describe, expect, it } from "vitest";
import { MarkdownLite, sanitizeReply } from "./SafeMarkdown";

afterEach(cleanup);

describe("SafeMarkdown", () => {
  it("renders model text without interpreting HTML or links", () => {
    const { container } = render(
      <MarkdownLite
        text={"<script>alert(1)</script>\n\n[Invoice](https://example.com)\n\n<img src=x onerror=alert(1)>"}
      />,
    );
    expect(container.querySelector("script, img, a")).toBeNull();
    expect(container.textContent).toContain("<script>alert(1)</script>");
    expect(container.textContent).toContain("[Invoice](https://example.com)");
    expect(container.textContent).toContain("<img src=x onerror=alert(1)>");
  });

  it("renders headings, lists, and emphasis without letting dash characters through", () => {
    const { container } = render(
      <MarkdownLite text={"# Cash brief\n\n- **Cash** is $1.2M\n- _Runway_ is 18 months\n\nCash \u2014 receivables."} />,
    );
    expect(container.querySelector("h3")?.textContent).toBe("Cash brief");
    expect(container.querySelectorAll("li")).toHaveLength(2);
    expect(container.querySelector("strong")?.textContent).toBe("Cash");
    expect(container.querySelector("em")?.textContent).toBe("Runway");
    expect(container.textContent).not.toContain("\u2014");
    expect(container.textContent).toContain("receivables.");
  });

  it("keeps ASCII hyphens while replacing the other dash characters", () => {
    expect(sanitizeReply("year\u2013end")).toBe("year-end");
    expect(sanitizeReply("cash\u2011flow")).toBe("cash-flow");
    expect(sanitizeReply("cash \u2014 receivables")).not.toContain("\u2014");
  });
});
