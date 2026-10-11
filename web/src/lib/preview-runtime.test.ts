import { afterEach, describe, expect, it, vi } from "vitest";
import { parseOffice, previewLease } from "./preview-runtime";
const workers: {
  terminate: ReturnType<typeof vi.fn>;
  postMessage: ReturnType<typeof vi.fn>;
}[] = [];
afterEach(() => {
  workers.length = 0;
  vi.unstubAllGlobals();
  vi.useRealTimers();
});
function setup() {
  vi.useFakeTimers();
  vi.stubGlobal(
    "Worker",
    class {
      terminate = vi.fn();
      postMessage = vi.fn();
      constructor() {
        workers.push(this);
      }
    },
  );
}
describe("preview parser lifecycle", () => {
  it("terminates the previous parser when another view takes its lease", async () => {
    setup();
    const lease = previewLease(),
      pending = expect(
        parseOffice(new Blob(["fixture"]), "docx", lease.signal),
      ).rejects.toThrow("取消");
    await vi.waitFor(() => expect(workers).toHaveLength(1));
    const next = previewLease();
    await pending;
    expect(workers[0].terminate).toHaveBeenCalledOnce();
    next.abort();
  });
  it("terminates a parser that exceeds the twenty second budget", async () => {
    setup();
    const lease = previewLease(),
      pending = expect(
        parseOffice(new Blob(["fixture"]), "xlsx", lease.signal),
      ).rejects.toThrow("超时");
    await vi.waitFor(() => expect(workers).toHaveLength(1));
    await vi.advanceTimersByTimeAsync(20000);
    await pending;
    expect(workers[0].terminate).toHaveBeenCalledOnce();
    lease.abort();
  });
});
