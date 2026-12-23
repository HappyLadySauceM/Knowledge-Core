import { StrictMode } from "react";
import { render, screen } from "@testing-library/react";
import { QueryClient, useQuery, useQueryClient } from "@tanstack/react-query";
import { expect, it, vi } from "vitest";
import { Providers } from "./providers";

vi.mock("next-themes", () => ({
  ThemeProvider: ({ children }: { children: React.ReactNode }) => children,
}));
vi.mock("./real/site-appearance", () => ({ SiteAppearance: () => null }));

it("keeps an observed query connected after StrictMode effect cleanup", async () => {
  let complete!: (value: string) => void;
  const response = new Promise<string>((resolve) => {
    complete = resolve;
  });
  const read = vi.fn(() => response);
  let client: QueryClient | undefined;
  function Reader() {
    client = useQueryClient();
    const query = useQuery({
      queryKey: ["strict-mode"],
      queryFn: read,
    });
    return <p>{query.data ?? "loading"}</p>;
  }
  render(
    <StrictMode>
      <Providers>
        <Reader />
      </Providers>
    </StrictMode>,
  );
  complete("loaded");
  expect(await screen.findByText("loaded")).toBeInTheDocument();
  expect(client?.getQueryData(["strict-mode"])).toBe("loaded");
  expect(read).toHaveBeenCalledTimes(1);
});
